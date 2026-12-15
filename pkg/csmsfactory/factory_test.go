package csmsfactory

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/CTM-Labs/panya-charge-oss/internal/config"
)

func TestNew_RejectsMinAmpsBelow6(t *testing.T) {
	_, err := New(Config{
		Charging: config.ChargingConfig{MinAmps: 3, MaxAmps: 32},
	})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "min_amps")
}

func TestNew_MinAmpsZeroDoesNotError(t *testing.T) {
	_, err := New(Config{
		Charging: config.ChargingConfig{MinAmps: 0, MaxAmps: 32},
		MQTT:     MQTTConfig{Broker: "tcp://invalid:1"},
	})
	if err != nil {
		assert.NotContains(t, err.Error(), "min_amps")
	}
}

func TestNew_RejectsMaxAmpsAbove32(t *testing.T) {
	_, err := New(Config{
		Charging: config.ChargingConfig{MinAmps: 6, MaxAmps: 48},
	})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "max_amps")
}

func TestNew_AppliesDefaultsBeforeConnection(t *testing.T) {
	_, err := New(Config{
		MQTT: MQTTConfig{Broker: "tcp://invalid:1"},
	})
	if err != nil {
		assert.NotContains(t, err.Error(), "min_amps")
		assert.NotContains(t, err.Error(), "max_amps")
		assert.NotContains(t, err.Error(), "phases")
		assert.NotContains(t, err.Error(), "voltage")
	}
}

func TestNew_ValidScheduleConfigAccepted(t *testing.T) {
	_, err := New(Config{
		Charging: config.ChargingConfig{
			Schedule: config.ScheduleConfig{
				Enabled:  true,
				Mode:     "offpeak",
				Start:    "22:00",
				End:      "06:00",
				Days:     []string{"mon", "tue"},
				Timezone: "Asia/Bangkok",
				Amps:     16,
			},
		},
	})
	assert.NoError(t, err)
}

func TestNew_InvalidScheduleConfigRejected(t *testing.T) {
	_, err := New(Config{
		Charging: config.ChargingConfig{
			Schedule: config.ScheduleConfig{
				Enabled:  true,
				Mode:     "offpeak",
				Start:    "bad",
				End:      "06:00",
				Timezone: "Asia/Bangkok",
			},
		},
	})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "charging.schedule")
}

func TestNew_UnsetTariffFallsBackToDefaults(t *testing.T) {
	f, err := New(Config{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	got := f.Savings()
	if got.Currency != "THB" {
		t.Errorf("Savings().Currency = %q, want THB (factory must not drop the tariff)", got.Currency)
	}
}

func TestNew_RejectsInvalidPhases(t *testing.T) {
	_, err := New(Config{
		Charging: config.ChargingConfig{MinAmps: 6, MaxAmps: 32, Phases: 2},
	})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "charging.phases")
}
