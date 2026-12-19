package ocpp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/CTM-Labs/panya-charge-oss/internal/domain/charger"
	"github.com/CTM-Labs/panya-charge-oss/internal/domain/session"
	"github.com/CTM-Labs/panya-charge-oss/internal/domain/smartcharging"
	"github.com/CTM-Labs/panya-charge-oss/internal/testutil/mocks"
	pkgcsms "github.com/CTM-Labs/panya-charge-oss/pkg/csms"
)

func newTestController(t *testing.T, cmd *mocks.MockChargerCommander, cr *mocks.MockChargerRepository, grid *mocks.MockEnergySource, pub *mocks.MockEventPublisher) *Controller {
	t.Helper()
	calc := smartcharging.NewCalculator(6, 32, 230.0, 1)
	sr := mocks.NewMockSessionRepository()
	return NewController(cmd, cr, sr, grid, pub, calc, 6, time.Hour, 60*time.Second, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestController_StaleGridRevertsToSafe(t *testing.T) {
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-A"] = charger.Charger{ID: "CHG-A", Online: true}
	cr.Chargers["CHG-B"] = charger.Charger{ID: "CHG-B", Online: false}
	cr.Connectors["CHG-A"] = []charger.Connector{
		{ChargerID: "CHG-A", ConnectorID: 1, Status: charger.StatusCharging},
	}
	cr.Connectors["CHG-B"] = []charger.Connector{
		{ChargerID: "CHG-B", ConnectorID: 1, Status: charger.StatusCharging},
	}
	grid := mocks.NewMockEnergySource()
	grid.Stale = true
	pub := mocks.NewMockEventPublisher()

	ctrl := newTestController(t, cmd, cr, grid, pub)
	ctrl.tick(context.Background())

	if len(cmd.SetChargingProfileCalls) != 1 {
		t.Fatalf("SetChargingProfileCalls = %d, want 1", len(cmd.SetChargingProfileCalls))
	}
	call := cmd.SetChargingProfileCalls[0]
	if call.ChargerID != "CHG-A" {
		t.Errorf("SetChargingProfile(%s, %d, %d), want ChargerID = CHG-A", call.ChargerID, call.ConnectorID, call.LimitAmps)
	}
	if call.ConnectorID != 1 {
		t.Errorf("SetChargingProfile(%s, %d, %d), want ConnectorID = 1", call.ChargerID, call.ConnectorID, call.LimitAmps)
	}
	if call.LimitAmps != 6 {
		t.Errorf("SetChargingProfile(%s, %d, %d), want LimitAmps = 6", call.ChargerID, call.ConnectorID, call.LimitAmps)
	}
}

func TestController_SolarSurplusAdjusts(t *testing.T) {
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-001"] = charger.Charger{ID: "CHG-001", Online: true}
	cr.Connectors["CHG-001"] = []charger.Connector{
		{ChargerID: "CHG-001", ConnectorID: 1, Status: charger.StatusCharging},
	}
	grid := mocks.NewMockEnergySource()
	grid.GridPowerW = -4000
	grid.Stale = false
	pub := mocks.NewMockEventPublisher()

	ctrl := newTestController(t, cmd, cr, grid, pub)
	ctrl.tick(context.Background())

	if len(cmd.SetChargingProfileCalls) != 1 {
		t.Fatalf("SetChargingProfileCalls = %d, want 1", len(cmd.SetChargingProfileCalls))
	}
	call := cmd.SetChargingProfileCalls[0]
	if call.LimitAmps != 17 {
		t.Errorf("SetChargingProfile(%s, %d, %d), want LimitAmps = 17", call.ChargerID, call.ConnectorID, call.LimitAmps)
	}

	if len(pub.CurrentPublished) != 1 {
		t.Fatalf("CurrentPublished = %d, want 1", len(pub.CurrentPublished))
	}
	if pub.CurrentPublished[0].Amps != 17 {
		t.Errorf("PublishChargerCurrent(%s, %d), want Amps = 17", pub.CurrentPublished[0].ChargerID, pub.CurrentPublished[0].Amps)
	}
}

func TestController_InsufficientSurplusFallsToSafe(t *testing.T) {
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-001"] = charger.Charger{ID: "CHG-001", Online: true}
	cr.Connectors["CHG-001"] = []charger.Connector{
		{ChargerID: "CHG-001", ConnectorID: 1, Status: charger.StatusCharging},
	}
	grid := mocks.NewMockEnergySource()
	grid.GridPowerW = 500
	grid.Stale = false
	pub := mocks.NewMockEventPublisher()

	ctrl := newTestController(t, cmd, cr, grid, pub)
	ctrl.tick(context.Background())

	if len(cmd.SetChargingProfileCalls) != 1 {
		t.Fatalf("SetChargingProfileCalls = %d, want 1", len(cmd.SetChargingProfileCalls))
	}
	call := cmd.SetChargingProfileCalls[0]
	if call.LimitAmps != 6 {
		t.Errorf("SetChargingProfile(%s, %d, %d), want LimitAmps = 6", call.ChargerID, call.ConnectorID, call.LimitAmps)
	}
}

func TestController_OfflineChargerSkipped(t *testing.T) {
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-001"] = charger.Charger{ID: "CHG-001", Online: false}
	cr.Connectors["CHG-001"] = []charger.Connector{
		{ChargerID: "CHG-001", ConnectorID: 1, Status: charger.StatusCharging},
	}
	grid := mocks.NewMockEnergySource()
	grid.GridPowerW = -4000
	grid.Stale = false
	pub := mocks.NewMockEventPublisher()

	ctrl := newTestController(t, cmd, cr, grid, pub)
	ctrl.tick(context.Background())

	if len(cmd.SetChargingProfileCalls) != 0 {
		t.Errorf("SetChargingProfileCalls = %d, want 0", len(cmd.SetChargingProfileCalls))
	}
}

func TestController_NonChargingConnectorSkipped(t *testing.T) {
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-001"] = charger.Charger{ID: "CHG-001", Online: true}
	cr.Connectors["CHG-001"] = []charger.Connector{
		{ChargerID: "CHG-001", ConnectorID: 1, Status: charger.StatusAvailable},
	}
	grid := mocks.NewMockEnergySource()
	grid.GridPowerW = -4000
	grid.Stale = false
	pub := mocks.NewMockEventPublisher()

	ctrl := newTestController(t, cmd, cr, grid, pub)
	ctrl.tick(context.Background())

	if len(cmd.SetChargingProfileCalls) != 0 {
		t.Errorf("SetChargingProfileCalls = %d, want 0", len(cmd.SetChargingProfileCalls))
	}
}

func TestController_SuspendedEVSEProcessed(t *testing.T) {
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-001"] = charger.Charger{ID: "CHG-001", Online: true}
	cr.Connectors["CHG-001"] = []charger.Connector{
		{ChargerID: "CHG-001", ConnectorID: 1, Status: charger.StatusSuspendedEVSE},
	}
	grid := mocks.NewMockEnergySource()
	grid.GridPowerW = -4000
	grid.Stale = false
	pub := mocks.NewMockEventPublisher()

	ctrl := newTestController(t, cmd, cr, grid, pub)
	ctrl.tick(context.Background())

	if len(cmd.SetChargingProfileCalls) != 1 {
		t.Fatalf("SetChargingProfileCalls = %d, want 1", len(cmd.SetChargingProfileCalls))
	}
	call := cmd.SetChargingProfileCalls[0]
	if call.ChargerID != "CHG-001" {
		t.Errorf("SetChargingProfile(%s, %d, %d), want ChargerID = CHG-001", call.ChargerID, call.ConnectorID, call.LimitAmps)
	}
	if call.ConnectorID != 1 {
		t.Errorf("SetChargingProfile(%s, %d, %d), want ConnectorID = 1", call.ChargerID, call.ConnectorID, call.LimitAmps)
	}
	if call.LimitAmps != 17 {
		t.Errorf("SetChargingProfile(%s, %d, %d), want LimitAmps = 17", call.ChargerID, call.ConnectorID, call.LimitAmps)
	}
}

func TestController_DebounceSkipsUnchangedAmps(t *testing.T) {
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-001"] = charger.Charger{ID: "CHG-001", Online: true}
	cr.Connectors["CHG-001"] = []charger.Connector{
		{ChargerID: "CHG-001", ConnectorID: 1, Status: charger.StatusCharging},
	}
	grid := mocks.NewMockEnergySource()
	grid.GridPowerW = -4000 // produces 17A from calculator
	grid.Stale = false
	pub := mocks.NewMockEventPublisher()

	ctrl := newTestController(t, cmd, cr, grid, pub)

	// First tick — should set profile
	ctrl.tick(context.Background())
	if len(cmd.SetChargingProfileCalls) != 1 {
		t.Fatalf("first tick: SetChargingProfileCalls = %d, want 1", len(cmd.SetChargingProfileCalls))
	}

	// Second tick — same grid power, same amps — should be debounced
	ctrl.tick(context.Background())
	if len(cmd.SetChargingProfileCalls) != 1 {
		t.Fatalf("second tick: SetChargingProfileCalls = %d, want 1 (debounced)", len(cmd.SetChargingProfileCalls))
	}

	// Change grid power to produce different amps — should fire
	grid.GridPowerW = -5000
	ctrl.tick(context.Background())
	if len(cmd.SetChargingProfileCalls) != 2 {
		t.Fatalf("third tick after change: SetChargingProfileCalls = %d, want 2", len(cmd.SetChargingProfileCalls))
	}
}

func TestController_MultiSourceSurplus(t *testing.T) {
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-001"] = charger.Charger{ID: "CHG-001", Online: true}
	cr.Connectors["CHG-001"] = []charger.Connector{
		{ChargerID: "CHG-001", ConnectorID: 1, Status: charger.StatusCharging},
	}
	grid := mocks.NewMockEnergySource()
	grid.SolarPowerW = 6000
	grid.ConsumptionPowerW = 1500
	grid.SolarAvail = true
	grid.ConsumptionAvail = true
	grid.Stale = false
	pub := mocks.NewMockEventPublisher()

	ctrl := newTestController(t, cmd, cr, grid, pub)
	ctrl.tick(context.Background())

	if len(cmd.SetChargingProfileCalls) != 1 {
		t.Fatalf("SetChargingProfileCalls = %d, want 1", len(cmd.SetChargingProfileCalls))
	}
	call := cmd.SetChargingProfileCalls[0]
	if call.LimitAmps != 19 {
		t.Errorf("SetChargingProfile(%s, %d, %d), want LimitAmps = 19 (4500/230)", call.ChargerID, call.ConnectorID, call.LimitAmps)
	}
}

func TestController_ForecastFallbackProfile(t *testing.T) {
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-001"] = charger.Charger{ID: "CHG-001", Online: true}
	cr.Connectors["CHG-001"] = []charger.Connector{
		{ChargerID: "CHG-001", ConnectorID: 1, Status: charger.StatusCharging},
	}
	grid := mocks.NewMockEnergySource()
	grid.GridPowerW = 0
	grid.ForecastPowerW = 4000
	grid.ForecastAvail = true
	grid.ConsumptionPowerW = 1000
	grid.ConsumptionAvail = true
	grid.SolarAvail = false
	grid.Stale = false
	pub := mocks.NewMockEventPublisher()

	ctrl := newTestController(t, cmd, cr, grid, pub)
	ctrl.tick(context.Background())

	if len(cmd.SetChargingProfileCalls) != 1 {
		t.Fatalf("SetChargingProfileCalls = %d, want 1", len(cmd.SetChargingProfileCalls))
	}
	call := cmd.SetChargingProfileCalls[0]
	if call.LimitAmps != 13 {
		t.Errorf("SetChargingProfile(%s, %d, %d), want LimitAmps = 13 (4000-1000)/230", call.ChargerID, call.ConnectorID, call.LimitAmps)
	}
	if len(pub.CurrentPublished) != 1 || pub.CurrentPublished[0].Amps != 13 {
		t.Errorf("CurrentPublished = %+v, want one publish at 13A", pub.CurrentPublished)
	}
}

func TestController_SolarNotAvailable_GridFallback(t *testing.T) {
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-001"] = charger.Charger{ID: "CHG-001", Online: true}
	cr.Connectors["CHG-001"] = []charger.Connector{
		{ChargerID: "CHG-001", ConnectorID: 1, Status: charger.StatusCharging},
	}
	grid := mocks.NewMockEnergySource()
	grid.GridPowerW = -4000
	grid.SolarAvail = false
	grid.ConsumptionAvail = false
	grid.Stale = false
	pub := mocks.NewMockEventPublisher()

	ctrl := newTestController(t, cmd, cr, grid, pub)
	ctrl.tick(context.Background())

	if len(cmd.SetChargingProfileCalls) != 1 {
		t.Fatalf("SetChargingProfileCalls = %d, want 1", len(cmd.SetChargingProfileCalls))
	}
	call := cmd.SetChargingProfileCalls[0]
	if call.LimitAmps != 17 {
		t.Errorf("SetChargingProfile(%s, %d, %d), want LimitAmps = 17 (grid fallback 4000/230)", call.ChargerID, call.ConnectorID, call.LimitAmps)
	}
}

func TestController_SensorDriftDoesNotCrash(t *testing.T) {
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-001"] = charger.Charger{ID: "CHG-001", Online: true}
	cr.Connectors["CHG-001"] = []charger.Connector{
		{ChargerID: "CHG-001", ConnectorID: 1, Status: charger.StatusCharging},
	}
	grid := mocks.NewMockEnergySource()
	grid.SolarPowerW = 8000
	grid.ConsumptionPowerW = 2000
	grid.GridPowerW = 5000
	grid.SolarAvail = true
	grid.ConsumptionAvail = true
	grid.Stale = false
	pub := mocks.NewMockEventPublisher()

	ctrl := newTestController(t, cmd, cr, grid, pub)

	ctrl.tick(context.Background())

	if len(cmd.SetChargingProfileCalls) != 1 {
		t.Fatalf("SetChargingProfileCalls = %d, want 1 (drift warning should not block)", len(cmd.SetChargingProfileCalls))
	}
}

func TestController_SetSafeAmps_RaceFree(t *testing.T) {
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-001"] = charger.Charger{ID: "CHG-001", Online: true}
	cr.Connectors["CHG-001"] = []charger.Connector{
		{ChargerID: "CHG-001", ConnectorID: 1, Status: charger.StatusCharging},
	}
	grid := mocks.NewMockEnergySource()
	grid.Stale = true
	pub := mocks.NewMockEventPublisher()

	ctrl := newTestController(t, cmd, cr, grid, pub)
	done := make(chan struct{})

	go func() {
		defer close(done)
		for i := 0; i < 100; i++ {
			ctrl.tick(context.Background())
		}
	}()

	for i := 0; i < 100; i++ {
		ctrl.SetSafeAmps(6 + i%7)
	}

	<-done
}

func TestController_ManualOverrideSkipsCharger(t *testing.T) {
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-001"] = charger.Charger{ID: "CHG-001", Online: true}
	cr.Connectors["CHG-001"] = []charger.Connector{
		{ChargerID: "CHG-001", ConnectorID: 1, Status: charger.StatusCharging},
	}
	grid := mocks.NewMockEnergySource()
	grid.GridPowerW = -4000
	grid.Stale = false
	pub := mocks.NewMockEventPublisher()

	ctrl := newTestController(t, cmd, cr, grid, pub)

	// First tick — normal, should fire
	ctrl.tick(context.Background())
	if len(cmd.SetChargingProfileCalls) != 1 {
		t.Fatalf("first tick: SetChargingProfileCalls = %d, want 1", len(cmd.SetChargingProfileCalls))
	}

	// Set manual override
	ctrl.SetManualOverride("CHG-001")

	// Second tick — overridden, should skip
	cmd.Reset()
	ctrl.tick(context.Background())
	if len(cmd.SetChargingProfileCalls) != 0 {
		t.Errorf("overridden tick: SetChargingProfileCalls = %d, want 0", len(cmd.SetChargingProfileCalls))
	}
}

func TestController_ManualOverrideClearedAllowsProcessing(t *testing.T) {
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-001"] = charger.Charger{ID: "CHG-001", Online: true}
	cr.Connectors["CHG-001"] = []charger.Connector{
		{ChargerID: "CHG-001", ConnectorID: 1, Status: charger.StatusCharging},
	}
	grid := mocks.NewMockEnergySource()
	grid.GridPowerW = -4000
	grid.Stale = false
	pub := mocks.NewMockEventPublisher()

	ctrl := newTestController(t, cmd, cr, grid, pub)

	ctrl.SetManualOverride("CHG-001")
	ctrl.tick(context.Background())
	if len(cmd.SetChargingProfileCalls) != 0 {
		t.Errorf("overridden tick: should have been skipped")
	}

	// Clear override
	ctrl.ClearManualOverride("CHG-001")

	// Should now process
	cmd.Reset()
	ctrl.tick(context.Background())
	if len(cmd.SetChargingProfileCalls) != 1 {
		t.Fatalf("after clear: SetChargingProfileCalls = %d, want 1", len(cmd.SetChargingProfileCalls))
	}
}

func TestController_ManualOverrideClearAll(t *testing.T) {
	ctrl := newTestController(t,
		mocks.NewMockChargerCommander(),
		mocks.NewMockChargerRepository(),
		mocks.NewMockEnergySource(),
		mocks.NewMockEventPublisher(),
	)

	ctrl.SetManualOverride("CHG-A")
	ctrl.SetManualOverride("CHG-B")

	if !ctrl.IsManualOverride("CHG-A") {
		t.Error("CHG-A should have override set")
	}
	if !ctrl.IsManualOverride("CHG-B") {
		t.Error("CHG-B should have override set")
	}

	ctrl.ClearAllManualOverrides()

	if ctrl.IsManualOverride("CHG-A") {
		t.Error("CHG-A override should be cleared")
	}
	if ctrl.IsManualOverride("CHG-B") {
		t.Error("CHG-B override should be cleared")
	}
}

func TestController_ManualOverridePerCharger(t *testing.T) {
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-A"] = charger.Charger{ID: "CHG-A", Online: true}
	cr.Chargers["CHG-B"] = charger.Charger{ID: "CHG-B", Online: true}
	cr.Connectors["CHG-A"] = []charger.Connector{
		{ChargerID: "CHG-A", ConnectorID: 1, Status: charger.StatusCharging},
	}
	cr.Connectors["CHG-B"] = []charger.Connector{
		{ChargerID: "CHG-B", ConnectorID: 1, Status: charger.StatusCharging},
	}
	grid := mocks.NewMockEnergySource()
	grid.GridPowerW = -4000
	grid.Stale = false
	pub := mocks.NewMockEventPublisher()

	ctrl := newTestController(t, cmd, cr, grid, pub)

	// Override only CHG-A
	ctrl.SetManualOverride("CHG-A")

	ctrl.tick(context.Background())

	// CHG-B should be processed, CHG-A should be skipped
	processed := false
	for _, call := range cmd.SetChargingProfileCalls {
		if call.ChargerID == "CHG-A" {
			t.Error("CHG-A should be skipped but was processed")
		}
		if call.ChargerID == "CHG-B" {
			processed = true
		}
	}
	if !processed {
		t.Error("CHG-B should have been processed but was not")
	}
}

func TestController_SafeStateDedup(t *testing.T) {
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-001"] = charger.Charger{ID: "CHG-001", Online: true}
	cr.Connectors["CHG-001"] = []charger.Connector{
		{ChargerID: "CHG-001", ConnectorID: 1, Status: charger.StatusCharging},
	}
	grid := mocks.NewMockEnergySource()
	grid.GridPowerW = 500 // positive = no surplus, ShouldStop
	grid.Stale = false
	pub := mocks.NewMockEventPublisher()

	ctrl := newTestController(t, cmd, cr, grid, pub)

	// First tick — ShouldStop fires safe state
	ctrl.tick(context.Background())
	if len(cmd.SetChargingProfileCalls) != 1 {
		t.Fatalf("first tick: SetChargingProfileCalls = %d, want 1", len(cmd.SetChargingProfileCalls))
	}
	if cmd.SetChargingProfileCalls[0].LimitAmps != 6 {
		t.Errorf("first tick: LimitAmps = %d, want 6", cmd.SetChargingProfileCalls[0].LimitAmps)
	}

	// Second tick — same state, should be deduped
	ctrl.tick(context.Background())
	if len(cmd.SetChargingProfileCalls) != 1 {
		t.Fatalf("second tick: SetChargingProfileCalls = %d, want 1 (deduped)", len(cmd.SetChargingProfileCalls))
	}

	// Third tick — same state, still deduped
	ctrl.tick(context.Background())
	if len(cmd.SetChargingProfileCalls) != 1 {
		t.Fatalf("third tick: SetChargingProfileCalls = %d, want 1 (deduped)", len(cmd.SetChargingProfileCalls))
	}
}

func TestController_SafeStateDedupResendsAfterLimitChange(t *testing.T) {
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-001"] = charger.Charger{ID: "CHG-001", Online: true}
	cr.Connectors["CHG-001"] = []charger.Connector{
		{ChargerID: "CHG-001", ConnectorID: 1, Status: charger.StatusCharging},
	}
	grid := mocks.NewMockEnergySource()
	grid.GridPowerW = 500
	grid.Stale = false
	pub := mocks.NewMockEventPublisher()

	ctrl := newTestController(t, cmd, cr, grid, pub)

	// First tick — calculator in holding state (not yet isStopped), sets 6A via normal path
	ctrl.tick(context.Background())
	if len(cmd.SetChargingProfileCalls) != 1 {
		t.Fatalf("first tick: calls = %d, want 1", len(cmd.SetChargingProfileCalls))
	}

	// Pre-seed lastSetAmps with a higher value so the safe path dedup detects the change.
	// This simulates the scenario where the controller had been running at a higher amp
	// before grid data dropped below threshold.
	ctrl.lastSetAmps.Store("CHG-001:1", 16)

	// Change safe amps to 10 — ShouldStop path should re-fire with the new safe limit
	ctrl.SetSafeAmps(10)

	// Need 2 more ticks to push the calculator into isStopped (> stopConfirmTicks)
	ctrl.tick(context.Background())
	ctrl.tick(context.Background())

	t.Logf("calls=%d safeAmps=%d", len(cmd.SetChargingProfileCalls), ctrl.safeAmps.Load())
	if len(cmd.SetChargingProfileCalls) < 2 {
		t.Fatalf("after safeAmps change: calls = %d, want >= 2 (safe state should re-fire at 10A)", len(cmd.SetChargingProfileCalls))
	}
}

func TestController_RevertAllToSafeDedup(t *testing.T) {
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-A"] = charger.Charger{ID: "CHG-A", Online: true}
	cr.Chargers["CHG-B"] = charger.Charger{ID: "CHG-B", Online: true}
	cr.Connectors["CHG-A"] = []charger.Connector{
		{ChargerID: "CHG-A", ConnectorID: 1, Status: charger.StatusCharging},
	}
	cr.Connectors["CHG-B"] = []charger.Connector{
		{ChargerID: "CHG-B", ConnectorID: 1, Status: charger.StatusCharging},
	}
	grid := mocks.NewMockEnergySource()
	grid.Stale = true
	pub := mocks.NewMockEventPublisher()

	ctrl := newTestController(t, cmd, cr, grid, pub)

	// First stale tick — both chargers should get safe state
	ctrl.tick(context.Background())
	if len(cmd.SetChargingProfileCalls) != 2 {
		t.Fatalf("first stale tick: calls = %d, want 2", len(cmd.SetChargingProfileCalls))
	}

	// Second stale tick — deduped, should be 0 new calls
	ctrl.tick(context.Background())
	if len(cmd.SetChargingProfileCalls) != 2 {
		t.Fatalf("second stale tick: calls = %d, want 2 (deduped)", len(cmd.SetChargingProfileCalls))
	}
}

func TestController_RevertAllToSafeFiresForOverrideChargers(t *testing.T) {
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-OVR"] = charger.Charger{ID: "CHG-OVR", Online: true}
	cr.Connectors["CHG-OVR"] = []charger.Connector{
		{ChargerID: "CHG-OVR", ConnectorID: 1, Status: charger.StatusCharging},
	}
	grid := mocks.NewMockEnergySource()
	grid.Stale = false
	pub := mocks.NewMockEventPublisher()

	ctrl := newTestController(t, cmd, cr, grid, pub)

	// Set override
	ctrl.SetManualOverride("CHG-OVR")

	// Normal tick with override — should skip
	ctrl.tick(context.Background())
	if len(cmd.SetChargingProfileCalls) != 0 {
		t.Errorf("normal tick with override: calls = %d, want 0", len(cmd.SetChargingProfileCalls))
	}

	// Stale grid — should NOT be blocked by override (safety path)
	grid.Stale = true
	ctrl.tick(context.Background())
	if len(cmd.SetChargingProfileCalls) != 1 {
		t.Fatalf("stale tick with override: calls = %d, want 1 (safety override)", len(cmd.SetChargingProfileCalls))
	}
}

func TestController_RevertAllToSafeDedupStillFiresOnAmpsChange(t *testing.T) {
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-A"] = charger.Charger{ID: "CHG-A", Online: true}
	cr.Connectors["CHG-A"] = []charger.Connector{
		{ChargerID: "CHG-A", ConnectorID: 1, Status: charger.StatusCharging},
	}
	grid := mocks.NewMockEnergySource()
	grid.Stale = true
	pub := mocks.NewMockEventPublisher()

	ctrl := newTestController(t, cmd, cr, grid, pub)

	// First stale tick — 6A safe state
	ctrl.tick(context.Background())
	if len(cmd.SetChargingProfileCalls) != 1 {
		t.Fatalf("first: calls = %d, want 1", len(cmd.SetChargingProfileCalls))
	}

	// Second stale tick — deduped
	ctrl.tick(context.Background())
	if len(cmd.SetChargingProfileCalls) != 1 {
		t.Fatalf("second: calls = %d, want 1 (deduped)", len(cmd.SetChargingProfileCalls))
	}

	// Change safe amps and tick again — should re-fire
	ctrl.SetSafeAmps(10)
	ctrl.tick(context.Background())
	if len(cmd.SetChargingProfileCalls) != 2 {
		t.Fatalf("after safeAmps change: calls = %d, want 2", len(cmd.SetChargingProfileCalls))
	}
	if cmd.SetChargingProfileCalls[1].LimitAmps != 10 {
		t.Errorf("second call: LimitAmps = %d, want 10", cmd.SetChargingProfileCalls[1].LimitAmps)
	}
}

func TestController_ManualOverrideConcurrent(t *testing.T) {
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-A"] = charger.Charger{ID: "CHG-A", Online: true}
	cr.Connectors["CHG-A"] = []charger.Connector{
		{ChargerID: "CHG-A", ConnectorID: 1, Status: charger.StatusCharging},
	}
	grid := mocks.NewMockEnergySource()
	grid.Stale = true
	pub := mocks.NewMockEventPublisher()

	ctrl := newTestController(t, cmd, cr, grid, pub)
	done := make(chan struct{})

	go func() {
		defer close(done)
		for i := 0; i < 100; i++ {
			ctrl.SetManualOverride("CHG-A")
			ctrl.ClearManualOverride("CHG-A")
			ctrl.ClearAllManualOverrides()
		}
	}()

	for i := 0; i < 100; i++ {
		ctrl.tick(context.Background())
	}

	<-done
}

func TestController_SolarGateStopsBelowThreshold(t *testing.T) {
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-A"] = charger.Charger{ID: "CHG-A", Online: true}
	cr.Connectors["CHG-A"] = []charger.Connector{
		{ChargerID: "CHG-A", ConnectorID: 1, Status: charger.StatusCharging},
	}
	sr := mocks.NewMockSessionRepository()
	sr.Sessions["sess-1"] = session.Session{
		ID:            "sess-1",
		TransactionID: 42,
		ChargerID:     "CHG-A",
		ConnectorID:   1,
		StartedAt:     time.Now(),
	}
	grid := mocks.NewMockEnergySource()
	grid.SolarPowerW = 500
	grid.SolarAvail = true
	grid.Stale = false
	pub := mocks.NewMockEventPublisher()

	ctrl := newTestController(t, cmd, cr, grid, pub)
	ctrl.sessionRepo = sr
	ctrl.SetSolarThreshold(1000)

	for i := 0; i < solarGateStopTicks; i++ {
		ctrl.tick(context.Background())
	}

	if len(cmd.RemoteStopCalls) != 1 {
		t.Fatalf("RemoteStopCalls = %d, want 1 after %d ticks", len(cmd.RemoteStopCalls), solarGateStopTicks)
	}
	call := cmd.RemoteStopCalls[0]
	if call.ChargerID != "CHG-A" {
		t.Errorf("RemoteStop charger = %s, want CHG-A", call.ChargerID)
	}
	if call.TransactionID != 42 {
		t.Errorf("RemoteStop txID = %d, want 42", call.TransactionID)
	}

	if len(cmd.SetChargingProfileCalls) != 0 {
		t.Errorf("SetChargingProfileCalls should be 0 (gate stopped, processCharger skipped), got %d", len(cmd.SetChargingProfileCalls))
	}

	_, stopped := ctrl.solarGateStopped.Load("CHG-A")
	if !stopped {
		t.Error("CHG-A should be in solarGateStopped")
	}
}

func TestController_SolarGateRestoresAboveThreshold(t *testing.T) {
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-A"] = charger.Charger{ID: "CHG-A", Online: true}
	cr.Connectors["CHG-A"] = []charger.Connector{
		{ChargerID: "CHG-A", ConnectorID: 1, Status: charger.StatusCharging},
	}
	sr := mocks.NewMockSessionRepository()
	grid := mocks.NewMockEnergySource()
	grid.SolarPowerW = 1500
	grid.SolarAvail = true
	grid.Stale = false
	pub := mocks.NewMockEventPublisher()

	ctrl := newTestController(t, cmd, cr, grid, pub)
	ctrl.sessionRepo = sr
	ctrl.SetSolarThreshold(1000)

	// Pre-seed solarGateStopped
	ctrl.solarGateStopped.Store("CHG-A", struct{}{})

	for i := 0; i < solarGateStartTicks; i++ {
		ctrl.tick(context.Background())
	}

	if len(cmd.RemoteStartCalls) != 1 {
		t.Fatalf("RemoteStartCalls = %d, want 1 after %d ticks", len(cmd.RemoteStartCalls), solarGateStartTicks)
	}
	call := cmd.RemoteStartCalls[0]
	if call.ChargerID != "CHG-A" {
		t.Errorf("RemoteStart charger = %s, want CHG-A", call.ChargerID)
	}
	if call.ConnectorID != 1 {
		t.Errorf("RemoteStart connector = %d, want 1", call.ConnectorID)
	}
	if call.IDTag != "solar" {
		t.Errorf("RemoteStart IDTag = %q, want \"solar\"", call.IDTag)
	}

	_, stopped := ctrl.solarGateStopped.Load("CHG-A")
	if stopped {
		t.Error("CHG-A should be removed from solarGateStopped after restore")
	}
}

func TestController_SolarGateSkipsManualOverride(t *testing.T) {
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-A"] = charger.Charger{ID: "CHG-A", Online: true}
	cr.Connectors["CHG-A"] = []charger.Connector{
		{ChargerID: "CHG-A", ConnectorID: 1, Status: charger.StatusCharging},
	}
	sr := mocks.NewMockSessionRepository()
	sr.Sessions["sess-1"] = session.Session{
		ID:            "sess-1",
		TransactionID: 42,
		ChargerID:     "CHG-A",
		ConnectorID:   1,
		StartedAt:     time.Now(),
	}
	grid := mocks.NewMockEnergySource()
	grid.SolarPowerW = 500
	grid.SolarAvail = true
	grid.Stale = false
	pub := mocks.NewMockEventPublisher()

	ctrl := newTestController(t, cmd, cr, grid, pub)
	ctrl.sessionRepo = sr
	ctrl.SetSolarThreshold(1000)
	ctrl.SetManualOverride("CHG-A")

	for i := 0; i < solarGateStopTicks; i++ {
		ctrl.tick(context.Background())
	}

	if len(cmd.RemoteStopCalls) != 0 {
		t.Errorf("RemoteStopCalls = %d, want 0 (manual override should skip)", len(cmd.RemoteStopCalls))
	}

	_, stopped := ctrl.solarGateStopped.Load("CHG-A")
	if stopped {
		t.Error("CHG-A should NOT be in solarGateStopped (manual override skipped)")
	}
}

func TestController_SolarGateDisabledAtZero(t *testing.T) {
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-A"] = charger.Charger{ID: "CHG-A", Online: true}
	cr.Connectors["CHG-A"] = []charger.Connector{
		{ChargerID: "CHG-A", ConnectorID: 1, Status: charger.StatusCharging},
	}
	sr := mocks.NewMockSessionRepository()
	grid := mocks.NewMockEnergySource()
	grid.GridPowerW = -4000
	grid.SolarAvail = true
	grid.SolarPowerW = 500
	grid.Stale = false
	pub := mocks.NewMockEventPublisher()

	ctrl := newTestController(t, cmd, cr, grid, pub)
	ctrl.sessionRepo = sr
	ctrl.SetSolarThreshold(0)

	ctrl.tick(context.Background())

	// Normal processCharger should run (surplus adjustment)
	if len(cmd.SetChargingProfileCalls) != 1 {
		t.Errorf("SetChargingProfileCalls = %d, want 1 (normal processCharger should run)", len(cmd.SetChargingProfileCalls))
	}

	if len(cmd.RemoteStopCalls) != 0 {
		t.Errorf("RemoteStopCalls = %d, want 0 (gate disabled)", len(cmd.RemoteStopCalls))
	}
}

func TestController_SolarGateClearedOfflineChargers(t *testing.T) {
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-A"] = charger.Charger{ID: "CHG-A", Online: true}
	cr.Chargers["CHG-B"] = charger.Charger{ID: "CHG-B", Online: false}
	cr.Connectors["CHG-A"] = []charger.Connector{
		{ChargerID: "CHG-A", ConnectorID: 1, Status: charger.StatusCharging},
	}
	sr := mocks.NewMockSessionRepository()
	sr.Sessions["sess-1"] = session.Session{
		ID:            "sess-1",
		TransactionID: 42,
		ChargerID:     "CHG-A",
		ConnectorID:   1,
		StartedAt:     time.Now(),
	}
	grid := mocks.NewMockEnergySource()
	grid.SolarPowerW = 500
	grid.SolarAvail = true
	grid.Stale = false
	pub := mocks.NewMockEventPublisher()

	ctrl := newTestController(t, cmd, cr, grid, pub)
	ctrl.sessionRepo = sr
	ctrl.SetSolarThreshold(1000)

	// Pre-seed solarGateStopped for both chargers (simulating prior stops)
	ctrl.solarGateStopped.Store("CHG-A", struct{}{})
	ctrl.solarGateStopped.Store("CHG-B", struct{}{})

	ctrl.tick(context.Background())

	// CHG-B should be cleared from solarGateStopped because it went offline
	_, stopped := ctrl.solarGateStopped.Load("CHG-B")
	if stopped {
		t.Error("CHG-B should be removed from solarGateStopped (went offline)")
	}
}

func TestController_SolarGateDebouncesStop(t *testing.T) {
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-A"] = charger.Charger{ID: "CHG-A", Online: true}
	cr.Connectors["CHG-A"] = []charger.Connector{
		{ChargerID: "CHG-A", ConnectorID: 1, Status: charger.StatusCharging},
	}
	sr := mocks.NewMockSessionRepository()
	sr.Sessions["sess-1"] = session.Session{
		ID: "sess-1", TransactionID: 42, ChargerID: "CHG-A", ConnectorID: 1, StartedAt: time.Now(),
	}
	grid := mocks.NewMockEnergySource()
	grid.SolarPowerW = 500
	grid.SolarAvail = true
	grid.Stale = false
	pub := mocks.NewMockEventPublisher()

	ctrl := newTestController(t, cmd, cr, grid, pub)
	ctrl.sessionRepo = sr
	ctrl.SetSolarThreshold(1000)

	for i := 0; i < solarGateStopTicks-1; i++ {
		ctrl.tick(context.Background())
	}
	if len(cmd.RemoteStopCalls) != 0 {
		t.Fatalf("RemoteStopCalls after %d ticks = %d, want 0 (debouncing)", solarGateStopTicks-1, len(cmd.RemoteStopCalls))
	}

	grid.SolarPowerW = 1500
	for i := 0; i < solarGateStartTicks; i++ {
		ctrl.tick(context.Background())
	}
	if len(cmd.RemoteStopCalls) != 0 {
		t.Errorf("RemoteStopCalls = %d, want 0 (solar recovered before stop fired)", len(cmd.RemoteStopCalls))
	}
}

func TestController_SolarGateRetriesStopRefusedByCooldown(t *testing.T) {
	cmd, _, _, _, ctrl := newGatedCharger(t)
	cmd.RemoteStopErr = errors.New("contactor protection: CHG-A on cooldown for 2m50s")

	for i := 0; i < solarGateStopTicks; i++ {
		ctrl.tick(context.Background())
	}
	if len(cmd.RemoteStopCalls) != 1 {
		t.Fatalf("RemoteStopCalls = %d, want 1 refused attempt", len(cmd.RemoteStopCalls))
	}

	cmd.RemoteStopErr = nil
	ctrl.tick(context.Background())
	if len(cmd.RemoteStopCalls) != 2 {
		t.Errorf("RemoteStopCalls = %d, want 2: a stop refused by the contactor cooldown is retried on the next tick", len(cmd.RemoteStopCalls))
	}
}

func TestController_SolarGateDoesNotResumeChargeItNeverStopped(t *testing.T) {
	cmd, _, _, grid, ctrl := newGatedCharger(t)
	cmd.RemoteStopErr = errors.New("contactor protection: CHG-A on cooldown for 2m50s")

	for i := 0; i < solarGateStopTicks; i++ {
		ctrl.tick(context.Background())
	}

	grid.SolarPowerW = 1500
	for i := 0; i < solarGateStartTicks; i++ {
		ctrl.tick(context.Background())
	}
	if len(cmd.RemoteStartCalls) != 0 {
		t.Errorf("RemoteStartCalls = %d, want 0: the gate never stopped this charge, so it has nothing to resume", len(cmd.RemoteStartCalls))
	}
}

func TestController_SolarGateRetriesResumeRefusedByCooldown(t *testing.T) {
	cmd, cr, sr, grid, ctrl := newGatedCharger(t)

	for i := 0; i < solarGateStopTicks; i++ {
		ctrl.tick(context.Background())
	}
	if len(cmd.RemoteStopCalls) != 1 {
		t.Fatalf("RemoteStopCalls = %d, want 1: the gate stopped the charge", len(cmd.RemoteStopCalls))
	}

	endGateSession(cr, sr)

	grid.SolarPowerW = 1500
	cmd.RemoteStartErr = cooldownRefusal
	for i := 0; i < solarGateStartTicks; i++ {
		ctrl.tick(context.Background())
	}
	if len(cmd.RemoteStartCalls) != 1 {
		t.Fatalf("RemoteStartCalls = %d, want 1 refused attempt", len(cmd.RemoteStartCalls))
	}

	cmd.RemoteStartErr = nil
	ctrl.tick(context.Background())
	if len(cmd.RemoteStartCalls) != 2 {
		t.Errorf("RemoteStartCalls = %d, want 2: a restart refused by the contactor cooldown is retried on the next tick", len(cmd.RemoteStartCalls))
	}
}

func TestController_SolarGateDoesNotRetryOtherRestartFailures(t *testing.T) {
	cmd, cr, sr, grid, ctrl := newGatedCharger(t)

	for i := 0; i < solarGateStopTicks; i++ {
		ctrl.tick(context.Background())
	}
	endGateSession(cr, sr)

	grid.SolarPowerW = 1500
	cmd.RemoteStartErr = errors.New("charger rejected remote start: Rejected")
	for i := 0; i < solarGateStartTicks+2; i++ {
		ctrl.tick(context.Background())
	}
	if len(cmd.RemoteStartCalls) != 1 {
		t.Errorf("RemoteStartCalls = %d, want 1: a restart refused for another reason than the cooldown is not retried", len(cmd.RemoteStartCalls))
	}
}

func TestController_LowSurplusDefaultClampsToMinAmps(t *testing.T) {
	cmd, _, _, grid, ctrl := newSurplusCharger(t)

	// 300 W of surplus cannot carry 6 A on 230 V.
	grid.SolarPowerW = 800
	grid.ConsumptionPowerW = 500
	grid.ConsumptionAvail = true

	for i := 0; i < 6; i++ {
		ctrl.tick(context.Background())
	}

	if len(cmd.RemoteStopCalls) != 0 {
		t.Errorf("RemoteStopCalls = %d, want 0 in the default mode", len(cmd.RemoteStopCalls))
	}
	if len(cmd.SetChargingProfileCalls) == 0 {
		t.Fatalf("SetChargingProfileCalls = 0, want a clamp to the minimum")
	}
	for _, call := range cmd.SetChargingProfileCalls {
		if call.LimitAmps != 6 {
			t.Errorf("SetChargingProfile limit = %d, want 6", call.LimitAmps)
		}
	}
}

func TestController_LowSurplusStopStopsAndRestarts(t *testing.T) {
	cmd, cr, sr, grid, ctrl := newSurplusCharger(t)
	ctrl.SetStopOnLowSurplus(true)

	grid.SolarPowerW = 800
	grid.ConsumptionPowerW = 500
	grid.ConsumptionAvail = true

	// The calculator's own debounce must elapse before the stop fires.
	for i := 0; i < 2; i++ {
		ctrl.tick(context.Background())
	}
	if len(cmd.RemoteStopCalls) != 0 {
		t.Fatalf("RemoteStopCalls = %d after 2 ticks, want 0 (debouncing)", len(cmd.RemoteStopCalls))
	}

	ctrl.tick(context.Background())
	if len(cmd.RemoteStopCalls) != 1 {
		t.Fatalf("RemoteStopCalls = %d, want 1 once the surplus stayed below the minimum", len(cmd.RemoteStopCalls))
	}
	if cmd.RemoteStopCalls[0].TransactionID != 42 {
		t.Errorf("RemoteStop transaction = %d, want 42", cmd.RemoteStopCalls[0].TransactionID)
	}

	// The charger confirms the stop.
	endSurplusSession(cr, sr)

	// No restart while the surplus is still below the minimum.
	ctrl.tick(context.Background())
	if len(cmd.RemoteStartCalls) != 0 {
		t.Fatalf("RemoteStartCalls = %d, want 0 while the surplus stays low", len(cmd.RemoteStartCalls))
	}

	// Surplus returns. The calculator needs its own debounce before it stops
	// reporting ShouldStop.
	grid.SolarPowerW = 5000
	for i := 0; i < 3; i++ {
		ctrl.tick(context.Background())
	}
	if len(cmd.RemoteStartCalls) != 1 {
		t.Fatalf("RemoteStartCalls = %d, want 1 once the surplus returned", len(cmd.RemoteStartCalls))
	}
	if cmd.RemoteStartCalls[0].IDTag != "solar" {
		t.Errorf("RemoteStart idTag = %q, want \"solar\"", cmd.RemoteStartCalls[0].IDTag)
	}
}

func TestController_LowSurplusStopRetriesRefusedStop(t *testing.T) {
	cmd, _, _, grid, ctrl := newSurplusCharger(t)
	ctrl.SetStopOnLowSurplus(true)
	grid.SolarPowerW = 800
	grid.ConsumptionPowerW = 500
	grid.ConsumptionAvail = true

	cmd.RemoteStopErr = cooldownRefusal
	for i := 0; i < 3; i++ {
		ctrl.tick(context.Background())
	}
	if len(cmd.RemoteStopCalls) != 1 {
		t.Fatalf("RemoteStopCalls = %d, want 1 refused attempt", len(cmd.RemoteStopCalls))
	}

	cmd.RemoteStopErr = nil
	ctrl.tick(context.Background())
	if len(cmd.RemoteStopCalls) != 2 {
		t.Errorf("RemoteStopCalls = %d, want 2: a stop refused by the contactor cooldown is retried", len(cmd.RemoteStopCalls))
	}
}

func TestController_LowSurplusStopHandsOffConnectorSomeoneElseStarted(t *testing.T) {
	cmd, cr, sr, grid, ctrl := newSurplusCharger(t)
	ctrl.SetStopOnLowSurplus(true)
	grid.SolarPowerW = 800
	grid.ConsumptionPowerW = 500
	grid.ConsumptionAvail = true

	for i := 0; i < 3; i++ {
		ctrl.tick(context.Background())
	}
	if len(cmd.RemoteStopCalls) != 1 {
		t.Fatalf("RemoteStopCalls = %d, want 1", len(cmd.RemoteStopCalls))
	}

	// The stop ends the session, then a different transaction appears: someone
	// plugged in and started it themselves while the surplus was still low.
	endSurplusSession(cr, sr)
	sr.Sessions["sess-2"] = session.Session{
		ID: "sess-2", TransactionID: 99, ChargerID: "CHG-A", ConnectorID: 1, StartedAt: time.Now(),
	}
	cr.Connectors["CHG-A"] = []charger.Connector{
		{ChargerID: "CHG-A", ConnectorID: 1, Status: charger.StatusCharging},
	}

	ctrl.tick(context.Background())

	if len(cmd.RemoteStartCalls) != 0 {
		t.Errorf("RemoteStartCalls = %d, want 0: the controller must not restart a charge it did not stop", len(cmd.RemoteStartCalls))
	}
	if len(cmd.RemoteStopCalls) != 1 {
		t.Errorf("RemoteStopCalls = %d, want 1: the new transaction is left alone for this tick", len(cmd.RemoteStopCalls))
	}
}

// newSurplusCharger returns a controller with no solar gate, one online
// charging connector and an active transaction, driven by a surplus the test
// controls through solar and consumption.
func newSurplusCharger(t *testing.T) (*mocks.MockChargerCommander, *mocks.MockChargerRepository, *mocks.MockSessionRepository, *mocks.MockEnergySource, *Controller) {
	t.Helper()
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-A"] = charger.Charger{ID: "CHG-A", Online: true}
	cr.Connectors["CHG-A"] = []charger.Connector{
		{ChargerID: "CHG-A", ConnectorID: 1, Status: charger.StatusCharging},
	}
	sr := mocks.NewMockSessionRepository()
	sr.Sessions["sess-1"] = session.Session{
		ID: "sess-1", TransactionID: 42, ChargerID: "CHG-A", ConnectorID: 1, StartedAt: time.Now(),
	}
	grid := mocks.NewMockEnergySource()
	grid.Stale = false
	grid.SolarAvail = true
	grid.ConsumptionAvail = true

	ctrl := newTestController(t, cmd, cr, grid, mocks.NewMockEventPublisher())
	ctrl.sessionRepo = sr
	return cmd, cr, sr, grid, ctrl
}

// endSurplusSession plays what the charger reports after it accepted a stop.
func endSurplusSession(cr *mocks.MockChargerRepository, sr *mocks.MockSessionRepository) {
	ended := time.Now()
	sess := sr.Sessions["sess-1"]
	sess.StoppedAt = &ended
	sr.Sessions["sess-1"] = sess
	cr.Connectors["CHG-A"] = []charger.Connector{
		{ChargerID: "CHG-A", ConnectorID: 1, Status: charger.StatusAvailable},
	}
}

// cooldownRefusal is the error the commander returns while the contactor
// cooldown rejects a command.
var cooldownRefusal = fmt.Errorf("%w: CHG-A on cooldown for 2m50s", errContactorCooldown)

// endGateSession plays what the charger reports after it accepted a stop.
func endGateSession(cr *mocks.MockChargerRepository, sr *mocks.MockSessionRepository) {
	ended := time.Now()
	sess := sr.Sessions["sess-1"]
	sess.StoppedAt = &ended
	sr.Sessions["sess-1"] = sess
	cr.Connectors["CHG-A"] = []charger.Connector{
		{ChargerID: "CHG-A", ConnectorID: 1, Status: charger.StatusAvailable},
	}
}

// newGatedCharger returns a controller whose solar gate (1000 W) is closed on
// one charger with an active transaction, plus the fixtures that drive it.
func newGatedCharger(t *testing.T) (*mocks.MockChargerCommander, *mocks.MockChargerRepository, *mocks.MockSessionRepository, *mocks.MockEnergySource, *Controller) {
	t.Helper()
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-A"] = charger.Charger{ID: "CHG-A", Online: true}
	cr.Connectors["CHG-A"] = []charger.Connector{
		{ChargerID: "CHG-A", ConnectorID: 1, Status: charger.StatusCharging},
	}
	sr := mocks.NewMockSessionRepository()
	sr.Sessions["sess-1"] = session.Session{
		ID: "sess-1", TransactionID: 42, ChargerID: "CHG-A", ConnectorID: 1, StartedAt: time.Now(),
	}
	grid := mocks.NewMockEnergySource()
	grid.SolarPowerW = 500
	grid.SolarAvail = true
	grid.Stale = false

	ctrl := newTestController(t, cmd, cr, grid, mocks.NewMockEventPublisher())
	ctrl.sessionRepo = sr
	ctrl.SetSolarThreshold(1000)
	return cmd, cr, sr, grid, ctrl
}

// newScheduleCharger returns one online charging charger with an active
// transaction plus its publisher, for scheduled charging tests.
func newScheduleCharger(t *testing.T) (*mocks.MockChargerCommander, *mocks.MockChargerRepository, *mocks.MockSessionRepository, *mocks.MockEnergySource, *mocks.MockEventPublisher, *Controller) {
	t.Helper()
	cmd := mocks.NewMockChargerCommander()
	cr := mocks.NewMockChargerRepository()
	cr.Chargers["CHG-A"] = charger.Charger{ID: "CHG-A", Online: true}
	cr.Connectors["CHG-A"] = []charger.Connector{
		{ChargerID: "CHG-A", ConnectorID: 1, Status: charger.StatusCharging},
	}
	sr := mocks.NewMockSessionRepository()
	sr.Sessions["sess-1"] = session.Session{
		ID: "sess-1", TransactionID: 42, ChargerID: "CHG-A", ConnectorID: 1, StartedAt: time.Now(),
	}
	grid := mocks.NewMockEnergySource()
	grid.Stale = false
	grid.SolarAvail = true
	grid.ConsumptionAvail = true
	pub := mocks.NewMockEventPublisher()
	ctrl := newTestController(t, cmd, cr, grid, pub)
	ctrl.sessionRepo = sr
	return cmd, cr, sr, grid, pub, ctrl
}

func mustControllerSchedule(t *testing.T, mode, start, end string, days []string, tz string) *smartcharging.Schedule {
	t.Helper()
	s, err := smartcharging.NewSchedule(mode, start, end, days, tz)
	if err != nil {
		t.Fatalf("NewSchedule(%q, %q, %q, %v, %q): %v", mode, start, end, days, tz, err)
	}
	return s
}

type recordingEmitter struct {
	events []pkgcsms.Event
}

func (e *recordingEmitter) Emit(ev pkgcsms.Event) {
	e.events = append(e.events, ev)
}

func TestController_ScheduleWindowSetsConfiguredAmps(t *testing.T) {
	cmd, _, _, grid, pub, ctrl := newScheduleCharger(t)
	grid.GridPowerW = -4000
	grid.SolarPowerW = 500
	grid.ConsumptionPowerW = 500
	ctrl.SetSolarThreshold(1000)
	ctrl.SetSchedule(mustControllerSchedule(t, "offpeak", "22:00", "06:00", nil, "UTC"), 24)
	inside := time.Date(2024, 1, 1, 23, 0, 0, 0, time.UTC)
	ctrl.now = func() time.Time { return inside }
	emit := &recordingEmitter{}
	ctrl.SetEmitter(emit)

	ctrl.tick(context.Background())

	if len(cmd.SetChargingProfileCalls) != 1 {
		t.Fatalf("SetChargingProfileCalls = %d, want 1", len(cmd.SetChargingProfileCalls))
	}
	call := cmd.SetChargingProfileCalls[0]
	if call.ChargerID != "CHG-A" || call.ConnectorID != 1 || call.LimitAmps != 24 {
		t.Errorf("SetChargingProfile(%s, %d, %d), want CHG-A, 1, 24 (window amps override solar/grid)", call.ChargerID, call.ConnectorID, call.LimitAmps)
	}
	if len(cmd.RemoteStopCalls) != 0 {
		t.Errorf("RemoteStopCalls = %d, want 0 inside window", len(cmd.RemoteStopCalls))
	}
	if len(pub.CurrentPublished) != 1 || pub.CurrentPublished[0].Amps != 24 {
		t.Errorf("CurrentPublished = %+v, want one publish at 24A", pub.CurrentPublished)
	}
	if len(emit.events) != 1 {
		t.Fatalf("emitted events = %d, want 1 ChargingProfileUpdated", len(emit.events))
	}
	ev, ok := emit.events[0].(pkgcsms.ChargingProfileUpdated)
	if !ok {
		t.Fatalf("emitted event = %T, want ChargingProfileUpdated", emit.events[0])
	}
	if ev.Timestamp != inside || ev.LimitAmps != 24 || ev.ShouldStop || ev.Reason != "charging window" {
		t.Errorf("event = %+v, want timestamp %s, 24A, ShouldStop false, reason charging window", ev, inside)
	}

	cmd.Reset()
	pub.Reset()
	emit.events = nil
	ctrl.tick(context.Background())
	if len(cmd.SetChargingProfileCalls) != 0 {
		t.Errorf("second tick SetChargingProfileCalls = %d, want 0 (deduped)", len(cmd.SetChargingProfileCalls))
	}
	if len(pub.CurrentPublished) != 0 {
		t.Errorf("second tick CurrentPublished = %d, want 0 (deduped)", len(pub.CurrentPublished))
	}
	if len(emit.events) != 0 {
		t.Errorf("second tick emitted events = %d, want 0 (stop state unchanged)", len(emit.events))
	}
}

func TestController_ScheduleOffpeakOutsideStopsAndDedupes(t *testing.T) {
	cmd, _, _, _, _, ctrl := newScheduleCharger(t)
	ctrl.SetSchedule(mustControllerSchedule(t, "offpeak", "22:00", "06:00", nil, "UTC"), 24)
	outside := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	ctrl.now = func() time.Time { return outside }

	ctrl.tick(context.Background())

	if len(cmd.RemoteStopCalls) != 1 {
		t.Fatalf("RemoteStopCalls = %d, want 1", len(cmd.RemoteStopCalls))
	}
	if cmd.RemoteStopCalls[0].TransactionID != 42 {
		t.Errorf("RemoteStop tx = %d, want 42", cmd.RemoteStopCalls[0].TransactionID)
	}
	if len(cmd.SetChargingProfileCalls) != 0 {
		t.Errorf("SetChargingProfileCalls = %d, want 0 outside offpeak window", len(cmd.SetChargingProfileCalls))
	}
	if _, ok := ctrl.scheduleStopped.Load("CHG-A"); !ok {
		t.Error("CHG-A should be marked in scheduleStopped after accepted stop")
	}
	tx, ok := ctrl.scheduleStopTx.Load("CHG-A:1")
	if !ok || tx.(int) != 42 {
		t.Errorf("scheduleStopTx[CHG-A:1] = %v, want 42", tx)
	}

	ctrl.tick(context.Background())
	if len(cmd.RemoteStopCalls) != 1 {
		t.Errorf("second tick RemoteStopCalls = %d, want 1 (deduped while tx still active)", len(cmd.RemoteStopCalls))
	}
	if _, ok := ctrl.scheduleStopped.Load("CHG-A"); !ok {
		t.Error("CHG-A should stay marked in scheduleStopped while the stop waits for confirmation")
	}
}

func TestController_ScheduleOffpeakStopsNewTransactionOutsideWindow(t *testing.T) {
	cmd, cr, sr, _, _, ctrl := newScheduleCharger(t)
	ctrl.SetSchedule(mustControllerSchedule(t, "offpeak", "22:00", "06:00", nil, "UTC"), 24)
	outside := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	ctrl.now = func() time.Time { return outside }

	ctrl.tick(context.Background())
	if len(cmd.RemoteStopCalls) != 1 {
		t.Fatalf("first tick RemoteStopCalls = %d, want 1", len(cmd.RemoteStopCalls))
	}

	endGateSession(cr, sr)
	sr.Sessions["sess-2"] = session.Session{
		ID: "sess-2", TransactionID: 99, ChargerID: "CHG-A", ConnectorID: 1, StartedAt: time.Now(),
	}
	cr.Connectors["CHG-A"] = []charger.Connector{
		{ChargerID: "CHG-A", ConnectorID: 1, Status: charger.StatusCharging},
	}

	ctrl.tick(context.Background())

	if len(cmd.RemoteStopCalls) != 2 {
		t.Fatalf("RemoteStopCalls = %d, want 2 (new transaction stopped outside window)", len(cmd.RemoteStopCalls))
	}
	if cmd.RemoteStopCalls[1].TransactionID != 99 {
		t.Errorf("second RemoteStop tx = %d, want 99", cmd.RemoteStopCalls[1].TransactionID)
	}
	tx, ok := ctrl.scheduleStopTx.Load("CHG-A:1")
	if !ok || tx.(int) != 99 {
		t.Errorf("scheduleStopTx[CHG-A:1] = %v, want 99", tx)
	}
	if _, ok := ctrl.scheduleStopped.Load("CHG-A"); !ok {
		t.Error("CHG-A should be marked in scheduleStopped")
	}
}

func TestController_ScheduleOffpeakRetriesStopRefusedByCooldown(t *testing.T) {
	cmd, _, _, _, _, ctrl := newScheduleCharger(t)
	ctrl.SetSchedule(mustControllerSchedule(t, "offpeak", "22:00", "06:00", nil, "UTC"), 24)
	outside := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	ctrl.now = func() time.Time { return outside }

	cmd.RemoteStopErr = cooldownRefusal
	ctrl.tick(context.Background())
	if len(cmd.RemoteStopCalls) != 1 {
		t.Fatalf("RemoteStopCalls = %d, want 1 refused attempt", len(cmd.RemoteStopCalls))
	}
	if _, ok := ctrl.scheduleStopped.Load("CHG-A"); ok {
		t.Error("CHG-A should not be marked stopped when the stop was refused")
	}
	if _, ok := ctrl.scheduleStopTx.Load("CHG-A:1"); ok {
		t.Error("refused stop should not be recorded in scheduleStopTx")
	}

	cmd.RemoteStopErr = nil
	ctrl.tick(context.Background())
	if len(cmd.RemoteStopCalls) != 2 {
		t.Errorf("RemoteStopCalls = %d, want 2 after cooldown refusal retried", len(cmd.RemoteStopCalls))
	}
	if _, ok := ctrl.scheduleStopped.Load("CHG-A"); !ok {
		t.Error("CHG-A should be marked stopped after the retried stop was accepted")
	}
}

func TestController_ScheduleWindowResumesStoppedCharge(t *testing.T) {
	cmd, cr, sr, _, _, ctrl := newScheduleCharger(t)
	ctrl.SetSchedule(mustControllerSchedule(t, "offpeak", "22:00", "06:00", nil, "UTC"), 24)
	current := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	ctrl.now = func() time.Time { return current }

	ctrl.tick(context.Background())
	if len(cmd.RemoteStopCalls) != 1 {
		t.Fatalf("RemoteStopCalls = %d, want 1", len(cmd.RemoteStopCalls))
	}
	endGateSession(cr, sr)

	current = time.Date(2024, 1, 1, 23, 0, 0, 0, time.UTC)
	ctrl.tick(context.Background())

	if len(cmd.RemoteStartCalls) != 1 {
		t.Fatalf("RemoteStartCalls = %d, want 1 resumed inside window", len(cmd.RemoteStartCalls))
	}
	if cmd.RemoteStartCalls[0].ChargerID != "CHG-A" || cmd.RemoteStartCalls[0].ConnectorID != 1 {
		t.Errorf("RemoteStart = %+v, want CHG-A connector 1", cmd.RemoteStartCalls[0])
	}
	if _, ok := ctrl.scheduleStopped.Load("CHG-A"); ok {
		t.Error("CHG-A scheduleStopped marker should be cleared after resume")
	}
	if _, ok := ctrl.scheduleStopTx.Load("CHG-A:1"); ok {
		t.Error("CHG-A:1 scheduleStopTx entry should be cleared after resume")
	}
}

func TestController_ScheduleWindowRetriesResumeRefusedByCooldown(t *testing.T) {
	cmd, cr, sr, _, _, ctrl := newScheduleCharger(t)
	ctrl.SetSchedule(mustControllerSchedule(t, "offpeak", "22:00", "06:00", nil, "UTC"), 24)
	current := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	ctrl.now = func() time.Time { return current }

	ctrl.tick(context.Background())
	if len(cmd.RemoteStopCalls) != 1 {
		t.Fatalf("RemoteStopCalls = %d, want 1", len(cmd.RemoteStopCalls))
	}
	endGateSession(cr, sr)

	current = time.Date(2024, 1, 1, 23, 0, 0, 0, time.UTC)
	cmd.RemoteStartErr = cooldownRefusal
	ctrl.tick(context.Background())
	if len(cmd.RemoteStartCalls) != 1 {
		t.Fatalf("RemoteStartCalls = %d, want 1 refused attempt", len(cmd.RemoteStartCalls))
	}
	if _, ok := ctrl.scheduleStopped.Load("CHG-A"); !ok {
		t.Error("CHG-A should keep its scheduleStopped marker while start is refused by cooldown")
	}

	cmd.RemoteStartErr = nil
	ctrl.tick(context.Background())
	if len(cmd.RemoteStartCalls) != 2 {
		t.Errorf("RemoteStartCalls = %d, want 2 after cooldown refusal retried", len(cmd.RemoteStartCalls))
	}
	if _, ok := ctrl.scheduleStopped.Load("CHG-A"); ok {
		t.Error("CHG-A scheduleStopped marker should clear after the retried resume succeeds")
	}
}

func TestController_ScheduleSolarOffpeakResumesLowSurplusStoppedInsideWindow(t *testing.T) {
	cmd, cr, sr, grid, _, ctrl := newScheduleCharger(t)
	ctrl.SetSchedule(mustControllerSchedule(t, "solar_offpeak", "22:00", "06:00", nil, "UTC"), 20)
	ctrl.SetStopOnLowSurplus(true)
	outside := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	ctrl.now = func() time.Time { return outside }
	grid.SolarPowerW = 800
	grid.ConsumptionPowerW = 500

	for i := 0; i < 3; i++ {
		ctrl.tick(context.Background())
	}
	if len(cmd.RemoteStopCalls) != 1 {
		t.Fatalf("RemoteStopCalls after 3 ticks = %d, want 1 (low surplus stop outside window)", len(cmd.RemoteStopCalls))
	}
	endGateSession(cr, sr)

	inside := time.Date(2024, 1, 1, 23, 0, 0, 0, time.UTC)
	ctrl.now = func() time.Time { return inside }
	ctrl.tick(context.Background())
	if len(cmd.RemoteStartCalls) != 1 {
		t.Fatalf("RemoteStartCalls = %d, want 1 (resume low-surplus stop inside window)", len(cmd.RemoteStartCalls))
	}
	if hasMapPrefix(&ctrl.lowSurplusPaused, "CHG-A") {
		t.Error("CHG-A low-surplus pause marker should be cleared after resume inside window")
	}
}

func TestController_ScheduleSolarOffpeakInsideWindowForcesAmps(t *testing.T) {
	cmd, _, _, grid, pub, ctrl := newScheduleCharger(t)
	grid.GridPowerW = -4000
	grid.SolarPowerW = 500
	grid.ConsumptionPowerW = 500
	ctrl.SetSolarThreshold(1000)
	ctrl.SetSchedule(mustControllerSchedule(t, "solar_offpeak", "22:00", "06:00", nil, "UTC"), 20)
	inside := time.Date(2024, 1, 1, 23, 0, 0, 0, time.UTC)
	ctrl.now = func() time.Time { return inside }

	ctrl.tick(context.Background())

	if len(cmd.SetChargingProfileCalls) != 1 {
		t.Fatalf("SetChargingProfileCalls = %d, want 1", len(cmd.SetChargingProfileCalls))
	}
	if cmd.SetChargingProfileCalls[0].LimitAmps != 20 {
		t.Errorf("LimitAmps = %d, want 20 (window amps override solar gate)", cmd.SetChargingProfileCalls[0].LimitAmps)
	}
	if len(cmd.RemoteStopCalls) != 0 {
		t.Errorf("RemoteStopCalls = %d, want 0 inside solar_offpeak window", len(cmd.RemoteStopCalls))
	}
	if len(pub.CurrentPublished) != 1 || pub.CurrentPublished[0].Amps != 20 {
		t.Errorf("CurrentPublished = %+v, want one publish at 20A", pub.CurrentPublished)
	}
}

func TestController_ScheduleSolarOffpeakOutsideFollowsSolarSurplus(t *testing.T) {
	cmd, _, _, grid, _, ctrl := newScheduleCharger(t)
	ctrl.SetSchedule(mustControllerSchedule(t, "solar_offpeak", "22:00", "06:00", nil, "UTC"), 20)
	outside := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	ctrl.now = func() time.Time { return outside }

	grid.SolarPowerW = 6000
	grid.ConsumptionPowerW = 1500
	grid.GridPowerW = 0
	ctrl.tick(context.Background())

	if len(cmd.RemoteStopCalls) != 0 {
		t.Errorf("RemoteStopCalls = %d, want 0 outside solar_offpeak window", len(cmd.RemoteStopCalls))
	}
	if len(cmd.SetChargingProfileCalls) != 1 {
		t.Fatalf("SetChargingProfileCalls = %d, want 1 from solar surplus", len(cmd.SetChargingProfileCalls))
	}
	if cmd.SetChargingProfileCalls[0].LimitAmps != 19 {
		t.Errorf("LimitAmps = %d, want 19 from 4500W surplus", cmd.SetChargingProfileCalls[0].LimitAmps)
	}

	cmd.Reset()
	grid.SolarPowerW = 800
	grid.ConsumptionPowerW = 500
	for i := 0; i < 4; i++ {
		ctrl.tick(context.Background())
	}
	if len(cmd.RemoteStopCalls) != 0 {
		t.Errorf("RemoteStopCalls = %d, want 0 (solar_offpeak outside window must not schedule-stop; low surplus clamps)", len(cmd.RemoteStopCalls))
	}
	if len(cmd.SetChargingProfileCalls) == 0 {
		t.Fatal("SetChargingProfileCalls = 0, want low surplus clamp")
	}
	last := cmd.SetChargingProfileCalls[len(cmd.SetChargingProfileCalls)-1]
	if last.LimitAmps != 6 {
		t.Errorf("final LimitAmps = %d, want 6 low surplus clamp", last.LimitAmps)
	}
}

func TestController_ScheduleStaleDataRevertsToSafeFirst(t *testing.T) {
	cmd, _, _, grid, pub, ctrl := newScheduleCharger(t)
	ctrl.SetSchedule(mustControllerSchedule(t, "offpeak", "22:00", "06:00", nil, "UTC"), 24)
	inside := time.Date(2024, 1, 1, 23, 0, 0, 0, time.UTC)
	ctrl.now = func() time.Time { return inside }
	grid.Stale = true

	ctrl.tick(context.Background())

	if len(cmd.SetChargingProfileCalls) != 1 {
		t.Fatalf("SetChargingProfileCalls = %d, want 1 safe revert", len(cmd.SetChargingProfileCalls))
	}
	if cmd.SetChargingProfileCalls[0].LimitAmps != 6 {
		t.Errorf("LimitAmps = %d, want 6 safe revert (stale data beats window amps)", cmd.SetChargingProfileCalls[0].LimitAmps)
	}
	if len(cmd.RemoteStopCalls) != 0 {
		t.Errorf("RemoteStopCalls = %d, want 0 on stale revert", len(cmd.RemoteStopCalls))
	}
	if len(cmd.RemoteStartCalls) != 0 {
		t.Errorf("RemoteStartCalls = %d, want 0 on stale revert", len(cmd.RemoteStartCalls))
	}
	if len(pub.CurrentPublished) != 1 || pub.CurrentPublished[0].Amps != 6 {
		t.Errorf("CurrentPublished = %+v, want one publish at 6A", pub.CurrentPublished)
	}
}

func TestController_ScheduleSkipsManualOverride(t *testing.T) {
	t.Run("inside window", func(t *testing.T) {
		cmd, _, _, _, _, ctrl := newScheduleCharger(t)
		ctrl.SetSchedule(mustControllerSchedule(t, "offpeak", "22:00", "06:00", nil, "UTC"), 24)
		inside := time.Date(2024, 1, 1, 23, 0, 0, 0, time.UTC)
		ctrl.now = func() time.Time { return inside }
		ctrl.SetManualOverride("CHG-A")

		ctrl.tick(context.Background())
		if len(cmd.SetChargingProfileCalls) != 0 {
			t.Errorf("SetChargingProfileCalls = %d, want 0 (manual override skipped)", len(cmd.SetChargingProfileCalls))
		}
		if len(cmd.RemoteStopCalls) != 0 || len(cmd.RemoteStartCalls) != 0 {
			t.Errorf("start/stop calls = %d/%d, want 0 (manual override skipped)", len(cmd.RemoteStartCalls), len(cmd.RemoteStopCalls))
		}
	})

	t.Run("outside offpeak window", func(t *testing.T) {
		cmd, _, _, _, _, ctrl := newScheduleCharger(t)
		ctrl.SetSchedule(mustControllerSchedule(t, "offpeak", "22:00", "06:00", nil, "UTC"), 24)
		outside := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
		ctrl.now = func() time.Time { return outside }
		ctrl.SetManualOverride("CHG-A")

		ctrl.tick(context.Background())
		if len(cmd.RemoteStopCalls) != 0 {
			t.Errorf("RemoteStopCalls = %d, want 0 (manual override skipped)", len(cmd.RemoteStopCalls))
		}
		if _, ok := ctrl.scheduleStopped.Load("CHG-A"); ok {
			t.Error("CHG-A should not be marked stopped when manual override skipped it")
		}
	})
}

func TestController_ScheduleOvernightBoundaries(t *testing.T) {
	cmd, _, _, _, _, ctrl := newScheduleCharger(t)
	ctrl.SetSchedule(mustControllerSchedule(t, "offpeak", "22:00", "06:00", nil, "UTC"), 24)
	current := time.Date(2024, 1, 1, 21, 59, 0, 0, time.UTC)
	ctrl.now = func() time.Time { return current }

	ctrl.tick(context.Background())
	if len(cmd.RemoteStopCalls) != 1 {
		t.Fatalf("21:59 RemoteStopCalls = %d, want 1 (before window)", len(cmd.RemoteStopCalls))
	}
	if len(cmd.SetChargingProfileCalls) != 0 {
		t.Errorf("21:59 SetChargingProfileCalls = %d, want 0", len(cmd.SetChargingProfileCalls))
	}
	if _, ok := ctrl.scheduleStopped.Load("CHG-A"); !ok {
		t.Error("CHG-A should be marked stopped at 21:59 (outside window)")
	}

	current = time.Date(2024, 1, 1, 22, 0, 0, 0, time.UTC)
	ctrl.tick(context.Background())
	if len(cmd.SetChargingProfileCalls) != 1 {
		t.Fatalf("22:00 SetChargingProfileCalls = %d, want 1 (start boundary inclusive)", len(cmd.SetChargingProfileCalls))
	}
	if cmd.SetChargingProfileCalls[0].LimitAmps != 24 {
		t.Errorf("22:00 LimitAmps = %d, want 24", cmd.SetChargingProfileCalls[0].LimitAmps)
	}
	if len(cmd.RemoteStopCalls) != 1 {
		t.Errorf("22:00 RemoteStopCalls = %d, want 1 (no stop inside window)", len(cmd.RemoteStopCalls))
	}
	if _, ok := ctrl.scheduleStopped.Load("CHG-A"); ok {
		t.Error("CHG-A scheduleStopped marker should be cleared inside window")
	}

	current = time.Date(2024, 1, 2, 5, 59, 0, 0, time.UTC)
	ctrl.tick(context.Background())
	if len(cmd.SetChargingProfileCalls) != 1 {
		t.Errorf("05:59 SetChargingProfileCalls = %d, want 1 (deduped profile)", len(cmd.SetChargingProfileCalls))
	}

	current = time.Date(2024, 1, 2, 6, 0, 0, 0, time.UTC)
	ctrl.tick(context.Background())
	if len(cmd.SetChargingProfileCalls) != 1 {
		t.Errorf("06:00 SetChargingProfileCalls = %d, want 1 (end boundary exclusive, closed path ran)", len(cmd.SetChargingProfileCalls))
	}
	if len(cmd.RemoteStopCalls) != 1 {
		t.Errorf("06:00 RemoteStopCalls = %d, want 1 (deduped already-stopped tx)", len(cmd.RemoteStopCalls))
	}
	if _, ok := ctrl.scheduleStopped.Load("CHG-A"); !ok {
		t.Error("CHG-A should be marked stopped after end boundary excluded it from the window")
	}
}
