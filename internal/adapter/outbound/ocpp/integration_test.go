//go:build integration

package ocpp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/xBlaz3kx/ocpp-go/ocpp1.6"
	"github.com/xBlaz3kx/ocpp-go/ocpp1.6/core"
	"github.com/xBlaz3kx/ocpp-go/ocpp1.6/smartcharging"
	"github.com/xBlaz3kx/ocpp-go/ocpp1.6/types"

	"github.com/CTM-Labs/panya-charge-oss/internal/domain/ports"
	"github.com/CTM-Labs/panya-charge-oss/internal/domain/proxy"
	domaincharging "github.com/CTM-Labs/panya-charge-oss/internal/domain/smartcharging"
	"github.com/CTM-Labs/panya-charge-oss/internal/testutil/mocks"
)

// These tests run a simulated OCPP 1.6 charge point against the real
// WebSocket server, handler, commander and controller. Only the energy
// sensors are a double.
//
//	go test -race -tags=integration ./internal/adapter/outbound/ocpp/

const (
	wireChargerID = "ABB-WIRE"
	wireDeadline  = 10 * time.Second
	wireTick      = 50 * time.Millisecond
	wireCooldown  = time.Second
	wireHouseLoad = 500.0
	wireQuiet     = 150 * time.Millisecond
)

func TestWire_SolarGateStopsAndRestarts(t *testing.T) {
	energy := newWireEnergy(3000)
	csms := startWireCSMS(t, energy)
	csms.controller.SetSolarThreshold(1000)
	evse := connectWireCharger(t, csms.port)

	tx := evse.plugIn(t, "rfid")

	energy.setSolar(500)
	if got := recv(t, evse.stops); got != tx {
		t.Fatalf("RemoteStop named transaction %d, want %d", got, tx)
	}

	select {
	case tag := <-evse.starts:
		t.Fatalf("RemoteStart (%s) arrived while solar stayed below the threshold", tag)
	case <-time.After(600 * time.Millisecond):
	}

	energy.setSolar(3000)
	tag := recv(t, evse.starts)
	if tag != "solar" {
		t.Errorf("RemoteStart idTag = %q, want \"solar\"", tag)
	}
	if err := recv(t, evse.started); err != nil {
		t.Errorf("simulated charger failed to start the restarted transaction: %v", err)
	}
}

func TestWire_LowSurplusDefaultClampsToMinimum(t *testing.T) {
	energy := newWireEnergy(3000)
	csms := startWireCSMS(t, energy)
	evse := connectWireCharger(t, csms.port)

	evse.plugIn(t, "rfid")
	expectLimits(t, recvAll(t, evse.limits), 10, 10)

	// 300 W of surplus cannot carry 6 A.
	energy.setSolar(800)
	expectLimits(t, recvAll(t, evse.limits), 6, 6)

	select {
	case tx := <-evse.stops:
		t.Fatalf("RemoteStop for transaction %d arrived in the default mode", tx)
	case <-time.After(600 * time.Millisecond):
	}
}

func TestWire_LowSurplusStopRestartsWhenSurplusReturns(t *testing.T) {
	energy := newWireEnergy(3000)
	csms := startWireCSMS(t, energy)
	csms.controller.SetStopOnLowSurplus(true)
	evse := connectWireCharger(t, csms.port)

	tx := evse.plugIn(t, "rfid")
	expectLimits(t, recvAll(t, evse.limits), 10, 10)

	energy.setSolar(800)
	if got := recv(t, evse.stops); got != tx {
		t.Fatalf("RemoteStop named transaction %d, want %d", got, tx)
	}
	// The clamp to the minimum reaches the charger before the stop does.
	expectLimits(t, recvAll(t, evse.limits), 6, 6)

	select {
	case tag := <-evse.starts:
		t.Fatalf("RemoteStart (%s) arrived while the surplus stayed below 6 A", tag)
	case <-time.After(600 * time.Millisecond):
	}

	energy.setSolar(3000)
	tag := recv(t, evse.starts)
	if tag != "solar" {
		t.Errorf("RemoteStart idTag = %q, want \"solar\"", tag)
	}
	expectLimits(t, recvAll(t, evse.limits), 10, 10)
	if err := recv(t, evse.started); err != nil {
		t.Errorf("simulated charger failed to start the restarted transaction: %v", err)
	}
}

// recvAll reads the messages of one burst. It waits for the first message
// and returns once the channel stayed silent for wireQuiet.
func recvAll[T any](t *testing.T, ch <-chan T) []T {
	t.Helper()
	out := []T{recv(t, ch)}
	for {
		select {
		case v := <-ch:
			out = append(out, v)
		case <-time.After(wireQuiet):
			return out
		}
	}
}

func expectLimits(t *testing.T, got []float64, want ...float64) {
	t.Helper()
	if slices.Compare(got, want) != 0 {
		t.Errorf("charging profile limits on the wire = %v, want %v", got, want)
	}
}

// recv reads one message or fails the test after wireDeadline.
func recv[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(wireDeadline):
		var zero T
		t.Fatalf("no message arrived within %s", wireDeadline)
		return zero
	}
}

// wireEnergy is an EnergySource whose solar reading the test moves. The house
// load is constant and the charger's own load is not metered.
type wireEnergy struct {
	mu     sync.Mutex
	solarW float64
}

func newWireEnergy(solarW float64) *wireEnergy {
	return &wireEnergy{solarW: solarW}
}

func (e *wireEnergy) setSolar(w float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.solarW = w
}

func (e *wireEnergy) Start(context.Context)                     {}
func (e *wireEnergy) Stop()                                     {}
func (e *wireEnergy) IsStale(time.Duration) bool                { return false }
func (e *wireEnergy) IsGridStale(time.Duration) bool            { return false }
func (e *wireEnergy) IsSolarAvailable(time.Duration) bool       { return true }
func (e *wireEnergy) IsConsumptionAvailable(time.Duration) bool { return true }
func (e *wireEnergy) IsForecastAvailable(time.Duration) bool    { return false }
func (e *wireEnergy) GetConsumptionPowerW() float64             { return wireHouseLoad }
func (e *wireEnergy) GetForecastPowerW() float64                { return 0 }

func (e *wireEnergy) GetSolarPowerW() float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.solarW
}

func (e *wireEnergy) GetGridPowerW() float64 {
	return wireHouseLoad - e.GetSolarPowerW()
}

type wireCSMS struct {
	controller  *Controller
	chargerRepo *ports.InMemoryChargerRepository
	port        int
}

// startWireCSMS runs the server, the commander and the controller the way
// csms.New wires them, with a short tick and cooldown so a test finishes fast.
func startWireCSMS(t *testing.T, energy ports.EnergySource) *wireCSMS {
	t.Helper()

	port := reservePort(t)
	logs := &syncBuffer{}
	logger := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))

	chargerRepo := ports.NewInMemoryChargerRepository()
	sessionRepo := ports.NewInMemorySessionRepository()
	router := NewRouter(proxy.DefaultPolicy(), NewNoopRelay(logger), logger)
	handler := NewHandler(router, chargerRepo, sessionRepo, ports.NewInMemoryMeterRepository(), mocks.NewMockEventPublisher(), nil, 6, 32, logger, nil)

	server, err := NewServer(port, "/{ws}", handler, logger)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	server.Start()

	commander := NewCommander(server.CentralSystem(), sessionRepo, logger)
	commander.SetCooldown(wireCooldown)

	controller := NewController(commander, chargerRepo, sessionRepo, energy, nil,
		domaincharging.NewCalculator(6, 32, 230), 6, wireTick, time.Minute, logger)
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		controller.Run(ctx)
	}()
	// The charge point stops first. Once the CSMS has seen the disconnect it
	// is safe to stop the server.
	t.Cleanup(func() {
		if ch, err := chargerRepo.GetCharger(context.Background(), wireChargerID); err == nil && ch != nil && ch.Online {
			deadline := time.Now().Add(wireDeadline)
			for ch.Online && time.Now().Before(deadline) {
				time.Sleep(10 * time.Millisecond)
				if ch, err = chargerRepo.GetCharger(context.Background(), wireChargerID); err != nil || ch == nil {
					break
				}
			}
		}
		cancel()
		<-stopped
		server.Stop()
		if t.Failed() {
			t.Logf("csms log:\n%s", logs.String())
		}
	})

	return &wireCSMS{controller: controller, chargerRepo: chargerRepo, port: port}
}

// syncBuffer is a bytes.Buffer that goroutines may log to while a test runs.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func reservePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve a port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

// wireCharger is a one-connector charge point. It plays the OCPP 1.6
// messages a charger sends around the commands the CSMS gives it, and it
// records what arrived on the wire.
type wireCharger struct {
	t      *testing.T
	cp     ocpp16.ChargePoint
	mu     sync.Mutex
	tx     int
	stops  chan int     // transactions the CSMS asked to stop
	starts chan string  // idTags of the RemoteStart commands the CSMS sent
	limits chan float64 // limits of the charging profiles the CSMS set
	// started carries the result of each RemoteStart the harness acted on, so a
	// test can wait for the simulated transaction before it returns. Without
	// this, cleanup can stop the charge point mid-transaction.
	started chan error
}

func connectWireCharger(t *testing.T, port int) *wireCharger {
	t.Helper()
	cp, err := ocpp16.NewChargePoint(wireChargerID, nil, nil, nil)
	if err != nil {
		t.Fatalf("NewChargePoint: %v", err)
	}
	evse := &wireCharger{
		t:       t,
		cp:      cp,
		stops:   make(chan int, 16),
		starts:  make(chan string, 16),
		limits:  make(chan float64, 16),
		started: make(chan error, 16),
	}
	cp.SetCoreHandler(evse)
	cp.SetSmartChargingHandler(evse)
	t.Cleanup(evse.stop)

	deadline := time.Now().Add(wireDeadline)
	for {
		err = cp.Start(fmt.Sprintf("ws://127.0.0.1:%d", port))
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("charge point could not connect: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}

	if _, err := cp.BootNotification("Terra AC W22-G5-R-0", "ABB", func(req *core.BootNotificationRequest) {
		req.FirmwareVersion = "1.8.32"
	}); err != nil {
		t.Fatalf("BootNotification: %v", err)
	}
	evse.status(core.ChargePointStatusAvailable)
	return evse
}

func (w *wireCharger) stop() {
	w.cp.Stop()
}

func (w *wireCharger) status(status core.ChargePointStatus) {
	w.t.Helper()
	if _, err := w.cp.StatusNotification(1, core.NoError, status); err != nil {
		w.t.Fatalf("StatusNotification(%s): %v", status, err)
	}
}

// plugIn starts a transaction the way a car does when the driver plugs in.
func (w *wireCharger) plugIn(t *testing.T, idTag string) int {
	t.Helper()
	conf, err := w.cp.StartTransaction(1, idTag, 0, types.NewDateTime(time.Now()))
	if err != nil {
		t.Fatalf("StartTransaction: %v", err)
	}
	w.mu.Lock()
	w.tx = conf.TransactionId
	w.mu.Unlock()
	w.status(core.ChargePointStatusCharging)
	return conf.TransactionId
}

func (w *wireCharger) OnRemoteStopTransaction(req *core.RemoteStopTransactionRequest) (*core.RemoteStopTransactionConfirmation, error) {
	w.mu.Lock()
	tx := w.tx
	w.mu.Unlock()
	if req.TransactionId != tx {
		return core.NewRemoteStopTransactionConfirmation(types.RemoteStartStopStatusRejected), nil
	}
	w.stops <- tx
	go w.endTransaction(tx)
	return core.NewRemoteStopTransactionConfirmation(types.RemoteStartStopStatusAccepted), nil
}

// endTransaction reports the sequence a charger sends after it accepts a stop.
func (w *wireCharger) endTransaction(tx int) {
	_, _ = w.cp.StatusNotification(1, core.NoError, core.ChargePointStatusFinishing)
	_, _ = w.cp.StopTransaction(100, types.NewDateTime(time.Now()), tx)
	w.mu.Lock()
	w.tx = 0
	w.mu.Unlock()
	_, _ = w.cp.StatusNotification(1, core.NoError, core.ChargePointStatusAvailable)
}

func (w *wireCharger) OnRemoteStartTransaction(req *core.RemoteStartTransactionRequest) (*core.RemoteStartTransactionConfirmation, error) {
	w.starts <- req.IdTag
	go func() {
		conf, err := w.cp.StartTransaction(1, req.IdTag, 0, types.NewDateTime(time.Now()))
		if err != nil {
			w.started <- err
			return
		}
		w.mu.Lock()
		w.tx = conf.TransactionId
		w.mu.Unlock()
		_, _ = w.cp.StatusNotification(1, core.NoError, core.ChargePointStatusCharging)
		w.started <- nil
	}()
	return core.NewRemoteStartTransactionConfirmation(types.RemoteStartStopStatusAccepted), nil
}

func (w *wireCharger) OnSetChargingProfile(req *smartcharging.SetChargingProfileRequest) (*smartcharging.SetChargingProfileConfirmation, error) {
	for _, period := range req.ChargingProfile.ChargingSchedule.ChargingSchedulePeriod {
		w.limits <- period.Limit
	}
	return smartcharging.NewSetChargingProfileConfirmation(smartcharging.ChargingProfileStatusAccepted), nil
}

func (w *wireCharger) OnClearChargingProfile(*smartcharging.ClearChargingProfileRequest) (*smartcharging.ClearChargingProfileConfirmation, error) {
	return smartcharging.NewClearChargingProfileConfirmation(smartcharging.ClearChargingProfileStatusAccepted), nil
}

func (w *wireCharger) OnGetCompositeSchedule(*smartcharging.GetCompositeScheduleRequest) (*smartcharging.GetCompositeScheduleConfirmation, error) {
	return nil, errors.New("GetCompositeSchedule is not supported")
}

func (w *wireCharger) OnChangeAvailability(*core.ChangeAvailabilityRequest) (*core.ChangeAvailabilityConfirmation, error) {
	return core.NewChangeAvailabilityConfirmation(core.AvailabilityStatusAccepted), nil
}

func (w *wireCharger) OnChangeConfiguration(*core.ChangeConfigurationRequest) (*core.ChangeConfigurationConfirmation, error) {
	return core.NewChangeConfigurationConfirmation(core.ConfigurationStatusAccepted), nil
}

func (w *wireCharger) OnClearCache(*core.ClearCacheRequest) (*core.ClearCacheConfirmation, error) {
	return core.NewClearCacheConfirmation(core.ClearCacheStatusAccepted), nil
}

func (w *wireCharger) OnDataTransfer(*core.DataTransferRequest) (*core.DataTransferConfirmation, error) {
	return core.NewDataTransferConfirmation(core.DataTransferStatusAccepted), nil
}

func (w *wireCharger) OnGetConfiguration(*core.GetConfigurationRequest) (*core.GetConfigurationConfirmation, error) {
	return core.NewGetConfigurationConfirmation(nil), nil
}

func (w *wireCharger) OnReset(*core.ResetRequest) (*core.ResetConfirmation, error) {
	return core.NewResetConfirmation(core.ResetStatusAccepted), nil
}

func (w *wireCharger) OnUnlockConnector(*core.UnlockConnectorRequest) (*core.UnlockConnectorConfirmation, error) {
	return core.NewUnlockConnectorConfirmation(core.UnlockStatusNotSupported), nil
}
