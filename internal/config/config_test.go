package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultsWhenNoFile(t *testing.T) {
	cfg, err := Load("/nonexistent/config.yaml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Server.OCPPPort != 8887 {
		t.Errorf("OCPPPort = %d, want 8887", cfg.Server.OCPPPort)
	}
	if cfg.Charging.MinAmps != 6 {
		t.Errorf("MinAmps = %d, want 6", cfg.Charging.MinAmps)
	}
	if cfg.Charging.ContactorCooldownSec != 180 {
		t.Errorf("ContactorCooldownSec = %d, want 180", cfg.Charging.ContactorCooldownSec)
	}
	if cfg.Charging.LowSurplusAction != "min_amps" {
		t.Errorf("LowSurplusAction = %q, want \"min_amps\"", cfg.Charging.LowSurplusAction)
	}
}

func TestScheduleDefaults(t *testing.T) {
	cfg := defaultConfig()
	s := cfg.Charging.Schedule
	if s.Enabled {
		t.Error("Schedule.Enabled = true, want false")
	}
	if s.Mode != "offpeak" {
		t.Errorf("Schedule.Mode = %q, want \"offpeak\"", s.Mode)
	}
	if s.Start != "22:00" {
		t.Errorf("Schedule.Start = %q, want \"22:00\"", s.Start)
	}
	if s.End != "06:00" {
		t.Errorf("Schedule.End = %q, want \"06:00\"", s.End)
	}
	if len(s.Days) != 0 {
		t.Errorf("Schedule.Days = %v, want empty/all days", s.Days)
	}
	if s.Timezone != "" {
		t.Errorf("Schedule.Timezone = %q, want empty", s.Timezone)
	}
	if s.Amps != 0 {
		t.Errorf("Schedule.Amps = %d, want 0", s.Amps)
	}
}

func TestScheduleValidation(t *testing.T) {
	valid := func(t *testing.T, mutate func(*ScheduleConfig)) {
		t.Helper()
		cfg := defaultConfig()
		cfg.Charging.Schedule.Enabled = true
		cfg.Charging.Schedule.Timezone = "Asia/Bangkok"
		mutate(&cfg.Charging.Schedule)
		if err := cfg.validate(); err != nil {
			t.Errorf("validate: %v", err)
		}
	}
	invalid := func(t *testing.T, mutate func(*ScheduleConfig)) {
		t.Helper()
		cfg := defaultConfig()
		cfg.Charging.Schedule.Enabled = true
		mutate(&cfg.Charging.Schedule)
		if err := cfg.validate(); err == nil {
			t.Error("validate succeeded, want error")
		}
	}

	valid(t, func(s *ScheduleConfig) {})
	valid(t, func(s *ScheduleConfig) {
		s.Mode = "solar_offpeak"
		s.Start = "09:00"
		s.End = "17:00"
		s.Days = []string{"mon", "tuesday"}
	})
	valid(t, func(s *ScheduleConfig) { s.Amps = 6 })
	valid(t, func(s *ScheduleConfig) { s.Amps = 32 })

	invalid(t, func(s *ScheduleConfig) { s.Mode = "bogus" })
	invalid(t, func(s *ScheduleConfig) { s.Start = "22:00"; s.End = "22:00" })
	invalid(t, func(s *ScheduleConfig) { s.Start = "24:00" })
	invalid(t, func(s *ScheduleConfig) { s.Timezone = "" })
	invalid(t, func(s *ScheduleConfig) { s.Timezone = "Not/AZone" })
	invalid(t, func(s *ScheduleConfig) { s.Days = []string{"funday"} })
	invalid(t, func(s *ScheduleConfig) { s.Amps = 5 })
	invalid(t, func(s *ScheduleConfig) { s.Amps = 33 })
	invalid(t, func(s *ScheduleConfig) { s.Amps = -1 })
}

func TestScheduleValidationDisabledIgnoresInvalidFields(t *testing.T) {
	cfg := defaultConfig()
	cfg.Charging.Schedule.Enabled = false
	cfg.Charging.Schedule.Mode = "bogus"
	cfg.Charging.Schedule.Start = "bad"
	cfg.Charging.Schedule.Timezone = ""
	cfg.Charging.Schedule.Days = []string{"funday"}
	cfg.Charging.Schedule.Amps = 100
	if err := cfg.validate(); err != nil {
		t.Errorf("validate: %v, want nil when schedule is disabled", err)
	}
}

func TestLowSurplusActionValidation(t *testing.T) {
	for _, tt := range []struct {
		action  string
		wantErr bool
	}{
		{"min_amps", false},
		{"stop", false},
		{"", true},
		{"halt", true},
	} {
		t.Run(tt.action, func(t *testing.T) {
			cfg := defaultConfig()
			cfg.Charging.LowSurplusAction = tt.action
			if err := cfg.validate(); (err != nil) != tt.wantErr {
				t.Errorf("validate() error = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}

func TestEnvOverrides(t *testing.T) {
	t.Setenv("PANYA_SERVER_OCPP_PORT", "7777")
	t.Setenv("PANYA_MQTT_BROKER", "tcp://override:1883")

	cfg, err := Load("/nonexistent/config.yaml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Server.OCPPPort != 7777 {
		t.Errorf("OCPPPort = %d, want 7777 (env override)", cfg.Server.OCPPPort)
	}
	if cfg.MQTT.Broker != "tcp://override:1883" {
		t.Errorf("MQTT.Broker = %q, want %q (env override)", cfg.MQTT.Broker, "tcp://override:1883")
	}
}

func TestEnvOverride_LogFormat(t *testing.T) {
	t.Setenv("PANYA_SERVER_LOG_FORMAT", "json")

	cfg, err := Load("/nonexistent/config.yaml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Server.LogFormat != "json" {
		t.Errorf("LogFormat = %q, want %q (env override)", cfg.Server.LogFormat, "json")
	}
}

func TestValidation_LogFormat(t *testing.T) {
	cfg := defaultConfig()
	cfg.Server.LogFormat = "xml"
	if err := cfg.validate(); err == nil {
		t.Error("validate should fail for invalid log_format")
	}
}

func TestValidation_MinAmps(t *testing.T) {
	cfg := defaultConfig()
	cfg.Charging.MinAmps = 3
	if err := cfg.validate(); err == nil {
		t.Error("validate should fail for min_amps < 6")
	}
}

func TestValidation_MinExceedsMax(t *testing.T) {
	cfg := defaultConfig()
	cfg.Charging.MinAmps = 20
	cfg.Charging.MaxAmps = 10
	if err := cfg.validate(); err == nil {
		t.Error("validate should fail when min_amps > max_amps")
	}
}

func TestTariffDefaults(t *testing.T) {
	cfg := defaultConfig()
	if cfg.Tariff.GridPricePerKWh != 4.20 {
		t.Errorf("GridPricePerKWh = %v, want 4.20", cfg.Tariff.GridPricePerKWh)
	}
	if cfg.Tariff.ExportPricePerKWh != 2.20 {
		t.Errorf("ExportPricePerKWh = %v, want 2.20", cfg.Tariff.ExportPricePerKWh)
	}
	if cfg.Tariff.Currency != "THB" {
		t.Errorf("Currency = %q, want THB", cfg.Tariff.Currency)
	}
}

func TestValidation_Tariff(t *testing.T) {
	t.Run("negative grid price", func(t *testing.T) {
		cfg := defaultConfig()
		cfg.Tariff.GridPricePerKWh = -1
		if err := cfg.validate(); err == nil {
			t.Error("validate should fail for negative grid_price_per_kwh")
		}
	})
	t.Run("negative export price", func(t *testing.T) {
		cfg := defaultConfig()
		cfg.Tariff.ExportPricePerKWh = -1
		if err := cfg.validate(); err == nil {
			t.Error("validate should fail for negative export_price_per_kwh")
		}
	})
	t.Run("empty currency", func(t *testing.T) {
		cfg := defaultConfig()
		cfg.Tariff.Currency = ""
		if err := cfg.validate(); err == nil {
			t.Error("validate should fail for empty currency")
		}
	})
	t.Run("valid custom tariff", func(t *testing.T) {
		cfg := defaultConfig()
		cfg.Tariff.GridPricePerKWh = 0.30
		cfg.Tariff.ExportPricePerKWh = 0.08
		cfg.Tariff.Currency = "EUR"
		if err := cfg.validate(); err != nil {
			t.Errorf("validate: %v", err)
		}
	})
}

func TestWebUIDefaults(t *testing.T) {
	t.Helper()

	cfg := defaultConfig()

	if cfg.WebUI.Enabled != false {
		t.Errorf("Enabled = %v, want false", cfg.WebUI.Enabled)
	}
	if cfg.WebUI.Listen != "127.0.0.1:8888" {
		t.Errorf("Listen = %q, want %q", cfg.WebUI.Listen, "127.0.0.1:8888")
	}
	if cfg.WebUI.Token != "" {
		t.Errorf("Token = %q, want empty", cfg.WebUI.Token)
	}
}

func TestWebUIEnabled(t *testing.T) {
	t.Helper()

	cfg := defaultConfig()
	cfg.WebUI.Enabled = true

	if err := cfg.validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
}

func TestWebUIEnablement(t *testing.T) {
	t.Helper()

	t.Run("false disabled", func(t *testing.T) {
		cfg := defaultConfig()
		cfg.WebUI.Enabled = false
		if err := cfg.validate(); err != nil {
			t.Errorf("validate: %v", err)
		}
	})

	t.Run("true enabled", func(t *testing.T) {
		cfg := defaultConfig()
		cfg.WebUI.Enabled = true
		if err := cfg.validate(); err != nil {
			t.Errorf("validate: %v", err)
		}
	})
}

func TestWebUIListen(t *testing.T) {
	t.Helper()

	tests := []struct {
		name    string
		listen  string
		wantErr bool
	}{
		{"loopback", "127.0.0.1:8888", false},
		{"localhost", "localhost:8888", false},
		{"ipv6 loopback", "::1:8888", false},
		{"ipv6 loopback bracketed", "[::1]:8888", false},
		{"all", "0.0.0.0:8888", true},
		{"localhost any", "localhost", false},
		{"port only", ":8888", true},
		{"ipv4 any", "0.0.0.0", true},
		{"ipv6 any", "::", true},
		{"ipv6 any bracketed", "[::]", true},
		{"invalid", "127.256.0:8888", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := defaultConfig()
			cfg.WebUI.Listen = tt.listen
			cfg.WebUI.Enabled = true
			if err := cfg.validate(); (err != nil) != tt.wantErr {
				t.Errorf("validate() error = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}

func TestWebUIListenAddr(t *testing.T) {
	t.Helper()

	tests := []struct {
		name    string
		addr    string
		wantErr bool
	}{
		{"valid port", ":8888", true},
		{"valid port 0", ":0", true},
		{"no port", "localhost", false},
		{"no port all", "0.0.0.0", true},
		{"no port any", "::", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := defaultConfig()
			cfg.WebUI.Listen = tt.addr
			cfg.WebUI.Enabled = true
			if err := cfg.validate(); (err != nil) != tt.wantErr {
				t.Errorf("validate() error = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}

func TestWebUIToken(t *testing.T) {
	t.Helper()

	cfg := defaultConfig()
	cfg.WebUI.Listen = "0.0.0.0:8888"
	cfg.WebUI.Enabled = true
	cfg.WebUI.Token = "mytoken"

	if err := cfg.validate(); err != nil {
		t.Errorf("validate: %v", err)
	}
}

func TestWebUIEnv(t *testing.T) {
	t.Helper()

	t.Setenv("PANYA_WEBUI_ENABLED", "true")
	t.Setenv("PANYA_WEBUI_LISTEN", "0.0.0.0:8888")
	t.Setenv("PANYA_WEBUI_TOKEN", "envtoken")

	cfg, err := Load("/nonexistent/config.yaml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if !cfg.WebUI.Enabled {
		t.Errorf("Enabled = %v, want true (env)", cfg.WebUI.Enabled)
	}
	if cfg.WebUI.Listen != "0.0.0.0:8888" {
		t.Errorf("Listen = %q, want %q (env)", cfg.WebUI.Listen, "0.0.0.0:8888")
	}
	if cfg.WebUI.Token != "envtoken" {
		t.Errorf("Token = %q, want %q (env)", cfg.WebUI.Token, "envtoken")
	}
}

func TestWebUIEnvBool(t *testing.T) {
	t.Helper()

	tests := []struct {
		name   string
		val    string
		wantEn bool
	}{
		{"1 enabled", "1", true},
		{"true enabled", "true", true},
		{"0 disabled", "0", false},
		{"false disabled", "false", false},
		{"empty disabled", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("PANYA_WEBUI_ENABLED", tt.val)
			cfg, err := Load("/nonexistent/config.yaml")
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if cfg.WebUI.Enabled != tt.wantEn {
				t.Errorf("Enabled = %v, want %v (env %q)", cfg.WebUI.Enabled, tt.wantEn, tt.val)
			}
		})
	}
}

func TestChargingDefaults_PhasesVoltage(t *testing.T) {
	cfg, err := Load("/nonexistent/config.yaml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Charging.Phases != 1 {
		t.Errorf("Phases = %d, want 1", cfg.Charging.Phases)
	}
	if cfg.Charging.Voltage != 230 {
		t.Errorf("Voltage = %d, want 230", cfg.Charging.Voltage)
	}
}

func TestChargingYAML_PhasesVoltage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	yaml := "charging:\n  phases: 3\n  voltage: 240\n"
	if err := os.WriteFile(path, []byte(yaml), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Charging.Phases != 3 {
		t.Errorf("Phases = %d, want 3 (yaml)", cfg.Charging.Phases)
	}
	if cfg.Charging.Voltage != 240 {
		t.Errorf("Voltage = %d, want 240 (yaml)", cfg.Charging.Voltage)
	}
}

func TestValidation_Phases(t *testing.T) {
	for _, phases := range []int{1, 3} {
		cfg := defaultConfig()
		cfg.Charging.Phases = phases
		if err := cfg.validate(); err != nil {
			t.Errorf("validate should accept phases %d, got %v", phases, err)
		}
	}
	for _, phases := range []int{0, 2} {
		cfg := defaultConfig()
		cfg.Charging.Phases = phases
		err := cfg.validate()
		if err == nil {
			t.Errorf("validate should fail for phases %d", phases)
		} else if !strings.Contains(err.Error(), "charging.phases") {
			t.Errorf("error %q should name charging.phases", err)
		}
	}
}

func TestValidation_Voltage(t *testing.T) {
	for _, voltage := range []int{0, -230} {
		cfg := defaultConfig()
		cfg.Charging.Voltage = voltage
		err := cfg.validate()
		if err == nil {
			t.Errorf("validate should fail for voltage %d", voltage)
		} else if !strings.Contains(err.Error(), "charging.voltage") {
			t.Errorf("error %q should name charging.voltage", err)
		}
	}
}

func TestTariffTOUWindowsValidation(t *testing.T) {
	valid := func(t *testing.T, mutate func(*Config)) {
		t.Helper()
		cfg := defaultConfig()
		cfg.Charging.Schedule.Timezone = "Asia/Bangkok"
		cfg.Tariff.TOUWindows = []TOUWindowConfig{
			{Start: "06:00", End: "22:00", PricePerKWh: 4.20},
			{Start: "22:00", End: "06:00", PricePerKWh: 2.80},
		}
		mutate(cfg)
		if err := cfg.validate(); err != nil {
			t.Errorf("validate: %v", err)
		}
	}
	invalid := func(t *testing.T, mutate func(*Config)) {
		t.Helper()
		cfg := defaultConfig()
		cfg.Charging.Schedule.Timezone = "Asia/Bangkok"
		cfg.Tariff.TOUWindows = []TOUWindowConfig{{Start: "22:00", End: "06:00", PricePerKWh: 2.80}}
		mutate(cfg)
		if err := cfg.validate(); err == nil {
			t.Error("validate succeeded, want error")
		}
	}

	valid(t, func(cfg *Config) {})
	valid(t, func(cfg *Config) { cfg.Tariff.TOUWindows = nil })
	valid(t, func(cfg *Config) { cfg.Tariff.TOUWindows[0].PricePerKWh = 0 })

	invalid(t, func(cfg *Config) { cfg.Tariff.TOUWindows[0].PricePerKWh = -1 })
	invalid(t, func(cfg *Config) { cfg.Tariff.TOUWindows[0].Start = "bad" })
	invalid(t, func(cfg *Config) { cfg.Tariff.TOUWindows[0].Start = "24:00" })
	invalid(t, func(cfg *Config) { cfg.Tariff.TOUWindows[0].End = "22:00" })
	invalid(t, func(cfg *Config) {
		cfg.Tariff.TOUWindows[0].Start = "22:00"
		cfg.Tariff.TOUWindows[0].End = "22:00"
	})
	invalid(t, func(cfg *Config) { cfg.Charging.Schedule.Timezone = "" })
	invalid(t, func(cfg *Config) { cfg.Charging.Schedule.Timezone = "Not/AZone" })
}

func TestLoad_YAMLTOUWindows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	data := `
charging:
  schedule:
    timezone: Asia/Bangkok
tariff:
  grid_price_per_kwh: 4.20
  export_price_per_kwh: 2.20
  currency: THB
  tou_windows:
    - start: "06:00"
      end: "22:00"
      price_per_kwh: 4.20
    - start: "22:00"
      end: "06:00"
      price_per_kwh: 2.80
`
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.Tariff.TOUWindows) != 2 {
		t.Fatalf("TOUWindows len = %d, want 2", len(cfg.Tariff.TOUWindows))
	}
	if cfg.Tariff.TOUWindows[1].Start != "22:00" || cfg.Tariff.TOUWindows[1].End != "06:00" || cfg.Tariff.TOUWindows[1].PricePerKWh != 2.80 {
		t.Errorf("TOUWindows[1] = %+v, want 22:00-06:00 at 2.80", cfg.Tariff.TOUWindows[1])
	}
}
