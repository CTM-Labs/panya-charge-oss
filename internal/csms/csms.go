package csms

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	iha "github.com/CTM-Labs/panya-charge-oss/internal/adapter/inbound/ha"
	inmqtt "github.com/CTM-Labs/panya-charge-oss/internal/adapter/inbound/mqtt"
	outmqtt "github.com/CTM-Labs/panya-charge-oss/internal/adapter/outbound/mqtt"
	"github.com/CTM-Labs/panya-charge-oss/internal/adapter/outbound/ocpp"
	"github.com/CTM-Labs/panya-charge-oss/internal/config"
	"github.com/CTM-Labs/panya-charge-oss/internal/domain/ports"
	"github.com/CTM-Labs/panya-charge-oss/internal/domain/proxy"
	"github.com/CTM-Labs/panya-charge-oss/internal/domain/savings"
	"github.com/CTM-Labs/panya-charge-oss/internal/domain/smartcharging"
	pkgcsms "github.com/CTM-Labs/panya-charge-oss/pkg/csms"
)

const (
	controllerPollInterval = 10 * time.Second
)

type CSMS struct {
	emitter     *pkgcsms.Emitter
	chargerRepo *ports.InMemoryChargerRepository
	sessionRepo *ports.InMemorySessionRepository
	meterRepo   *ports.InMemoryMeterRepository

	handler    *ocpp.Handler
	controller *ocpp.Controller
	calc       *smartcharging.Calculator
	server     *ocpp.Server
	commander  *ocpp.Commander
	publisher  *outmqtt.Publisher
	subscriber *inmqtt.Subscriber
	energy     ports.EnergySource
	savings    *savings.Tracker
	savingsCh  <-chan pkgcsms.Event

	cancelFn context.CancelFunc
	wg       sync.WaitGroup
	started  atomic.Bool
	logger   *slog.Logger
	levelVar *slog.LevelVar
}

func New(cfg config.Config) (*CSMS, error) {
	levelVar := &slog.LevelVar{}
	levelVar.Set(parseLogLevel(cfg.Server.LogLevel))

	logger := buildLogger(levelVar, cfg.Server.LogFormat)
	cfg.CheckDeprecatedEnergyTopics(logger)

	var schedule *smartcharging.Schedule
	if cfg.Charging.Schedule.Enabled {
		s, err := smartcharging.NewSchedule(
			cfg.Charging.Schedule.Mode,
			cfg.Charging.Schedule.Start,
			cfg.Charging.Schedule.End,
			cfg.Charging.Schedule.Days,
			cfg.Charging.Schedule.Timezone,
		)
		if err != nil {
			return nil, fmt.Errorf("charging.schedule: %w", err)
		}
		schedule = s
	}
	scheduleAmps := cfg.Charging.Schedule.Amps
	if scheduleAmps == 0 {
		scheduleAmps = cfg.Charging.MaxAmps
	}

	chargerRepo := ports.NewInMemoryChargerRepository()
	sessionRepo := ports.NewInMemorySessionRepository()
	meterRepo := ports.NewInMemoryMeterRepository()

	emitter := pkgcsms.NewEmitter(0, logger)

	var energy ports.EnergySource
	energyConfigured := cfg.Energy.HASS.GridEntityID != "" || cfg.Energy.HASS.SolarEntityID != "" || cfg.Energy.HASS.ConsumptionEntityID != "" || cfg.Energy.HASS.ForecastEntityID != ""
	if energyConfigured {
		hassCfg := iha.HASSConfig{
			GridEntityID:        cfg.Energy.HASS.GridEntityID,
			SolarEntityID:       cfg.Energy.HASS.SolarEntityID,
			ConsumptionEntityID: cfg.Energy.HASS.ConsumptionEntityID,
			ForecastEntityID:    cfg.Energy.HASS.ForecastEntityID,
			ForecastAttribute:   cfg.Energy.HASS.ForecastAttribute,
			Token:               cfg.Energy.HASS.Token,
		}
		energy = iha.NewEnergySource(hassCfg, "http://supervisor/core", cfg.Energy.HASS.Token, logger)
		logger.Info("energy source configured — smart charging enabled",
			"grid", hassCfg.GridEntityID,
			"solar", hassCfg.SolarEntityID,
			"consumption", hassCfg.ConsumptionEntityID,
			"forecast", hassCfg.ForecastEntityID,
			"forecast_attribute", hassCfg.ForecastAttribute,
		)
	} else {
		energy = ports.NoOpEnergySource{}
		logger.Info("no energy entities configured — smart charging disabled")
	}

	publisher, err := outmqtt.NewPublisher(
		cfg.MQTT.Broker, cfg.MQTT.ClientID,
		cfg.MQTT.Username, cfg.MQTT.Password,
		cfg.MQTT.BaseTopic, cfg.MQTT.Topics,
		logger,
	)
	if err != nil {
		return nil, fmt.Errorf("mqtt publisher: %w", err)
	}

	relay := ocpp.NewNoopRelay(logger)
	router := ocpp.NewRouter(proxy.DefaultPolicy(), relay, logger)

	handler := ocpp.NewHandler(
		router,
		chargerRepo,
		sessionRepo,
		meterRepo,
		publisher,
		publisher,
		cfg.Charging.MinAmps,
		cfg.Charging.MaxAmps,
		logger,
		nil,
	)
	handler.SetEmitter(emitter)

	server, err := ocpp.NewServer(cfg.Server.OCPPPort, cfg.Server.OCPPPath, handler, logger)
	if err != nil {
		publisher.Close()
		return nil, fmt.Errorf("ocpp server: %w", err)
	}

	commander := ocpp.NewCommander(server.CentralSystem(), sessionRepo, logger)

	calc := smartcharging.NewCalculator(cfg.Charging.MinAmps, cfg.Charging.MaxAmps, float64(cfg.Charging.Voltage), cfg.Charging.Phases)

	staleTimeout := time.Duration(cfg.MQTT.DisconnectThresholdSec) * time.Second
	if staleTimeout <= 0 {
		staleTimeout = 60 * time.Second
	}

	controller := ocpp.NewController(
		commander,
		chargerRepo,
		sessionRepo,
		energy,
		publisher,
		calc,
		cfg.Charging.MinAmps,
		controllerPollInterval,
		staleTimeout,
		logger,
	)
	controller.SetSolarThreshold(cfg.Charging.SolarThresholdW)
	controller.SetStopOnLowSurplus(cfg.Charging.LowSurplusAction == "stop")
	controller.SetSchedule(schedule, scheduleAmps)
	controller.SetEmitter(emitter)
	handler.SetOverrideClearer(controller)
	publisher.SetSolarThresholdGetter(controller.GetSolarThreshold)

	// Savings tracker: attribute meter deltas to solar vs grid based on the
	// live grid reading. NoOpEnergySource reports stale, so without energy
	// entities everything is attributed to grid.
	tariff := cfg.Tariff
	if tariff.GridPricePerKWh == 0 && tariff.ExportPricePerKWh == 0 && tariff.Currency == "" && len(tariff.TOUWindows) == 0 {
		// Fully unset (e.g. built via csmsfactory without config.Load) — apply
		// the same defaults config.Load would have.
		tariff = config.TariffConfig{GridPricePerKWh: 4.20, ExportPricePerKWh: 2.20, Currency: "THB"}
	}
	savingsTariff, err := tariff.SavingsTariff(cfg.Charging.Schedule.Timezone)
	if err != nil {
		publisher.Close()
		return nil, fmt.Errorf("tariff: %w", err)
	}
	savingsTracker := savings.NewTracker(
		savingsTariff,
		energy.GetGridPowerW,
		func() bool { return !energy.IsGridStale(staleTimeout) },
		time.Now,
	)
	publisher.SetCurrencyGetter(func() string { return tariff.Currency })
	savingsCh := emitter.Subscribe()

	// Disable smart charging when no energy entities are configured.
	// NoOpEnergySource reports always-stale, which would cause the controller
	// to revert all chargers to safe state (6A) every 10 seconds — even though
	// the user has no intention of using smart charging.
	if !energyConfigured {
		controller.SetEnabled(false)
	}

	publisher.SetOnReconnect(func() {
		publisher.PublishGlobalDiscovery()
		publisher.PublishSmartChargingEnabled(controller.IsEnabled())
	})

	cmd := &cmdBridge{
		commander:   commander,
		chargerRepo: chargerRepo,
		sessionRepo: sessionRepo,
		publisher:   publisher,
		controller:  controller,
		logger:      logger,
	}

	subscriber, err := inmqtt.NewSubscriber(
		cfg.MQTT.Broker, cfg.MQTT.ClientID,
		cfg.MQTT.Username, cfg.MQTT.Password,
		cfg.MQTT.BaseTopic, cfg.MQTT.Topics,
		cmd, logger,
	)
	if err != nil {
		publisher.Close()
		return nil, fmt.Errorf("mqtt subscriber: %w", err)
	}

	return &CSMS{
		emitter:     emitter,
		chargerRepo: chargerRepo,
		sessionRepo: sessionRepo,
		meterRepo:   meterRepo,
		handler:     handler,
		controller:  controller,
		calc:        calc,
		server:      server,
		commander:   commander,
		publisher:   publisher,
		subscriber:  subscriber,
		energy:      energy,
		savings:     savingsTracker,
		savingsCh:   savingsCh,
		logger:      logger,
		levelVar:    levelVar,
	}, nil
}

func (c *CSMS) Start(ctx context.Context) error {
	if !c.started.CompareAndSwap(false, true) {
		return fmt.Errorf("csms already started")
	}

	ctx, cancel := context.WithCancel(ctx)
	c.cancelFn = cancel

	c.publisher.PublishGlobalDiscovery()
	c.publisher.PublishSmartChargingEnabled(c.controller.IsEnabled())

	c.energy.Start(ctx)
	c.server.Start()

	c.wg.Add(2)
	go func() {
		defer c.wg.Done()
		c.controller.Run(ctx)
	}()
	go func() {
		defer c.wg.Done()
		c.runSavingsTracker(ctx)
	}()

	<-ctx.Done()
	return ctx.Err()
}

func (c *CSMS) Stop() {
	if c.cancelFn != nil {
		c.cancelFn()
	}
	c.energy.Stop()
	c.server.Stop()
	if c.subscriber != nil {
		c.subscriber.Close()
	}
	if c.publisher != nil {
		c.publisher.Close()
	}
	c.wg.Wait()
	c.started.Store(false)
}

func (c *CSMS) Subscribe(ctx context.Context, buffer int) <-chan pkgcsms.Event {
	if !c.started.Load() {
		return nil
	}
	if buffer <= 0 {
		buffer = pkgcsms.DefaultEventBufferSize
	}

	src := c.emitter.Subscribe()
	out := make(chan pkgcsms.Event, buffer)

	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		for {
			select {
			case <-ctx.Done():
				return
			case ev, ok := <-src:
				if !ok {
					return
				}
				select {
				case out <- ev:
				case <-ctx.Done():
					return
				}
			}
		}
	}()

	return out
}

func (c *CSMS) Chargers() []pkgcsms.ChargerInfo {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	chargers, err := c.chargerRepo.ListChargers(ctx)
	if err != nil {
		return []pkgcsms.ChargerInfo{}
	}

	result := make([]pkgcsms.ChargerInfo, 0, len(chargers))
	for _, ch := range chargers {
		info := pkgcsms.ChargerInfo{
			ID:           ch.ID,
			Vendor:       ch.Vendor,
			Model:        ch.Model,
			Firmware:     ch.FirmwareVersion,
			SerialNumber: ch.SerialNumber,
		}
		if !ch.Online {
			info.Status = "Unavailable"
		}

		conns, _ := c.chargerRepo.ListConnectors(ctx, ch.ID)
		if len(conns) > 0 {
			info.ConnectorID = conns[0].ConnectorID
			info.Status = string(conns[0].Status)
		}

		if active, _ := c.sessionRepo.GetActiveSession(ctx, ch.ID, info.ConnectorID); active != nil {
			info.TxID = active.TransactionID
		}

		info.LimitAmps = c.controller.LastSetAmps(ch.ID, info.ConnectorID)

		recent, _ := c.meterRepo.GetMeterValues(ctx, ch.ID, time.Now().Add(-2*time.Minute), time.Now())
		for i := len(recent) - 1; i >= 0; i-- {
			if recent[i].Measurand == "Power.Active.Import" {
				info.ChargingPower = recent[i].Value
				break
			}
		}

		result = append(result, info)
	}

	return result
}

// UpdateCharging validates and applies charging parameter changes at runtime.
func (c *CSMS) UpdateCharging(params pkgcsms.ChargingParams) error {
	if params.MinAmps >= 6 && params.MaxAmps <= 32 && params.MinAmps <= params.MaxAmps {
		c.calc.SetLimits(params.MinAmps, params.MaxAmps)
		c.controller.SetSafeAmps(params.DefaultAmps)
		c.commander.SetCooldown(time.Duration(params.ContactorCooldownSec) * time.Second)
		c.handler.SetMinMax(params.MinAmps, params.MaxAmps)
		c.logger.Info("charging params updated",
			"minAmps", params.MinAmps,
			"maxAmps", params.MaxAmps,
			"cooldownSec", params.ContactorCooldownSec,
			"defaultAmps", params.DefaultAmps,
		)
		return nil
	}
	if params.MinAmps < 6 {
		return fmt.Errorf("minAmps must be >= 6, got %d", params.MinAmps)
	}
	if params.MaxAmps > 32 {
		return fmt.Errorf("maxAmps must be <= 32, got %d", params.MaxAmps)
	}
	return fmt.Errorf("minAmps (%d) > maxAmps (%d)", params.MinAmps, params.MaxAmps)
}

// HasActiveSession returns the IDs of chargers with an active transaction.
func (c *CSMS) HasActiveSession() ([]string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	chargers, err := c.chargerRepo.ListChargers(ctx)
	if err != nil {
		return nil, false
	}

	var ids []string
	for _, ch := range chargers {
		conns, err := c.chargerRepo.ListConnectors(ctx, ch.ID)
		if err != nil {
			continue
		}
		for _, conn := range conns {
			if active, _ := c.sessionRepo.GetActiveSession(ctx, ch.ID, conn.ConnectorID); active != nil {
				ids = append(ids, ch.ID)
				break
			}
		}
	}
	return ids, len(ids) > 0
}

// SetLogLevel adjusts the log level at runtime via LevelVar.
func (c *CSMS) SetLogLevel(level string) error {
	lv := parseLogLevel(level)
	upper := strings.ToUpper(level)
	if upper != "DEBUG" && upper != "INFO" && upper != "WARN" && upper != "ERROR" {
		return fmt.Errorf("unknown log level %q (use debug, info, warn, or error)", level)
	}
	c.levelVar.Set(lv)
	c.logger.Info("log level updated", "level", level)
	return nil
}

func (c *CSMS) MQTTStatus() (bool, string) {
	return c.publisher.Status()
}

func (c *CSMS) ChargingState() pkgcsms.ChargingState {
	state := c.controller.State()
	return pkgcsms.ChargingState{
		CurrentAmps:  state.CurrentAmps,
		GridPowerW:   state.GridPowerW,
		SolarPowerW:  state.SolarPowerW,
		ConsumptionW: state.ConsumptionW,
		Enabled:      state.Enabled,
	}
}

// runSavingsTracker drains the internal emitter for session and meter events,
// feeding the savings tracker and publishing the resulting HA values.
func (c *CSMS) runSavingsTracker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-c.savingsCh:
			if !ok {
				return
			}
			switch e := ev.(type) {
			case pkgcsms.TransactionStarted:
				c.savings.OnSessionStart(e.ChargerID, e.MeterStartWh)
			case pkgcsms.MeterValue:
				c.savings.OnMeter(e.ChargerID, e.EnergyWh)
				sess := c.savings.Session(e.ChargerID)
				c.publisher.PublishSessionSavings(e.ChargerID, sess.Savings)
				c.publisher.PublishMonthSavings(c.savings.Month().Savings)
			case pkgcsms.TransactionStopped:
				final := c.savings.OnSessionEnd(e.ChargerID, e.MeterStopWh)
				c.publisher.PublishSessionSavings(e.ChargerID, final.Savings)
				c.publisher.PublishMonthSavings(c.savings.Month().Savings)
			}
		}
	}
}

// Savings returns a point-in-time snapshot of estimated money savings.
// Session values aggregate all chargers (active or last finished session);
// month values cover the current calendar month.
func (c *CSMS) Savings() pkgcsms.SavingsInfo {
	month := c.savings.Month()
	info := pkgcsms.SavingsInfo{
		MonthSolarKWh: month.SolarKWh,
		MonthGridKWh:  month.GridKWh,
		MonthSavings:  month.Savings,
		Currency:      month.Currency,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	chargers, err := c.chargerRepo.ListChargers(ctx)
	if err != nil {
		return info
	}
	for _, ch := range chargers {
		sess := c.savings.Session(ch.ID)
		info.SessionSolarKWh += sess.SolarKWh
		info.SessionGridKWh += sess.GridKWh
		info.SessionSavings += sess.Savings
	}
	return info
}

type cmdBridge struct {
	commander   ports.ChargerCommander
	chargerRepo ports.ChargerRepository
	sessionRepo ports.SessionRepository
	publisher   ports.EventPublisher
	controller  smartChargingToggle
	logger      *slog.Logger
}

type smartChargingToggle interface {
	SetEnabled(enabled bool)
	IsEnabled() bool
	SetManualOverride(chargerID string)
	ClearManualOverride(chargerID string)
	ClearAllManualOverrides()
	SetSolarThreshold(watts int)
	GetSolarThreshold() int
}

func (b *cmdBridge) OnSetAmps(chargerID string, amps int) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if chargerID == "" {
		chargers, err := b.chargerRepo.ListChargers(ctx)
		if err != nil {
			b.logger.Error("cmd: list chargers failed", "err", err)
			return
		}
		for _, ch := range chargers {
			b.applyAmps(ctx, ch.ID, amps)
		}
	} else {
		b.applyAmps(ctx, chargerID, amps)
	}
}

func (b *cmdBridge) applyAmps(ctx context.Context, chargerID string, amps int) {
	conns, err := b.chargerRepo.ListConnectors(ctx, chargerID)
	if err != nil {
		b.logger.Error("cmd: list connectors failed", "charger", chargerID, "err", err)
		return
	}
	sent := false
	for _, conn := range conns {
		if conn.ConnectorID == 0 {
			continue
		}
		if err := b.commander.SetChargingProfile(chargerID, conn.ConnectorID, amps); err != nil {
			b.logger.Error("cmd: set charging profile failed", "charger", chargerID, "err", err)
		} else {
			sent = true
		}
	}
	if sent && b.controller != nil {
		b.controller.SetManualOverride(chargerID)
	}
	if sent && b.publisher != nil {
		b.publisher.PublishChargerCurrent(chargerID, amps)
	}
}

func (b *cmdBridge) OnSetState(chargerID string, charging bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	ids := []string{chargerID}
	if chargerID == "" {
		chargers, err := b.chargerRepo.ListChargers(ctx)
		if err != nil {
			b.logger.Error("cmd: list chargers failed", "err", err)
			return
		}
		ids = ids[:0]
		for _, ch := range chargers {
			ids = append(ids, ch.ID)
		}
	}

	for _, id := range ids {
		if charging {
			b.startCharging(ctx, id)
		} else {
			b.stopCharging(ctx, id)
		}
	}
}

func (b *cmdBridge) OnSetSmartCharging(enabled bool) {
	if b.controller == nil {
		b.logger.Warn("smart charging toggle received but controller not wired")
		return
	}
	b.controller.SetEnabled(enabled)
	if enabled {
		b.controller.ClearAllManualOverrides()
	}
	if b.publisher != nil {
		b.publisher.PublishSmartChargingEnabled(enabled)
	}
}

func (b *cmdBridge) OnSetChargingMode(chargerID string, manual bool) {
	if b.controller == nil {
		return
	}
	if manual {
		b.controller.SetManualOverride(chargerID)
	} else {
		b.controller.ClearManualOverride(chargerID)
	}
}

func (b *cmdBridge) OnSetSolarThreshold(chargerID string, watts int) {
	if b.controller == nil {
		return
	}
	b.controller.SetSolarThreshold(watts)
	if b.publisher == nil {
		return
	}
	// The threshold is one controller-wide value; publish it to every
	// charger so each HA entity shows the same value.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ids := []string{chargerID}
	if chargers, err := b.chargerRepo.ListChargers(ctx); err == nil {
		ids = ids[:0]
		for _, ch := range chargers {
			ids = append(ids, ch.ID)
		}
	}
	for _, id := range ids {
		b.publisher.PublishSolarThreshold(id, watts)
	}
}

func (b *cmdBridge) startCharging(ctx context.Context, chargerID string) {
	conns, err := b.chargerRepo.ListConnectors(ctx, chargerID)
	if err != nil {
		b.logger.Error("cmd: list connectors for start failed", "charger", chargerID, "err", err)
		return
	}
	for _, conn := range conns {
		if conn.ConnectorID == 0 {
			continue
		}
		active, err := b.sessionRepo.GetActiveSession(ctx, chargerID, conn.ConnectorID)
		if err == nil && active != nil && active.TransactionID != 0 {
			b.logger.Info("charging already active, skipping remote start",
				"charger", chargerID,
				"connector", conn.ConnectorID,
				"tx_id", active.TransactionID,
			)
			if b.publisher != nil {
				b.publisher.PublishChargingState(chargerID, true)
			}
			continue
		}
		if err := b.commander.RemoteStartTransaction(chargerID, conn.ConnectorID, "default"); err != nil {
			b.logger.Error("cmd: remote start failed", "charger", chargerID, "err", err)
		}
	}
}

func (b *cmdBridge) stopCharging(ctx context.Context, chargerID string) {
	conns, err := b.chargerRepo.ListConnectors(ctx, chargerID)
	if err != nil {
		b.logger.Error("cmd: list connectors for stop failed", "charger", chargerID, "err", err)
		return
	}
	for _, conn := range conns {
		active, _ := b.sessionRepo.GetActiveSession(ctx, chargerID, conn.ConnectorID)
		if active == nil || active.TransactionID == 0 {
			continue
		}
		if err := b.commander.RemoteStopTransaction(chargerID, active.TransactionID); err != nil {
			b.logger.Error("cmd: remote stop failed", "charger", chargerID, "err", err)
		}
	}
}

func buildLogger(level *slog.LevelVar, format string) *slog.Logger {
	opts := &slog.HandlerOptions{Level: level}
	var h slog.Handler
	if strings.ToLower(format) == "json" {
		h = slog.NewJSONHandler(os.Stderr, opts)
	} else {
		h = slog.NewTextHandler(os.Stderr, opts)
	}
	return slog.New(h)
}

func parseLogLevel(level string) slog.Level {
	switch strings.ToUpper(level) {
	case "DEBUG":
		return slog.LevelDebug
	case "WARN":
		return slog.LevelWarn
	case "ERROR":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
