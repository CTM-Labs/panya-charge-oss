package ocpp

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math"
	"testing"

	"github.com/xBlaz3kx/ocpp-go/ocpp1.6/core"
	"github.com/xBlaz3kx/ocpp-go/ocpp1.6/types"

	"github.com/CTM-Labs/panya-charge-oss/internal/domain/charger"
	"github.com/CTM-Labs/panya-charge-oss/internal/domain/proxy"
	"github.com/CTM-Labs/panya-charge-oss/internal/domain/session"
	"github.com/CTM-Labs/panya-charge-oss/internal/testutil/mocks"
)

func discardedLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newTestHandler(t *testing.T, cr *mocks.MockChargerRepository, sr *mocks.MockSessionRepository, mr *mocks.MockMeterRepository, pub *mocks.MockEventPublisher) *Handler {
	t.Helper()
	relay := mockProxyRelay{}
	router := NewRouter(proxy.DefaultPolicy(), &relay, discardedLogger())
	return NewHandler(
		router, cr, sr, mr, pub, nil, 6, 32, discardedLogger(), nil,
	)
}

type mockProxyRelay struct{}

func (m *mockProxyRelay) Forward(_ context.Context, _, _ string, _ any) error { return nil }
func (m *mockProxyRelay) IsConnected(_ string) bool                           { return false }

func newMeterValuesReq(connectorID int, txID *int, energyWh float64) *core.MeterValuesRequest {
	return &core.MeterValuesRequest{
		ConnectorId:   connectorID,
		TransactionId: txID,
		MeterValue: []types.MeterValue{
			{
				SampledValue: []types.SampledValue{
					{Value: "10000", Measurand: types.MeasurandPowerActiveImport, Unit: "W"},
					{Value: fmt.Sprintf("%.0f", energyWh), Measurand: types.MeasurandEnergyActiveImportRegister, Unit: "Wh"},
				},
			},
		},
	}
}

func txIntPtr(v int) *int { return &v }

func TestOnMeterValues_RecoverSession_NoPriorSession(t *testing.T) {
	cr := mocks.NewMockChargerRepository()
	sr := mocks.NewMockSessionRepository()
	mr := mocks.NewMockMeterRepository()
	pub := mocks.NewMockEventPublisher()
	h := newTestHandler(t, cr, sr, mr, pub)

	txID := 42
	req := newMeterValuesReq(1, txIntPtr(txID), 5000)

	_, err := h.OnMeterValues("CHG-001", req)
	if err != nil {
		t.Fatalf("OnMeterValues error: %v", err)
	}

	sessions, _ := sr.ListSessions(context.Background(), 0, 0)
	if len(sessions) != 1 {
		t.Fatalf("sessions created = %d, want 1", len(sessions))
	}
	if sessions[0].TransactionID != txID {
		t.Errorf("session TransactionID = %d, want %d", sessions[0].TransactionID, txID)
	}
	if sessions[0].ChargerID != "CHG-001" {
		t.Errorf("session ChargerID = %s, want CHG-001", sessions[0].ChargerID)
	}
	if sessions[0].IDTag != "recovered" {
		t.Errorf("session IDTag = %s, want recovered", sessions[0].IDTag)
	}

	conns, _ := cr.ListConnectors(context.Background(), "CHG-001")
	if len(conns) != 1 || conns[0].Status != charger.StatusCharging {
		t.Errorf("connector status = %v, want Charging", conns)
	}

	if len(pub.ChargingPublished) != 1 || !pub.ChargingPublished[0].Charging {
		t.Errorf("ChargingPublished = %v, want [%+v]", pub.ChargingPublished, mocks.ChargingPublish{ChargerID: "CHG-001", Charging: true})
	}
}

func TestOnMeterValues_RecoverSession_Idempotent(t *testing.T) {
	cr := mocks.NewMockChargerRepository()
	sr := mocks.NewMockSessionRepository()
	mr := mocks.NewMockMeterRepository()
	pub := mocks.NewMockEventPublisher()
	h := newTestHandler(t, cr, sr, mr, pub)

	txID := 42
	req := newMeterValuesReq(1, txIntPtr(txID), 5000)

	_, _ = h.OnMeterValues("CHG-001", req)
	countBefore := sr.Count()

	_, _ = h.OnMeterValues("CHG-001", req)
	countAfter := sr.Count()

	if countAfter > countBefore {
		t.Errorf("session count after 2nd pulse = %d, want %d (idempotent)", countAfter, countBefore)
	}
}

func TestOnMeterValues_SessionExists_NoRecovery(t *testing.T) {
	cr := mocks.NewMockChargerRepository()
	sr := mocks.NewMockSessionRepository()
	mr := mocks.NewMockMeterRepository()
	pub := mocks.NewMockEventPublisher()
	h := newTestHandler(t, cr, sr, mr, pub)

	txID := 42
	if err := sr.CreateSession(context.Background(), session.Session{
		ID: "existing-sess", TransactionID: txID, ChargerID: "CHG-001", ConnectorID: 1,
	}); err != nil {
		t.Fatalf("pre-create session: %v", err)
	}

	req := newMeterValuesReq(1, txIntPtr(txID), 5000)
	_, _ = h.OnMeterValues("CHG-001", req)

	sessions, _ := sr.ListSessions(context.Background(), 0, 0)
	if len(sessions) != 1 {
		t.Fatalf("sessions = %d, want 1", len(sessions))
	}
	if sessions[0].ID != "existing-sess" {
		t.Errorf("session ID = %s, want existing-sess", sessions[0].ID)
	}
}

func TestOnMeterValues_NoTransactionId_NoRecovery(t *testing.T) {
	cr := mocks.NewMockChargerRepository()
	sr := mocks.NewMockSessionRepository()
	mr := mocks.NewMockMeterRepository()
	pub := mocks.NewMockEventPublisher()
	h := newTestHandler(t, cr, sr, mr, pub)

	req := newMeterValuesReq(1, nil, 5000)
	_, _ = h.OnMeterValues("CHG-001", req)

	sessions, _ := sr.ListSessions(context.Background(), 0, 0)
	if len(sessions) != 0 {
		t.Errorf("sessions = %d, want 0 (no txID = no recovery)", len(sessions))
	}
}

// TestOnMeterValues_RecoverSession_SeedsMeterStart reproduces issue #25 bug 4:
// a session recovered mid-transaction must seed MeterStartWh from the first
// post-recovery meter reading, so PublishChargingEnergy reports only energy
// delivered after recovery instead of the whole register value.
func TestOnMeterValues_RecoverSession_SeedsMeterStart(t *testing.T) {
	cr := mocks.NewMockChargerRepository()
	sr := mocks.NewMockSessionRepository()
	mr := mocks.NewMockMeterRepository()
	pub := mocks.NewMockEventPublisher()
	h := newTestHandler(t, cr, sr, mr, pub)

	txID := 42
	// First pulse after CSMS restart: register already at 5000 Wh.
	_, _ = h.OnMeterValues("CHG-001", newMeterValuesReq(1, txIntPtr(txID), 5000))

	sessions, _ := sr.ListSessions(context.Background(), 0, 0)
	if len(sessions) != 1 {
		t.Fatalf("recovery failed: sessions = %d", len(sessions))
	}
	if sessions[0].MeterStartWh != 5000 {
		t.Errorf("recovered session MeterStartWh = %.0f, want 5000 (seeded from first reading)", sessions[0].MeterStartWh)
	}

	// Second pulse: register at 6000 Wh → session energy 1.0 kWh.
	_, _ = h.OnMeterValues("CHG-001", newMeterValuesReq(1, txIntPtr(txID), 6000))

	last := pub.EnergyPublished[len(pub.EnergyPublished)-1]
	if last.EnergyKWh != 1.0 {
		t.Errorf("last published energy = %.1f kWh, want 1.0 (6000-5000 Wh, not the raw register)", last.EnergyKWh)
	}
}

func TestOnStopTransaction_FinalizesRecoveredSession(t *testing.T) {
	cr := mocks.NewMockChargerRepository()
	sr := mocks.NewMockSessionRepository()
	mr := mocks.NewMockMeterRepository()
	pub := mocks.NewMockEventPublisher()
	h := newTestHandler(t, cr, sr, mr, pub)

	txID := 42
	_, _ = h.OnMeterValues("CHG-001", newMeterValuesReq(1, txIntPtr(txID), 5000))

	sessions, _ := sr.ListSessions(context.Background(), 0, 0)
	if len(sessions) != 1 {
		t.Fatalf("recovery failed: sessions = %d", len(sessions))
	}
	recoveredID := sessions[0].ID

	stopReq := &core.StopTransactionRequest{
		TransactionId: txID,
		MeterStop:     15000,
		Reason:        core.ReasonLocal,
	}
	_, err := h.OnStopTransaction("CHG-001", stopReq)
	if err != nil {
		t.Fatalf("OnStopTransaction error: %v", err)
	}

	s, err := sr.GetSession(context.Background(), recoveredID)
	if err != nil {
		t.Fatalf("GetSession(%s): %v", recoveredID, err)
	}
	if s.StoppedAt == nil {
		t.Error("StoppedAt is nil, want non-nil")
	}
	if s.MeterStopWh == nil || *s.MeterStopWh != 15000 {
		t.Errorf("MeterStopWh = %v, want 15000", s.MeterStopWh)
	}
}

// A MeterValues reading can carry a power total or one value per phase.
// Either way the charger's power is the whole reading, never one phase of it.
func TestOnMeterValues_ChargingPower(t *testing.T) {
	power := func(watts float64, phase types.Phase) types.SampledValue {
		return types.SampledValue{
			Value:     fmt.Sprintf("%.0f", watts),
			Measurand: types.MeasurandPowerActiveImport,
			Unit:      "W",
			Phase:     phase,
		}
	}
	tests := []struct {
		name        string
		readings    [][]types.SampledValue
		wantPowerKW float64
	}{
		{
			name:        "per-phase only is summed",
			readings:    [][]types.SampledValue{{power(3680, "L1"), power(3680, "L2"), power(3680, "L3")}},
			wantPowerKW: 11.04,
		},
		{
			name:        "a total is not added to its phases",
			readings:    [][]types.SampledValue{{power(10000, ""), power(3000, "L1"), power(3000, "L2"), power(3000, "L3")}},
			wantPowerKW: 10,
		},
		{
			name:        "the latest reading wins",
			readings:    [][]types.SampledValue{{power(10000, "")}, {power(7000, "")}},
			wantPowerKW: 7,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pub := mocks.NewMockEventPublisher()
			h := newTestHandler(t, mocks.NewMockChargerRepository(), mocks.NewMockSessionRepository(), mocks.NewMockMeterRepository(), pub)

			var readings []types.MeterValue
			for _, sv := range tt.readings {
				readings = append(readings, types.MeterValue{SampledValue: sv})
			}
			if _, err := h.OnMeterValues("CHG-001", &core.MeterValuesRequest{ConnectorId: 1, MeterValue: readings}); err != nil {
				t.Fatalf("OnMeterValues error: %v", err)
			}

			got, ok := pub.LastPower("CHG-001")
			if !ok || math.Abs(got-tt.wantPowerKW) > 1e-9 {
				t.Errorf("published power = %v kW (published: %v), want %v kW", got, ok, tt.wantPowerKW)
			}
		})
	}
}
