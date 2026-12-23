package config

import (
	"os"
	"testing"
)

func TestEnvOverrides_ChargingIntegers(t *testing.T) {
	t.Run("charging_min_amps", func(t *testing.T) {
		t.Setenv("PANYA_CHARGING_MIN_AMPS", "10")
		cfg, err := Load("/nonexistent/config.yaml")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if cfg.Charging.MinAmps != 10 {
			t.Errorf("MinAmps = %d, want 10 (env override)", cfg.Charging.MinAmps)
		}
	})

	t.Run("charging_max_amps", func(t *testing.T) {
		t.Setenv("PANYA_CHARGING_MAX_AMPS", "24")
		cfg, err := Load("/nonexistent/config.yaml")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if cfg.Charging.MaxAmps != 24 {
			t.Errorf("MaxAmps = %d, want 24 (env override)", cfg.Charging.MaxAmps)
		}
	})

	t.Run("charging_default_amps", func(t *testing.T) {
		t.Setenv("PANYA_CHARGING_DEFAULT_AMPS", "16")
		cfg, err := Load("/nonexistent/config.yaml")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if cfg.Charging.DefaultAmps != 16 {
			t.Errorf("DefaultAmps = %d, want 16 (env override)", cfg.Charging.DefaultAmps)
		}
	})

	t.Run("charging_contactor_cooldown_sec", func(t *testing.T) {
		t.Setenv("PANYA_CHARGING_CONTACTOR_COOLDOWN_SEC", "240")
		cfg, err := Load("/nonexistent/config.yaml")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if cfg.Charging.ContactorCooldownSec != 240 {
			t.Errorf("ContactorCooldownSec = %d, want 240 (env override)", cfg.Charging.ContactorCooldownSec)
		}
	})

	t.Run("charging_phases", func(t *testing.T) {
		t.Setenv("PANYA_CHARGING_PHASES", "3")
		cfg, err := Load("/nonexistent/config.yaml")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if cfg.Charging.Phases != 3 {
			t.Errorf("Phases = %d, want 3 (env override)", cfg.Charging.Phases)
		}
	})

	t.Run("charging_voltage", func(t *testing.T) {
		t.Setenv("PANYA_CHARGING_VOLTAGE", "240")
		cfg, err := Load("/nonexistent/config.yaml")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if cfg.Charging.Voltage != 240 {
			t.Errorf("Voltage = %d, want 240 (env override)", cfg.Charging.Voltage)
		}
	})
}

func TestEnvOverrides_ChargingLowSurplusAction(t *testing.T) {
	t.Setenv("PANYA_CHARGING_LOW_SURPLUS_ACTION", "stop")
	cfg, err := Load("/nonexistent/config.yaml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Charging.LowSurplusAction != "stop" {
		t.Errorf("LowSurplusAction = %q, want \"stop\" (env override)", cfg.Charging.LowSurplusAction)
	}
}

func TestEnvOverrides_ChargingSchedule(t *testing.T) {
	t.Setenv("PANYA_CHARGING_SCHEDULE_ENABLED", "true")
	t.Setenv("PANYA_CHARGING_SCHEDULE_MODE", "solar_offpeak")
	t.Setenv("PANYA_CHARGING_SCHEDULE_START", "20:00")
	t.Setenv("PANYA_CHARGING_SCHEDULE_END", "08:00")
	t.Setenv("PANYA_CHARGING_SCHEDULE_TIMEZONE", "Asia/Bangkok")
	t.Setenv("PANYA_CHARGING_SCHEDULE_AMPS", "16")
	t.Setenv("PANYA_CHARGING_SCHEDULE_DAYS", "mon, tue ,, wednesday")

	cfg, err := Load("/nonexistent/config.yaml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	s := cfg.Charging.Schedule
	if !s.Enabled {
		t.Error("Enabled = false, want true (env override)")
	}
	if s.Mode != "solar_offpeak" {
		t.Errorf("Mode = %q, want solar_offpeak (env override)", s.Mode)
	}
	if s.Start != "20:00" {
		t.Errorf("Start = %q, want 20:00 (env override)", s.Start)
	}
	if s.End != "08:00" {
		t.Errorf("End = %q, want 08:00 (env override)", s.End)
	}
	if s.Timezone != "Asia/Bangkok" {
		t.Errorf("Timezone = %q, want Asia/Bangkok (env override)", s.Timezone)
	}
	if s.Amps != 16 {
		t.Errorf("Amps = %d, want 16 (env override)", s.Amps)
	}
	wantDays := []string{"mon", "tue", "wednesday"}
	if len(s.Days) != len(wantDays) {
		t.Fatalf("Days = %v, want %v", s.Days, wantDays)
	}
	for i := range wantDays {
		if s.Days[i] != wantDays[i] {
			t.Errorf("Days[%d] = %q, want %q", i, s.Days[i], wantDays[i])
		}
	}
}

func TestEnvOverrides_ChargingScheduleDefaultsAndFalse(t *testing.T) {
	t.Setenv("PANYA_CHARGING_SCHEDULE_ENABLED", "false")
	cfg, err := Load("/nonexistent/config.yaml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Charging.Schedule.Enabled {
		t.Error("Enabled = true, want false (env override)")
	}
	if cfg.Charging.Schedule.Mode != "offpeak" {
		t.Errorf("Mode = %q, want default offpeak", cfg.Charging.Schedule.Mode)
	}
	if cfg.Charging.Schedule.Start != "22:00" || cfg.Charging.Schedule.End != "06:00" {
		t.Errorf("Start/End = %q/%q, want defaults 22:00/06:00", cfg.Charging.Schedule.Start, cfg.Charging.Schedule.End)
	}
}

func TestEnvOverrides_Tariff(t *testing.T) {
	t.Setenv("PANYA_TARIFF_GRID_PRICE_PER_KWH", "5.5")
	t.Setenv("PANYA_TARIFF_EXPORT_PRICE_PER_KWH", "1.25")
	t.Setenv("PANYA_TARIFF_CURRENCY", "EUR")

	cfg, err := Load("/nonexistent/config.yaml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Tariff.GridPricePerKWh != 5.5 {
		t.Errorf("GridPricePerKWh = %v, want 5.5 (env override)", cfg.Tariff.GridPricePerKWh)
	}
	if cfg.Tariff.ExportPricePerKWh != 1.25 {
		t.Errorf("ExportPricePerKWh = %v, want 1.25 (env override)", cfg.Tariff.ExportPricePerKWh)
	}
	if cfg.Tariff.Currency != "EUR" {
		t.Errorf("Currency = %q, want EUR (env override)", cfg.Tariff.Currency)
	}
}

func TestEnvOverrides_TariffDefaults(t *testing.T) {
	_ = os.Unsetenv("PANYA_TARIFF_GRID_PRICE_PER_KWH")
	_ = os.Unsetenv("PANYA_TARIFF_EXPORT_PRICE_PER_KWH")
	_ = os.Unsetenv("PANYA_TARIFF_CURRENCY")

	cfg, err := Load("/nonexistent/config.yaml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Tariff.GridPricePerKWh != 4.20 {
		t.Errorf("GridPricePerKWh = %v, want 4.20 (default)", cfg.Tariff.GridPricePerKWh)
	}
	if cfg.Tariff.ExportPricePerKWh != 2.20 {
		t.Errorf("ExportPricePerKWh = %v, want 2.20 (default)", cfg.Tariff.ExportPricePerKWh)
	}
	if cfg.Tariff.Currency != "THB" {
		t.Errorf("Currency = %q, want THB (default)", cfg.Tariff.Currency)
	}
}

func TestEnvOverrides_EnergyHASSForecastEntityID(t *testing.T) {
	t.Setenv("PANYA_ENERGY_HASS_FORECAST_ENTITY_ID", "sensor.solcast_pv_forecast_power_now")
	cfg, err := Load("/nonexistent/config.yaml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Energy.HASS.ForecastEntityID != "sensor.solcast_pv_forecast_power_now" {
		t.Errorf("ForecastEntityID = %q, want sensor.solcast_pv_forecast_power_now (env override)", cfg.Energy.HASS.ForecastEntityID)
	}
}

func TestEnvOverrides_EnergyHASSForecastAttribute(t *testing.T) {
	t.Setenv("PANYA_ENERGY_HASS_FORECAST_ATTRIBUTE", "estimate10")
	cfg, err := Load("/nonexistent/config.yaml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Energy.HASS.ForecastAttribute != "estimate10" {
		t.Errorf("ForecastAttribute = %q, want estimate10 (env override)", cfg.Energy.HASS.ForecastAttribute)
	}
}

func TestEnvOverrides_MQTTDisconnectThreshold(t *testing.T) {
	t.Setenv("PANYA_MQTT_DISCONNECT_THRESHOLD_SEC", "120")
	cfg, err := Load("/nonexistent/config.yaml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.MQTT.DisconnectThresholdSec != 120 {
		t.Errorf("DisconnectThresholdSec = %d, want 120 (env override)", cfg.MQTT.DisconnectThresholdSec)
	}
}

func TestEnvOverrides_MQTTEncoding(t *testing.T) {
	t.Run("topic_grid_power", func(t *testing.T) {
		t.Setenv("PANYA_MQTT_TOPIC_GRID_POWER", "home/home/energy/power/total/instantaneous")
		cfg, err := Load("/nonexistent/config.yaml")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if cfg.MQTT.Topics["grid_power"] != "home/home/energy/power/total/instantaneous" {
			t.Errorf("Topics[grid_power] = %q, want %q (env override)",
				cfg.MQTT.Topics["grid_power"], "home/home/energy/power/total/instantaneous")
		}
	})

	t.Run("topic_solar_power", func(t *testing.T) {
		t.Setenv("PANYA_MQTT_TOPIC_SOLAR_POWER", "energy/solar/power/instantaneous")
		cfg, err := Load("/nonexistent/config.yaml")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if cfg.MQTT.Topics["solar_power"] != "energy/solar/power/instantaneous" {
			t.Errorf("Topics[solar_power] = %q, want %q (env override)",
				cfg.MQTT.Topics["solar_power"], "energy/solar/power/instantaneous")
		}
	})

	t.Run("topic_consumption_power", func(t *testing.T) {
		t.Setenv("PANYA_MQTT_TOPIC_CONSUMPTION_POWER", "energy/power/instantaneous")
		cfg, err := Load("/nonexistent/config.yaml")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if cfg.MQTT.Topics["consumption_power"] != "energy/power/instantaneous" {
			t.Errorf("Topics[consumption_power] = %q, want %q (env override)",
				cfg.MQTT.Topics["consumption_power"], "energy/power/instantaneous")
		}
	})
}

func TestEnvOverrides_Defaults(t *testing.T) {
	t.Run("charging_defaults_without_env", func(t *testing.T) {
		_ = os.Unsetenv("PANYA_CHARGING_MIN_AMPS")
		_ = os.Unsetenv("PANYA_CHARGING_MAX_AMPS")
		_ = os.Unsetenv("PANYA_CHARGING_DEFAULT_AMPS")
		_ = os.Unsetenv("PANYA_CHARGING_CONTACTOR_COOLDOWN_SEC")

		cfg, err := Load("/nonexistent/config.yaml")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if cfg.Charging.MinAmps != 6 {
			t.Errorf("MinAmps = %d, want 6 (default)", cfg.Charging.MinAmps)
		}
		if cfg.Charging.MaxAmps != 32 {
			t.Errorf("MaxAmps = %d, want 32 (default)", cfg.Charging.MaxAmps)
		}
		if cfg.Charging.DefaultAmps != 6 {
			t.Errorf("DefaultAmps = %d, want 6 (default)", cfg.Charging.DefaultAmps)
		}
		if cfg.Charging.ContactorCooldownSec != 180 {
			t.Errorf("ContactorCooldownSec = %d, want 180 (default)", cfg.Charging.ContactorCooldownSec)
		}
	})

	t.Run("empty_env_does_not_clear_default", func(t *testing.T) {
		os.Setenv("PANYA_CHARGING_MIN_AMPS", "")
		os.Unsetenv("PANYA_CHARGING_MIN_AMPS")

		cfg, err := Load("/nonexistent/config.yaml")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if cfg.Charging.MinAmps != 6 {
			t.Errorf("MinAmps = %d, want 6 (empty env should not override default)", cfg.Charging.MinAmps)
		}

		os.Setenv("PANYA_MQTT_DISCONNECT_THRESHOLD_SEC", "")
		os.Unsetenv("PANYA_MQTT_DISCONNECT_THRESHOLD_SEC")

		if cfg.MQTT.DisconnectThresholdSec != 60 {
			t.Errorf("DisconnectThresholdSec = %d, want 60 (empty env should not override default)", cfg.MQTT.DisconnectThresholdSec)
		}
	})
}

func TestEnvOverrides_MQTTTopicsEmptyDoesNotClear(t *testing.T) {
	_ = os.Unsetenv("PANYA_MQTT_TOPIC_GRID_POWER")
	_ = os.Unsetenv("PANYA_MQTT_TOPIC_SOLAR_POWER")
	_ = os.Unsetenv("PANYA_MQTT_TOPIC_CONSUMPTION_POWER")

	cfg, err := Load("/nonexistent/config.yaml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.MQTT.Topics["grid_power"] != "grid/power" {
		t.Errorf("Topics[grid_power] = %q, want %q (empty env should not clear default)",
			cfg.MQTT.Topics["grid_power"], "grid/power")
	}
}

func TestEnvOverrides_TariffTOUWindows(t *testing.T) {
	t.Setenv("PANYA_CHARGING_SCHEDULE_TIMEZONE", "Asia/Bangkok")
	t.Setenv("PANYA_TARIFF_TOU_WINDOWS", "22:00-06:00=2.80, 06:00-22:00=4.20")

	cfg, err := Load("/nonexistent/config.yaml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := []TOUWindowConfig{
		{Start: "22:00", End: "06:00", PricePerKWh: 2.80},
		{Start: "06:00", End: "22:00", PricePerKWh: 4.20},
	}
	if len(cfg.Tariff.TOUWindows) != len(want) {
		t.Fatalf("TOUWindows = %+v, want %+v", cfg.Tariff.TOUWindows, want)
	}
	for i := range want {
		if cfg.Tariff.TOUWindows[i] != want[i] {
			t.Errorf("TOUWindows[%d] = %+v, want %+v", i, cfg.Tariff.TOUWindows[i], want[i])
		}
	}
}

func TestEnvOverrides_TariffTOUWindowsInvalid(t *testing.T) {
	t.Setenv("PANYA_TARIFF_TOU_WINDOWS", "22:00-06:00")

	if _, err := Load("/nonexistent/config.yaml"); err == nil {
		t.Error("Load succeeded, want error for malformed PANYA_TARIFF_TOU_WINDOWS")
	}
}
