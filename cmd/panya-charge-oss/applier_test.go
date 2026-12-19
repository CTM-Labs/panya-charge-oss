package main

import (
	"context"
	"strings"
	"testing"

	"github.com/CTM-Labs/panya-charge-oss/internal/config"
	"github.com/CTM-Labs/panya-charge-oss/pkg/csms"
)

// fakeFacade records lifecycle calls without touching real servers.
type fakeFacade struct {
	stopped bool
}

func (f *fakeFacade) Start(ctx context.Context) error                 { return nil }
func (f *fakeFacade) Stop()                                           { f.stopped = true }
func (f *fakeFacade) Subscribe(ctx context.Context, buffer int) <-chan csms.Event {
	return nil
}
func (f *fakeFacade) Chargers() []csms.ChargerInfo       { return nil }
func (f *fakeFacade) UpdateCharging(p csms.ChargingParams) error { return nil }
func (f *fakeFacade) SetLogLevel(level string) error             { return nil }
func (f *fakeFacade) HasActiveSession() ([]string, bool)         { return nil, false }
func (f *fakeFacade) MQTTStatus() (bool, string)                 { return false, "" }
func (f *fakeFacade) ChargingState() csms.ChargingState          { return csms.ChargingState{} }
func (f *fakeFacade) Savings() csms.SavingsInfo                  { return csms.SavingsInfo{} }

func TestBuildFacade_InvalidScheduleFails(t *testing.T) {
	cfg := &config.Config{
		Charging: config.ChargingConfig{
			MinAmps:              6,
			MaxAmps:              32,
			ContactorCooldownSec: 180,
			DefaultAmps:          6,
			Schedule: config.ScheduleConfig{
				Enabled:  true,
				Mode:     "offpeak",
				Start:    "22:00",
				End:      "06:00",
				Timezone: "",
			},
		},
	}
	_, err := buildFacade(cfg)
	if err == nil {
		t.Fatal("buildFacade with enabled schedule missing timezone: want error, got nil")
	}
	if !strings.Contains(err.Error(), "charging.schedule") {
		t.Errorf("error = %q, want it to mention charging.schedule", err)
	}
}

// TestRebuild_BuildFailsKeepsOldFacadeRunning reproduces issue #25 bug 3:
// a failed rebuild must not stop the running CSMS. The new facade is built
// first; the old one stops only after the new one constructs.
func TestRebuild_BuildFailsKeepsOldFacadeRunning(t *testing.T) {
	old := &fakeFacade{}
	a := newWebUIApplier(old, context.Background())

	cfg := &config.Config{}
	cfg.Charging.MinAmps = 3 // invalid: buildFacade rejects min_amps < 6

	if err := a.Rebuild(cfg); err == nil {
		t.Fatal("Rebuild with invalid config: want error, got nil")
	}
	if old.stopped {
		t.Fatal("old facade was stopped even though the new facade failed to build — charging control is dead")
	}
}
