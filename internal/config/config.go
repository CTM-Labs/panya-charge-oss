package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/CTM-Labs/panya-charge-oss/internal/domain/savings"
	"github.com/CTM-Labs/panya-charge-oss/internal/domain/smartcharging"
)

// Config holds all application configuration loaded from config.yaml and env vars.
type Config struct {
	Server   ServerConfig   `yaml:"server"`
	MQTT     MQTTConfig     `yaml:"mqtt"`
	Charging ChargingConfig `yaml:"charging"`
	WebUI    WebUIConfig    `yaml:"webui"`
	Energy   EnergyConfig   `yaml:"energy"`
	Tariff   TariffConfig   `yaml:"tariff"`
}

// TariffConfig holds electricity prices used to estimate money savings.
// GridPricePerKWh is the default/baseline rate outside TOUWindows.
type TariffConfig struct {
	GridPricePerKWh   float64           `yaml:"grid_price_per_kwh"`
	ExportPricePerKWh float64           `yaml:"export_price_per_kwh"`
	Currency          string            `yaml:"currency"`
	TOUWindows        []TOUWindowConfig `yaml:"tou_windows"`
}

// TOUWindowConfig is a time-of-day tariff window. Times use the configured
// charging.schedule.timezone.
type TOUWindowConfig struct {
	Start       string  `yaml:"start"`
	End         string  `yaml:"end"`
	PricePerKWh float64 `yaml:"price_per_kwh"`
}

// SavingsTariff converts the tariff config into a validated savings tariff.
func (t TariffConfig) SavingsTariff(timezone string) (savings.Tariff, error) {
	windows := make([]savings.TariffWindow, len(t.TOUWindows))
	for i, w := range t.TOUWindows {
		windows[i] = savings.TariffWindow{Start: w.Start, End: w.End, PricePerKWh: w.PricePerKWh}
	}
	return savings.NewTariff(t.GridPricePerKWh, t.ExportPricePerKWh, t.Currency, timezone, windows)
}

type EnergyConfig struct {
	HASS HASSConfig `yaml:"hass"`
}

type HASSConfig struct {
	GridEntityID        string `yaml:"grid_entity_id"`
	SolarEntityID       string `yaml:"solar_entity_id"`
	ConsumptionEntityID string `yaml:"consumption_entity_id"`
	ForecastEntityID    string `yaml:"forecast_entity_id"`
	ForecastAttribute   string `yaml:"forecast_attribute"`
	Token               string `yaml:"-"` // env only, never in YAML
}

type ServerConfig struct {
	OCPPPort  int    `yaml:"ocpp_port"`
	OCPPPath  string `yaml:"ocpp_path"`
	LogLevel  string `yaml:"log_level"`
	LogFormat string `yaml:"log_format"`
}

type WebUIConfig struct {
	Enabled       bool   `yaml:"enabled"`
	StatusEnabled bool   `yaml:"status_enabled"`
	Listen        string `yaml:"listen"`
	Token         string `yaml:"token"`
}

type MQTTConfig struct {
	Broker                 string            `yaml:"broker"`
	ClientID               string            `yaml:"client_id"`
	Username               string            `yaml:"username"`
	Password               string            `yaml:"password"`
	BaseTopic              string            `yaml:"base_topic"`
	Topics                 map[string]string `yaml:"topics"`
	DisconnectThresholdSec int               `yaml:"disconnect_threshold_sec"`
}

type ChargingConfig struct {
	MinAmps              int            `yaml:"min_amps"`
	MaxAmps              int            `yaml:"max_amps"`
	ContactorCooldownSec int            `yaml:"contactor_cooldown_sec"`
	DefaultAmps          int            `yaml:"default_amps"`
	SolarThresholdW      int            `yaml:"solar_threshold_w"`
	// Phases is the number of phases the car charges on: 1 or 3.
	Phases int `yaml:"phases"`
	// Voltage is the phase-to-neutral voltage in volts, not line-to-line.
	Voltage              int            `yaml:"voltage"`
	LowSurplusAction     string         `yaml:"low_surplus_action"`
	Schedule             ScheduleConfig `yaml:"schedule"`
}

type ScheduleConfig struct {
	Enabled  bool     `yaml:"enabled"`
	Mode     string   `yaml:"mode"`
	Start    string   `yaml:"start"`
	End      string   `yaml:"end"`
	Days     []string `yaml:"days"`
	Timezone string   `yaml:"timezone"`
	Amps     int      `yaml:"amps"`
}

// Load reads configuration from the given YAML file path, then overlays
// environment variable overrides (PANYA_<SECTION>_<KEY> format).
func Load(path string) (*Config, error) {
	cfg := defaultConfig()

	if path != "" {
		//nolint:gosec // G304: config path is from trusted CLI flag
		data, err := os.ReadFile(path)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				return nil, fmt.Errorf("read config file %s: %w", path, err)
			}
		} else {
			if err := yaml.Unmarshal(data, cfg); err != nil {
				return nil, fmt.Errorf("parse config yaml: %w", err)
			}
		}
	}

	if err := applyEnvOverrides(cfg); err != nil {
		return nil, err
	}

	if err := cfg.validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

func defaultConfig() *Config {
	return &Config{
		Server: ServerConfig{
			OCPPPort:  8887,
			OCPPPath:  "/{ws}",
			LogLevel:  "info",
			LogFormat: "text",
		},
		MQTT: MQTTConfig{
			Broker:                 "tcp://localhost:1883",
			ClientID:               "panya-charge",
			BaseTopic:              "panya",
			DisconnectThresholdSec: 60,
			Topics: map[string]string{
				"charge_status":          "charge/status",
				"charge_power":           "charge/power",
				"charge_energy":          "charge/energy",
				"grid_power":             "grid/power",
				"solar_power":            "",
				"consumption_power":      "",
				"command_set_amps":       "charge/command/set_amps",
				"command_state":          "charge/command/state",
				"smart_charging_command": "smart_charging/command",
			},
		},
		WebUI: WebUIConfig{
			Enabled:       false,
			StatusEnabled: true,
			Listen:        "127.0.0.1:8888",
			Token:         "",
		},
		Charging: ChargingConfig{
			MinAmps:              6,
			MaxAmps:              32,
			ContactorCooldownSec: 180,
			DefaultAmps:          6,
			Phases:               1,
			Voltage:              230,
			LowSurplusAction:     "min_amps",
			Schedule: ScheduleConfig{
				Enabled:  false,
				Mode:     "offpeak",
				Start:    "22:00",
				End:      "06:00",
				Days:     nil,
				Timezone: "",
				Amps:     0,
			},
		},
		Tariff: TariffConfig{
			GridPricePerKWh:   4.20, // MEA residential retail rate (THB/kWh)
			ExportPricePerKWh: 2.20, // MEA solar buyback rate (THB/kWh)
			Currency:          "THB",
		},
	}
}

func applyEnvOverrides(cfg *Config) error {
	strOverrides := map[string]*string{
		"PANYA_MQTT_BROKER":                       &cfg.MQTT.Broker,
		"PANYA_MQTT_CLIENT_ID":                    &cfg.MQTT.ClientID,
		"PANYA_MQTT_USERNAME":                     &cfg.MQTT.Username,
		"PANYA_MQTT_PASSWORD":                     &cfg.MQTT.Password,
		"PANYA_MQTT_BASE_TOPIC":                   &cfg.MQTT.BaseTopic,
		"PANYA_SERVER_LOG_LEVEL":                  &cfg.Server.LogLevel,
		"PANYA_SERVER_LOG_FORMAT":                 &cfg.Server.LogFormat,
		"PANYA_WEBUI_LISTEN":                      &cfg.WebUI.Listen,
		"PANYA_WEBUI_TOKEN":                       &cfg.WebUI.Token,
		"PANYA_CHARGING_LOW_SURPLUS_ACTION":       &cfg.Charging.LowSurplusAction,
		"PANYA_CHARGING_SCHEDULE_MODE":            &cfg.Charging.Schedule.Mode,
		"PANYA_CHARGING_SCHEDULE_START":           &cfg.Charging.Schedule.Start,
		"PANYA_CHARGING_SCHEDULE_END":             &cfg.Charging.Schedule.End,
		"PANYA_CHARGING_SCHEDULE_TIMEZONE":        &cfg.Charging.Schedule.Timezone,
		"PANYA_ENERGY_HASS_GRID_ENTITY_ID":        &cfg.Energy.HASS.GridEntityID,
		"PANYA_ENERGY_HASS_SOLAR_ENTITY_ID":       &cfg.Energy.HASS.SolarEntityID,
		"PANYA_ENERGY_HASS_CONSUMPTION_ENTITY_ID": &cfg.Energy.HASS.ConsumptionEntityID,
		"PANYA_ENERGY_HASS_FORECAST_ENTITY_ID":    &cfg.Energy.HASS.ForecastEntityID,
		"PANYA_ENERGY_HASS_FORECAST_ATTRIBUTE":    &cfg.Energy.HASS.ForecastAttribute,
		"PANYA_HASS_TOKEN":                        &cfg.Energy.HASS.Token,
		"PANYA_TARIFF_CURRENCY":                   &cfg.Tariff.Currency,
	}
	for env, ptr := range strOverrides {
		if val := os.Getenv(env); val != "" {
			*ptr = val
		}
	}

	intOverrides := map[string]*int{
		"PANYA_SERVER_OCPP_PORT":                &cfg.Server.OCPPPort,
		"PANYA_CHARGING_MIN_AMPS":               &cfg.Charging.MinAmps,
		"PANYA_CHARGING_MAX_AMPS":               &cfg.Charging.MaxAmps,
		"PANYA_CHARGING_DEFAULT_AMPS":           &cfg.Charging.DefaultAmps,
		"PANYA_CHARGING_CONTACTOR_COOLDOWN_SEC": &cfg.Charging.ContactorCooldownSec,
		"PANYA_CHARGING_SOLAR_THRESHOLD_W":      &cfg.Charging.SolarThresholdW,
		"PANYA_CHARGING_PHASES":                 &cfg.Charging.Phases,
		"PANYA_CHARGING_VOLTAGE":                &cfg.Charging.Voltage,
		"PANYA_CHARGING_SCHEDULE_AMPS":          &cfg.Charging.Schedule.Amps,
		"PANYA_MQTT_DISCONNECT_THRESHOLD_SEC":   &cfg.MQTT.DisconnectThresholdSec,
	}
	for env, ptr := range intOverrides {
		if val := os.Getenv(env); val != "" {
			if n, err := strconv.Atoi(val); err == nil {
				*ptr = n
			}
		}
	}

	floatOverrides := map[string]*float64{
		"PANYA_TARIFF_GRID_PRICE_PER_KWH":   &cfg.Tariff.GridPricePerKWh,
		"PANYA_TARIFF_EXPORT_PRICE_PER_KWH": &cfg.Tariff.ExportPricePerKWh,
	}
	for env, ptr := range floatOverrides {
		if val := os.Getenv(env); val != "" {
			if f, err := strconv.ParseFloat(val, 64); err == nil {
				*ptr = f
			}
		}
	}

	boolOverrides := map[string]*bool{
		"PANYA_WEBUI_ENABLED":             &cfg.WebUI.Enabled,
		"PANYA_WEBUI_STATUS_ENABLED":      &cfg.WebUI.StatusEnabled,
		"PANYA_CHARGING_SCHEDULE_ENABLED": &cfg.Charging.Schedule.Enabled,
	}
	for env, ptr := range boolOverrides {
		if val := os.Getenv(env); val != "" {
			if b, err := strconv.ParseBool(val); err == nil {
				*ptr = b
			}
		}
	}

	if val := os.Getenv("PANYA_TARIFF_TOU_WINDOWS"); val != "" {
		windows, err := parseTOUWindowsEnv(val)
		if err != nil {
			return fmt.Errorf("parse PANYA_TARIFF_TOU_WINDOWS: %w", err)
		}
		cfg.Tariff.TOUWindows = windows
	}

	if val := os.Getenv("PANYA_CHARGING_SCHEDULE_DAYS"); val != "" {
		days := []string{}
		for _, day := range strings.Split(val, ",") {
			if day = strings.TrimSpace(day); day != "" {
				days = append(days, day)
			}
		}
		cfg.Charging.Schedule.Days = days
	}

	topicOverrides := map[string]string{
		"PANYA_MQTT_TOPIC_GRID_POWER":        "grid_power",
		"PANYA_MQTT_TOPIC_SOLAR_POWER":       "solar_power",
		"PANYA_MQTT_TOPIC_CONSUMPTION_POWER": "consumption_power",
	}
	for env, topicKey := range topicOverrides {
		if val := os.Getenv(env); val != "" {
			cfg.MQTT.Topics[topicKey] = val
		}
	}
	return nil
}

// parseTOUWindowsEnv parses comma-separated windows in the form
// HH:MM-HH:MM=price (for example "22:00-06:00=2.80,06:00-22:00=4.20").
func parseTOUWindowsEnv(s string) ([]TOUWindowConfig, error) {
	var windows []TOUWindowConfig
	for _, entry := range strings.Split(s, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		spec, priceSpec, ok := strings.Cut(entry, "=")
		if !ok {
			return nil, fmt.Errorf("window %q missing =price", entry)
		}
		start, end, ok := strings.Cut(spec, "-")
		if !ok {
			return nil, fmt.Errorf("window %q missing start-end", entry)
		}
		price, err := strconv.ParseFloat(strings.TrimSpace(priceSpec), 64)
		if err != nil {
			return nil, fmt.Errorf("window %q invalid price: %w", entry, err)
		}
		windows = append(windows, TOUWindowConfig{
			Start:       strings.TrimSpace(start),
			End:         strings.TrimSpace(end),
			PricePerKWh: price,
		})
	}
	return windows, nil
}

func (c *Config) validate() error {
	if c.Server.OCPPPort <= 0 || c.Server.OCPPPort > 65535 {
		return fmt.Errorf("server.ocpp_port must be 1-65535, got %d", c.Server.OCPPPort)
	}
	if c.Charging.MinAmps < 6 {
		return fmt.Errorf("charging.min_amps must be >= 6 (IEC 61851 minimum), got %d", c.Charging.MinAmps)
	}
	if c.Charging.MaxAmps > 32 {
		return fmt.Errorf("charging.max_amps must be <= 32 (Type 2 maximum), got %d", c.Charging.MaxAmps)
	}
	if c.Server.LogFormat != "" && c.Server.LogFormat != "json" && c.Server.LogFormat != "text" {
		return fmt.Errorf("server.log_format must be 'json' or 'text', got %q", c.Server.LogFormat)
	}
	if c.Charging.MinAmps > c.Charging.MaxAmps {
		return fmt.Errorf("charging.min_amps (%d) > charging.max_amps (%d)",
			c.Charging.MinAmps, c.Charging.MaxAmps)
	}
	if c.Charging.Phases != 1 && c.Charging.Phases != 3 {
		return fmt.Errorf("charging.phases must be 1 or 3, got %d", c.Charging.Phases)
	}
	if c.Charging.Voltage <= 0 {
		return fmt.Errorf("charging.voltage must be > 0, got %d", c.Charging.Voltage)
	}
	if _, err := c.Tariff.SavingsTariff(c.Charging.Schedule.Timezone); err != nil {
		return fmt.Errorf("tariff: %w", err)
	}
	switch c.Charging.LowSurplusAction {
	case "min_amps", "stop":
	default:
		return fmt.Errorf("charging.low_surplus_action must be 'min_amps' or 'stop', got %q", c.Charging.LowSurplusAction)
	}
	if c.Charging.Schedule.Enabled {
		if _, err := smartcharging.NewSchedule(
			c.Charging.Schedule.Mode,
			c.Charging.Schedule.Start,
			c.Charging.Schedule.End,
			c.Charging.Schedule.Days,
			c.Charging.Schedule.Timezone,
		); err != nil {
			return fmt.Errorf("charging.schedule: %w", err)
		}
		amps := c.Charging.Schedule.Amps
		if amps != 0 && (amps < c.Charging.MinAmps || amps > c.Charging.MaxAmps) {
			return fmt.Errorf("charging.schedule.amps must be 0 or between min_amps (%d) and max_amps (%d), got %d",
				c.Charging.MinAmps, c.Charging.MaxAmps, amps)
		}
	}
	if c.WebUI.Enabled {
		if c.WebUI.Listen == "" {
			return fmt.Errorf("server.webui listen address required, got empty")
		}
		if !isLoopback(c.WebUI.Listen) && c.WebUI.Token == "" {
			return fmt.Errorf("server.webui requires a token when binding to non-loopback address %q", c.WebUI.Listen)
		}
	}
	return nil
}

func isLoopback(addr string) bool {
	if addr == "localhost" || addr == "localhost:8888" || addr == "127.0.0.1" || addr == "127.0.0.1:8888" || addr == "::1" || addr == "::1:8888" {
		return true
	}
	if addr == "" {
		return false
	}
	host, _, _ := net.SplitHostPort(addr)
	if host == "" {
		return false
	}
	return host == "127.0.0.1" || host == "::1" || strings.HasPrefix(host, "[::")
}

// LogLevelUpper returns the log level in uppercase for slog.
func (c *Config) LogLevelUpper() string {
	return strings.ToUpper(c.Server.LogLevel)
}

// Validate checks the config for correctness. Exported for use by the
// WebUI save handler which builds a candidate config to validate before
// persisting.
func Validate(cfg *Config) error {
	return cfg.validate()
}

// CheckDeprecatedEnergyTopics logs a warning when legacy MQTT energy topics
// are configured but no Home Assistant entity IDs are set. The mqtt.topics
// approach for grid/solar/consumption power is deprecated in favor of direct
// HA sensor entity IDs.
func (c *Config) CheckDeprecatedEnergyTopics(logger *slog.Logger) {
	gridTopic := c.MQTT.Topics["grid_power"]
	if gridTopic != "" && c.Energy.HASS.GridEntityID == "" &&
		c.Energy.HASS.SolarEntityID == "" && c.Energy.HASS.ConsumptionEntityID == "" &&
		c.Energy.HASS.ForecastEntityID == "" {
		logger.Warn("mqtt energy topics are deprecated — configure energy.hass.* entity IDs instead")
	}
}
