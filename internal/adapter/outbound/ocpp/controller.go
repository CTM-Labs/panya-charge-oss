package ocpp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/CTM-Labs/panya-charge-oss/internal/domain/charger"
	"github.com/CTM-Labs/panya-charge-oss/internal/domain/ports"
	"github.com/CTM-Labs/panya-charge-oss/internal/domain/smartcharging"
	"github.com/CTM-Labs/panya-charge-oss/pkg/csms"
)

type Controller struct {
	commander        ports.ChargerCommander
	chargerRepo      ports.ChargerRepository
	sessionRepo      ports.SessionRepository
	energySource     ports.EnergySource
	publisher        ports.EventPublisher
	calc             *smartcharging.Calculator
	pollInterval     time.Duration
	safeAmps         atomic.Int32
	staleTimeout     time.Duration
	logger           *slog.Logger
	lastSetAmps      sync.Map
	lastShouldStop   sync.Map
	emitter          EventEmitter
	enabled          atomic.Bool
	manualOverride   sync.Map // keyed by chargerID; value is struct{}{}
	solarThreshold   atomic.Int32
	solarGateStopped sync.Map
	solarBelowTicks  atomic.Int32
	solarAboveTicks  atomic.Int32
	stopOnLowSurplus atomic.Bool
	// lowSurplusPaused holds one entry per connector this controller stopped
	// for low surplus, keyed "chargerID:connectorID" with the transaction ID
	// it stopped as the value. The value separates this controller's stop from
	// a transaction someone else started on the same connector.
	lowSurplusPaused sync.Map

	schedule        atomic.Pointer[smartcharging.Schedule]
	scheduleAmps    atomic.Int32
	now             func() time.Time
	scheduleStopped sync.Map // chargerID -> struct{}
	scheduleStopTx  sync.Map // "chargerID:connectorID" -> stopped transaction ID
}

const (
	solarGateStopTicks  = 3
	solarGateStartTicks = 2
)

func NewController(
	cmd ports.ChargerCommander,
	cr ports.ChargerRepository,
	sr ports.SessionRepository,
	energy ports.EnergySource,
	pub ports.EventPublisher,
	calc *smartcharging.Calculator,
	safeAmps int,
	pollInterval time.Duration,
	staleTimeout time.Duration,
	logger *slog.Logger,
) *Controller {
	c := &Controller{
		commander:    cmd,
		chargerRepo:  cr,
		sessionRepo:  sr,
		energySource: energy,
		publisher:    pub,
		calc:         calc,
		pollInterval: pollInterval,
		staleTimeout: staleTimeout,
		logger:       logger,
		now:          time.Now,
	}
	c.safeAmps.Store(int32(safeAmps))
	c.enabled.Store(true)
	return c
}

// SetSchedule installs a charging schedule with the amps used inside the
// window. A nil schedule disables scheduled charging.
func (c *Controller) SetSchedule(schedule *smartcharging.Schedule, amps int) {
	c.schedule.Store(schedule)
	c.scheduleAmps.Store(int32(amps))
	if schedule != nil {
		c.logger.Info("controller: charging schedule updated", "mode", schedule.Mode(), "amps", amps)
	} else {
		c.logger.Info("controller: charging schedule disabled")
	}
}

// SetEnabled toggles the smart-charging loop. When false, tick() short-circuits
// and manual control via the per-charger switches/number entities takes over.
func (c *Controller) SetEnabled(enabled bool) {
	prev := c.enabled.Swap(enabled)
	if prev == enabled {
		return
	}
	c.logger.Info("smart charging toggled", "enabled", enabled)
}

// IsEnabled reports whether the smart-charging loop is currently active.
func (c *Controller) IsEnabled() bool {
	return c.enabled.Load()
}

// State returns a point-in-time snapshot of the controller's runtime state.
func (c *Controller) State() smartcharging.ChargingState {
	gridW := c.energySource.GetGridPowerW()
	solarW := 0.0
	if c.energySource.IsSolarAvailable(c.staleTimeout) {
		solarW = c.energySource.GetSolarPowerW()
	}
	consumptionW := 0.0
	if c.energySource.IsConsumptionAvailable(c.staleTimeout) {
		consumptionW = c.energySource.GetConsumptionPowerW()
	}
	return smartcharging.ChargingState{
		CurrentAmps:  c.safeAmps.Load(),
		GridPowerW:   gridW,
		SolarPowerW:  solarW,
		ConsumptionW: consumptionW,
		Enabled:      c.enabled.Load(),
	}
}

func (c *Controller) SetEmitter(e EventEmitter) {
	c.emitter = e
}

// SetSafeAmps updates the safe amps used as fallback when grid data is stale.
func (c *Controller) SetSafeAmps(amps int) {
	c.safeAmps.Store(int32(amps))
	c.logger.Info("controller: safe amps updated", "safeAmps", amps)
}

// SetManualOverride marks a charger as manually controlled by HA.
// The smart-charging controller will skip this charger in tick() until
// the override is explicitly cleared.
func (c *Controller) SetManualOverride(chargerID string) {
	c.manualOverride.Store(chargerID, struct{}{})
	c.logger.Debug("manual override set", "charger", chargerID)
	if c.publisher != nil {
		c.publisher.PublishChargerMode(chargerID, "manual")
	}
}

// ClearManualOverride removes the manual override for a single charger.
func (c *Controller) ClearManualOverride(chargerID string) {
	c.manualOverride.Delete(chargerID)
	c.logger.Debug("manual override cleared", "charger", chargerID)
	if c.publisher != nil {
		c.publisher.PublishChargerMode(chargerID, "auto")
	}
}

// ClearAllManualOverrides clears all per-charger overrides.
func (c *Controller) ClearAllManualOverrides() {
	if c.publisher != nil {
		c.manualOverride.Range(func(key, _ any) bool {
			c.publisher.PublishChargerMode(key.(string), "auto")
			return true
		})
	}
	c.manualOverride.Range(func(key, _ any) bool {
		c.manualOverride.Delete(key)
		return true
	})
	c.logger.Info("all manual overrides cleared")
}

// IsManualOverride reports whether a charger is under manual override.
func (c *Controller) IsManualOverride(chargerID string) bool {
	_, ok := c.manualOverride.Load(chargerID)
	return ok
}

// LastSetAmps returns the last current limit (A) sent to a connector, or 0 if
// the controller has not yet sent a profile for it.
func (c *Controller) LastSetAmps(chargerID string, connectorID int) int {
	key := fmt.Sprintf("%s:%d", chargerID, connectorID)
	if prev, ok := c.lastSetAmps.Load(key); ok {
		return prev.(int)
	}
	return 0
}

// SetStopOnLowSurplus chooses what a surplus below the minimum current does:
// stop the transaction and restart it later, instead of clamping to the
// minimum current.
func (c *Controller) SetStopOnLowSurplus(stop bool) {
	c.stopOnLowSurplus.Store(stop)
	c.logger.Info("controller: low surplus action updated", "action", lowSurplusActionName(stop))
}

func lowSurplusActionName(stop bool) string {
	if stop {
		return "stop"
	}
	return "min_amps"
}

// SetSolarThreshold sets the solar production threshold (Watts).
// Values <= 0 disable the solar gate (always allow charging).
func (c *Controller) SetSolarThreshold(watts int) {
	c.solarThreshold.Store(int32(watts))
}

// GetSolarThreshold returns the current solar production threshold in Watts.
func (c *Controller) GetSolarThreshold() int {
	return int(c.solarThreshold.Load())
}

func (c *Controller) emit(ev csms.Event) {
	if c.emitter == nil {
		return
	}
	c.emitter.Emit(ev)
}

func (c *Controller) Run(ctx context.Context) {
	ticker := time.NewTicker(c.pollInterval)
	defer ticker.Stop()

	c.logger.Info("smart charging controller started", "interval", c.pollInterval)

	for {
		select {
		case <-ctx.Done():
			c.logger.Info("smart charging controller stopped")
			return
		case <-ticker.C:
			c.tick(ctx)
		}
	}
}

func (c *Controller) tick(ctx context.Context) {
	if !c.enabled.Load() {
		return
	}
	if c.energySource.IsStale(c.staleTimeout) {
		c.logger.Warn("energy data stale — reverting all chargers to safe state",
			"threshold", c.staleTimeout)
		c.revertAllToSafe(ctx)
		return
	}

	chargers, err := c.chargerRepo.ListChargers(ctx)
	if err != nil {
		c.logger.Error("failed to list chargers", "err", err)
		return
	}

	schedule := c.schedule.Load()
	if schedule != nil {
		if schedule.InWindow(c.now()) {
			c.solarBelowTicks.Store(0)
			c.solarAboveTicks.Store(0)
			c.runScheduleWindow(ctx, chargers)
			return
		}
		if schedule.Mode() == smartcharging.ScheduleModeOffpeak {
			c.solarBelowTicks.Store(0)
			c.solarAboveTicks.Store(0)
			c.runScheduleClosed(ctx, chargers)
			return
		}
	}

	// Solar gate: if enabled (threshold > 0), check solar production before
	// running normal surplus calculation. Gate runs before processCharger.
	if throttleProcess := c.runSolarGate(ctx, chargers); throttleProcess {
		return
	}

	sample := c.collectMeterSample()
	c.warnSensorDrift(sample)

	for _, ch := range chargers {
		if !ch.Online {
			continue
		}
		c.processCharger(ctx, ch, sample)
	}
}

func (c *Controller) runScheduleWindow(ctx context.Context, chargers []charger.Charger) {
	amps := int(c.scheduleAmps.Load())
	for _, ch := range chargers {
		if !ch.Online {
			c.scheduleStopped.Delete(ch.ID)
			c.solarGateStopped.Delete(ch.ID)
			clearMapPrefix(&c.scheduleStopTx, ch.ID)
			clearMapPrefix(&c.lowSurplusPaused, ch.ID)
			continue
		}
		if c.IsManualOverride(ch.ID) {
			continue
		}
		_, scheduleMarked := c.scheduleStopped.Load(ch.ID)
		_, solarMarked := c.solarGateStopped.Load(ch.ID)
		lowSurplusMarked := hasMapPrefix(&c.lowSurplusPaused, ch.ID)
		if scheduleMarked || solarMarked || lowSurplusMarked {
			if c.resumeCharger(ctx, ch) {
				continue
			}
			c.scheduleStopped.Delete(ch.ID)
			c.solarGateStopped.Delete(ch.ID)
			c.clearScheduleStopTxEnded(ctx, ch.ID)
			clearMapPrefix(&c.lowSurplusPaused, ch.ID)
		}
		conns, err := c.chargerRepo.ListConnectors(ctx, ch.ID)
		if err != nil {
			c.logger.Error("failed to list connectors for charging window", "err", err, "charger", ch.ID)
			continue
		}
		for _, conn := range conns {
			if conn.Status != charger.StatusCharging && conn.Status != charger.StatusSuspendedEVSE {
				continue
			}
			c.applyWindowProfile(ch, conn, amps)
		}
	}
}

func (c *Controller) applyWindowProfile(ch charger.Charger, conn charger.Connector, amps int) {
	key := fmt.Sprintf("%s:%d", ch.ID, conn.ConnectorID)
	if prev, loaded := c.lastShouldStop.Load(key); !loaded || prev.(bool) {
		c.lastShouldStop.Store(key, false)
		c.emit(csms.ChargingProfileUpdated{
			Timestamp:  c.now(),
			ChargerID:  ch.ID,
			LimitAmps:  amps,
			ShouldStop: false,
			Reason:     "charging window",
		})
	}
	if prev, ok := c.lastSetAmps.Load(key); ok && abs(amps-prev.(int)) < 1 {
		c.logger.Debug("skipping window SetChargingProfile — unchanged",
			"charger", ch.ID,
			"connector", conn.ConnectorID,
			"amps", amps,
		)
		return
	}
	if err := c.commander.SetChargingProfile(ch.ID, conn.ConnectorID, amps); err != nil {
		c.logger.Error("failed to set charging window profile",
			"err", err, "charger", ch.ID, "connector", conn.ConnectorID)
		return
	}
	c.lastSetAmps.Store(key, amps)
	if c.publisher != nil {
		c.publisher.PublishChargerCurrent(ch.ID, amps)
	}
}

func (c *Controller) runScheduleClosed(ctx context.Context, chargers []charger.Charger) {
	for _, ch := range chargers {
		if !ch.Online {
			c.scheduleStopped.Delete(ch.ID)
			c.solarGateStopped.Delete(ch.ID)
			clearMapPrefix(&c.scheduleStopTx, ch.ID)
			continue
		}
		if c.IsManualOverride(ch.ID) {
			continue
		}
		conns, err := c.chargerRepo.ListConnectors(ctx, ch.ID)
		if err != nil {
			c.logger.Error("failed to list connectors for charging schedule", "err", err, "charger", ch.ID)
			continue
		}
		stopped, refused := false, false
		for _, conn := range conns {
			if conn.ConnectorID == 0 {
				continue
			}
			active, err := c.sessionRepo.GetActiveSession(ctx, ch.ID, conn.ConnectorID)
			if err != nil || active == nil {
				continue
			}
			key := fmt.Sprintf("%s:%d", ch.ID, conn.ConnectorID)
			if tx, ok := c.scheduleStopTx.Load(key); ok && tx.(int) == active.TransactionID {
				stopped = true
				continue
			}
			if err := c.commander.RemoteStopTransaction(ch.ID, active.TransactionID); err != nil {
				c.logStopRefusal("charging schedule", ch.ID, conn.ConnectorID, err)
				refused = true
				continue
			}
			c.scheduleStopTx.Store(key, active.TransactionID)
			stopped = true
			c.logger.Info("charging window closed — transaction stopped",
				"charger", ch.ID, "connector", conn.ConnectorID, "tx_id", active.TransactionID)
		}
		if stopped && !refused {
			c.scheduleStopped.Store(ch.ID, struct{}{})
		}
	}
}

func (c *Controller) clearScheduleStopTxEnded(ctx context.Context, chargerID string) {
	conns, err := c.chargerRepo.ListConnectors(ctx, chargerID)
	if err != nil {
		return
	}
	for _, conn := range conns {
		active, _ := c.sessionRepo.GetActiveSession(ctx, chargerID, conn.ConnectorID)
		if active == nil {
			c.scheduleStopTx.Delete(fmt.Sprintf("%s:%d", chargerID, conn.ConnectorID))
		}
	}
}

func clearMapPrefix(m *sync.Map, chargerID string) {
	prefix := chargerID + ":"
	m.Range(func(key, _ any) bool {
		if s, ok := key.(string); ok && strings.HasPrefix(s, prefix) {
			m.Delete(key)
		}
		return true
	})
}

func hasMapPrefix(m *sync.Map, chargerID string) bool {
	prefix := chargerID + ":"
	found := false
	m.Range(func(key, _ any) bool {
		if s, ok := key.(string); ok && strings.HasPrefix(s, prefix) {
			found = true
			return false
		}
		return true
	})
	return found
}

func (c *Controller) runSolarGate(ctx context.Context, chargers []charger.Charger) bool {
	threshold := int(c.solarThreshold.Load())
	if threshold <= 0 {
		c.solarBelowTicks.Store(0)
		c.solarAboveTicks.Store(0)
		return false
	}

	if !c.energySource.IsSolarAvailable(c.staleTimeout) {
		return false
	}

	solarW := c.energySource.GetSolarPowerW()

	for _, ch := range chargers {
		if !ch.Online {
			c.solarGateStopped.Delete(ch.ID)
		}
	}

	if solarW < float64(threshold) {
		c.solarAboveTicks.Store(0)
		below := c.solarBelowTicks.Add(1)

		if below < int32(solarGateStopTicks) {
			c.logger.Debug("solar below threshold — debouncing stop",
				"solar_w", solarW, "threshold_w", threshold,
				"tick", below, "need", solarGateStopTicks)
			return true
		}

		for _, ch := range chargers {
			if !ch.Online || c.IsManualOverride(ch.ID) {
				continue
			}
			if _, stopped := c.solarGateStopped.Load(ch.ID); stopped {
				continue
			}
			if c.stopCharger(ctx, ch) {
				c.solarGateStopped.Store(ch.ID, struct{}{})
				c.logger.Info("solar production below threshold — stopping charge",
					"charger", ch.ID, "solar_w", solarW, "threshold_w", threshold)
			}
		}
		return true
	}

	c.solarBelowTicks.Store(0)
	above := c.solarAboveTicks.Add(1)

	if above < int32(solarGateStartTicks) {
		c.logger.Debug("solar above threshold — debouncing restart",
			"solar_w", solarW, "threshold_w", threshold,
			"tick", above, "need", solarGateStartTicks)
		return true
	}

	for _, ch := range chargers {
		if _, stopped := c.solarGateStopped.Load(ch.ID); !stopped {
			continue
		}
		if c.resumeCharger(ctx, ch) {
			continue
		}
		c.solarGateStopped.Delete(ch.ID)
	}

	return false
}

// stopCharger sends RemoteStop for every active transaction on the charger.
// It reports whether the charger counts as stopped: at least one stop was
// accepted and none was refused. A refused stop is retried on the next tick.
func (c *Controller) stopCharger(ctx context.Context, ch charger.Charger) bool {
	conns, err := c.chargerRepo.ListConnectors(ctx, ch.ID)
	if err != nil {
		return false
	}
	stopped, refused := false, false
	for _, conn := range conns {
		if conn.ConnectorID == 0 {
			continue
		}
		active, err := c.sessionRepo.GetActiveSession(ctx, ch.ID, conn.ConnectorID)
		if err != nil || active == nil {
			continue
		}
		if err := c.commander.RemoteStopTransaction(ch.ID, active.TransactionID); err != nil {
			c.logStopRefusal("solar gate", ch.ID, conn.ConnectorID, err)
			refused = true
			continue
		}
		stopped = true
	}
	return stopped && !refused
}

// resumeCharger restarts a charger the solar gate stopped, on every connector
// that has no active transaction. It reports whether the next tick should
// retry, which stays true only while the contactor cooldown refuses the start.
func (c *Controller) resumeCharger(ctx context.Context, ch charger.Charger) bool {
	conns, err := c.chargerRepo.ListConnectors(ctx, ch.ID)
	if err != nil {
		c.logger.Error("failed to list connectors for solar gate resume", "err", err, "charger", ch.ID)
		return false
	}
	started := false
	for _, conn := range conns {
		if conn.ConnectorID == 0 {
			continue
		}
		if active, _ := c.sessionRepo.GetActiveSession(ctx, ch.ID, conn.ConnectorID); active != nil {
			continue
		}
		if err := c.commander.RemoteStartTransaction(ch.ID, conn.ConnectorID, "solar"); err != nil {
			return c.logStartFailure("solar gate resume", ch.ID, conn.ConnectorID, err)
		}
		started = true
	}
	if started {
		c.logger.Info("solar production sufficient — resuming charge",
			"charger", ch.ID,
			"solar_w", c.energySource.GetSolarPowerW(),
			"threshold_w", c.solarThreshold.Load())
	}
	return false
}

// logStopRefusal logs a RemoteStop the charger did not accept. The caller
// retries on the next tick whatever the reason, because a stopped charge is
// the safe direction.
func (c *Controller) logStopRefusal(source, chargerID string, connectorID int, err error) {
	if errors.Is(err, errContactorCooldown) {
		c.logger.Info("charge stop deferred by contactor cooldown — retrying next tick",
			"source", source, "charger", chargerID, "connector", connectorID, "err", err)
		return
	}
	c.logger.Warn("charge stop not accepted — retrying next tick",
		"source", source, "charger", chargerID, "connector", connectorID, "err", err)
}

// logStartFailure logs a RemoteStart the charger did not accept and reports
// whether the next tick should retry. Only the contactor cooldown is retried.
// Any other refusal ends the attempt, so a charger that rejects a start is
// not asked again on every tick.
func (c *Controller) logStartFailure(source, chargerID string, connectorID int, err error) bool {
	if errors.Is(err, errContactorCooldown) {
		c.logger.Info("charge start deferred by contactor cooldown — retrying next tick",
			"source", source, "charger", chargerID, "connector", connectorID, "err", err)
		return true
	}
	c.logger.Error("charge start failed — not retrying",
		"source", source, "charger", chargerID, "connector", connectorID, "err", err)
	return false
}

func (c *Controller) collectMeterSample() smartcharging.MeterSample {
	gridW := c.energySource.GetGridPowerW()

	solarAvailable := c.energySource.IsSolarAvailable(c.staleTimeout)
	solarW := 0.0
	if solarAvailable {
		solarW = c.energySource.GetSolarPowerW()
	}

	consumptionAvailable := c.energySource.IsConsumptionAvailable(c.staleTimeout)
	consumptionW := 0.0
	if consumptionAvailable {
		consumptionW = c.energySource.GetConsumptionPowerW()
	}

	forecastAvailable := c.energySource.IsForecastAvailable(c.staleTimeout)
	forecastW := 0.0
	if forecastAvailable {
		forecastW = c.energySource.GetForecastPowerW()
	}

	return smartcharging.MeterSample{
		GridPowerW:           gridW,
		SolarPowerW:          solarW,
		ConsumptionPowerW:    consumptionW,
		ForecastSolarW:       forecastW,
		SolarAvailable:       solarAvailable,
		ConsumptionAvailable: consumptionAvailable,
		ForecastAvailable:    forecastAvailable,
	}
}

func (c *Controller) warnSensorDrift(sample smartcharging.MeterSample) {
	if !smartcharging.HasSensorDrift(sample) {
		return
	}
	c.logger.Warn("sensor drift detected — solar/consumption disagree with grid",
		"grid_w", sample.GridPowerW,
		"solar_w", sample.SolarPowerW,
		"consumption_w", sample.ConsumptionPowerW,
		"drift_w", smartcharging.CrossValidationDrift(sample),
	)
}

func (c *Controller) processCharger(ctx context.Context, ch charger.Charger, sample smartcharging.MeterSample) {
	if c.IsManualOverride(ch.ID) {
		return
	}
	conns, err := c.chargerRepo.ListConnectors(ctx, ch.ID)
	if err != nil {
		c.logger.Error("failed to list connectors", "err", err, "charger", ch.ID)
		return
	}

	for _, conn := range conns {
		key := fmt.Sprintf("%s:%d", ch.ID, conn.ConnectorID)
		if c.resumePausedLowSurplus(ctx, ch, conn, key, sample) {
			continue
		}
		if conn.Status != "Charging" && conn.Status != "SuspendedEVSE" {
			continue
		}
		c.processConnector(ctx, ch, conn, key, sample)
	}
}

// resumePausedLowSurplus handles a connector this controller stopped for low
// surplus. It reports whether the connector is still paused, so the caller
// leaves it alone for this tick. The calculator's own debounce decides when
// the surplus can carry the minimum again, so the connector restarts only
// after that debounce passes.
func (c *Controller) resumePausedLowSurplus(ctx context.Context, ch charger.Charger, conn charger.Connector, key string, sample smartcharging.MeterSample) bool {
	tx, paused := c.lowSurplusPaused.Load(key)
	if !paused {
		return false
	}

	active, _ := c.sessionRepo.GetActiveSession(ctx, ch.ID, conn.ConnectorID)
	if active != nil {
		if active.TransactionID == tx.(int) {
			// The charger has not confirmed the stop yet.
			return true
		}
		// Someone else started this connector. Manage it as a charging connector.
		c.lowSurplusPaused.Delete(key)
		return true
	}

	if c.calc.Compute(ch.ID, sample).ShouldStop {
		return true
	}

	err := c.commander.RemoteStartTransaction(ch.ID, conn.ConnectorID, "solar")
	if err != nil && c.logStartFailure("low surplus resume", ch.ID, conn.ConnectorID, err) {
		return true
	}
	c.lowSurplusPaused.Delete(key)
	if err != nil {
		return true
	}

	c.logger.Info("surplus returned — charge restarted",
		"charger", ch.ID, "connector", conn.ConnectorID)
	return true
}

func (c *Controller) processConnector(ctx context.Context, ch charger.Charger, conn charger.Connector, key string, sample smartcharging.MeterSample) {
	result := c.calc.Compute(ch.ID, sample)

	if prev, loaded := c.lastShouldStop.Load(key); !loaded || prev.(bool) != result.ShouldStop {
		c.lastShouldStop.Store(key, result.ShouldStop)
		limitAmps := result.LimitAmps
		if result.ShouldStop {
			limitAmps = int(c.safeAmps.Load())
		}
		c.emit(csms.ChargingProfileUpdated{
			Timestamp:  time.Now(),
			ChargerID:  ch.ID,
			LimitAmps:  limitAmps,
			ShouldStop: result.ShouldStop,
			Reason:     result.Reason,
		})
	}

	if result.ShouldStop {
		safeAmps := int(c.safeAmps.Load())
		if prev, ok := c.lastSetAmps.Load(key); ok && abs(safeAmps-prev.(int)) < 1 {
			c.logger.Debug("skipping safe SetChargingProfile — unchanged",
				"charger", ch.ID,
				"connector", conn.ConnectorID,
				"safeAmps", safeAmps,
			)
		} else {
			c.logger.Info("insufficient surplus — safe state",
				"charger", ch.ID,
				"connector", conn.ConnectorID,
				"limit", c.safeAmps.Load(),
			)
			if err := c.commander.SetChargingProfile(ch.ID, conn.ConnectorID, safeAmps); err != nil {
				c.logger.Error("failed to set safe profile", "err", err, "charger", ch.ID)
			} else {
				c.lastSetAmps.Store(key, safeAmps)
				if c.publisher != nil {
					c.publisher.PublishChargerCurrent(ch.ID, safeAmps)
				}
			}
		}
		// The stop runs on every tick while the surplus stays low, even when
		// the clamp above was already sent and deduped.
		if c.stopOnLowSurplus.Load() {
			c.stopForLowSurplus(ctx, ch, conn, key)
		}
		return
	}

	c.logger.Debug("adjusting charging profile",
		"charger", ch.ID,
		"connector", conn.ConnectorID,
		"limit_amps", result.LimitAmps,
		"reason", result.Reason,
		"grid_w", sample.GridPowerW,
		"solar_w", sample.SolarPowerW,
		"consumption_w", sample.ConsumptionPowerW,
		"forecast_w", sample.ForecastSolarW,
	)

	if prev, ok := c.lastSetAmps.Load(key); ok && abs(result.LimitAmps-prev.(int)) < 1 {
		c.logger.Debug("skipping SetChargingProfile — delta < 1A",
			"charger", ch.ID,
			"connector", conn.ConnectorID,
			"previous", prev,
			"requested", result.LimitAmps,
		)
		return
	}

	if err := c.commander.SetChargingProfile(ch.ID, conn.ConnectorID, result.LimitAmps); err != nil {
		c.logger.Error("failed to set charging profile",
			"err", err,
			"charger", ch.ID,
			"connector", conn.ConnectorID,
		)
		return
	}

	c.lastSetAmps.Store(key, result.LimitAmps)
	if c.publisher != nil {
		c.publisher.PublishChargerCurrent(ch.ID, result.LimitAmps)
	}
}

// stopForLowSurplus stops the connector's transaction. A refused stop is not
// recorded, so the next tick tries again: keeping the charge stopped is the
// safe direction. The connector already carries the minimum current, so a
// refused stop leaves the clamped behaviour in place.
func (c *Controller) stopForLowSurplus(ctx context.Context, ch charger.Charger, conn charger.Connector, key string) {
	active, err := c.sessionRepo.GetActiveSession(ctx, ch.ID, conn.ConnectorID)
	if err != nil || active == nil {
		return
	}
	if err := c.commander.RemoteStopTransaction(ch.ID, active.TransactionID); err != nil {
		c.logStopRefusal("low surplus", ch.ID, conn.ConnectorID, err)
		return
	}
	c.lowSurplusPaused.Store(key, active.TransactionID)
	c.logger.Info("insufficient surplus — transaction stopped",
		"charger", ch.ID, "connector", conn.ConnectorID, "tx_id", active.TransactionID)
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func (c *Controller) revertAllToSafe(ctx context.Context) {
	safeAmps := int(c.safeAmps.Load())
	chargers, err := c.chargerRepo.ListChargers(ctx)
	if err != nil {
		c.logger.Error("failed to list chargers for safe revert", "err", err)
		return
	}

	for _, ch := range chargers {
		if !ch.Online {
			continue
		}
		conns, err := c.chargerRepo.ListConnectors(ctx, ch.ID)
		if err != nil {
			c.logger.Error("failed to list connectors for safe revert", "err", err, "charger", ch.ID)
			continue
		}
		for _, conn := range conns {
			if conn.Status != "Charging" && conn.Status != "SuspendedEVSE" {
				continue
			}
			key := fmt.Sprintf("%s:%d", ch.ID, conn.ConnectorID)
			if prev, ok := c.lastSetAmps.Load(key); ok && abs(safeAmps-prev.(int)) < 1 {
				continue
			}
			if err := c.commander.SetChargingProfile(ch.ID, conn.ConnectorID, safeAmps); err != nil {
				c.logger.Error("failed to set safe profile (stale revert)",
					"err", err, "charger", ch.ID, "connector", conn.ConnectorID)
			} else {
				c.lastSetAmps.Store(key, safeAmps)
				if c.publisher != nil {
					c.publisher.PublishChargerCurrent(ch.ID, safeAmps)
				}
			}
		}
	}
}
