package mqtt

import (
	"encoding/json"
	"io"
	"log/slog"
	"testing"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"

	"github.com/CTM-Labs/panya-charge-oss/internal/domain/charger"
)

type fakeToken struct{}

func (fakeToken) Wait() bool                     { return true }
func (fakeToken) WaitTimeout(time.Duration) bool { return true }
func (fakeToken) Error() error                   { return nil }
func (fakeToken) Done() <-chan struct{}          { return nil }

// fakeClient captures MQTT publishes made by Publisher.
type fakeClient struct {
	published []fakePublish
}

type fakePublish struct {
	topic    string
	retained bool
	payload  string
}

func (c *fakeClient) IsConnected() bool                    { return true }
func (c *fakeClient) IsConnectionOpen() bool               { return true }
func (c *fakeClient) Connect() mqtt.Token                  { return fakeToken{} }
func (c *fakeClient) Disconnect(uint)                      {}
func (c *fakeClient) AddRoute(string, mqtt.MessageHandler) {}
func (c *fakeClient) Subscribe(string, byte, mqtt.MessageHandler) mqtt.Token {
	return fakeToken{}
}
func (c *fakeClient) SubscribeMultiple(map[string]byte, mqtt.MessageHandler) mqtt.Token {
	return fakeToken{}
}
func (c *fakeClient) Unsubscribe(...string) mqtt.Token { return fakeToken{} }
func (c *fakeClient) OptionsReader() mqtt.ClientOptionsReader {
	panic("not needed in tests")
}
func (c *fakeClient) Publish(topic string, _ byte, retained bool, payload interface{}) mqtt.Token {
	var p string
	switch payload := payload.(type) {
	case string:
		p = payload
	case []byte:
		p = string(payload)
	}
	c.published = append(c.published, fakePublish{topic: topic, retained: retained, payload: p})
	return fakeToken{}
}

func buildTestPayloads(t *testing.T, c charger.Charger) []discoveryPayload {
	t.Helper()
	return buildDiscoveryPayloads(c, "panya", "panya/grid/power", 6, 32, "THB")
}

func TestDiscoveryPayloadCount(t *testing.T) {
	c := charger.Charger{ID: "ABB-001", Vendor: "ABB", Model: "Terra AC"}
	payloads := buildTestPayloads(t, c)

	components := map[string]bool{}
	for _, dp := range payloads {
		components[dp.topic] = true
	}
	if len(components) != 10 {
		t.Errorf("expected 10 unique topics, got %d", len(components))
	}
}

func TestDiscoveryTopics(t *testing.T) {
	c := charger.Charger{ID: "EVSE-01", Vendor: "ABB", Model: "Terra AC"}
	payloads := buildDiscoveryPayloads(c, "panya", "panya/grid/power", 6, 32, "THB")

	expected := []string{
		"homeassistant/sensor/panya-charge-evse-01/status/config",
		"homeassistant/sensor/panya-charge-evse-01/power/config",
		"homeassistant/sensor/panya-charge-evse-01/energy/config",
		"homeassistant/sensor/panya-charge-evse-01/grid_power/config",
		"homeassistant/number/panya-charge-evse-01/current/config",
		"homeassistant/switch/panya-charge-evse-01/charging/config",
		"homeassistant/select/panya-charge-evse-01/charging_mode/config",
	}

	topics := make(map[string]bool)
	for _, dp := range payloads {
		topics[dp.topic] = true
	}
	for _, et := range expected {
		if !topics[et] {
			t.Errorf("missing discovery topic: %s", et)
		}
	}
}

func TestDiscoveryDeviceBlock(t *testing.T) {
	c := charger.Charger{
		ID:              "ABB-001",
		Vendor:          "ABB",
		Model:           "Terra AC W22-G5-R",
		FirmwareVersion: "1.8.32",
	}
	payloads := buildTestPayloads(t, c)

	for _, dp := range payloads {
		var cfg map[string]any
		if err := json.Unmarshal(dp.encode(), &cfg); err != nil {
			t.Fatalf("invalid JSON on %s: %v", dp.topic, err)
		}

		device, ok := cfg["device"].(map[string]any)
		if !ok {
			t.Errorf("missing device block on %s", dp.topic)
			continue
		}
		ids, ok := device["identifiers"].([]any)
		if !ok || len(ids) != 1 {
			t.Errorf("device.identifiers must have exactly 1 entry on %s", dp.topic)
			continue
		}
		if ids[0] != "panya-charge-abb-001" {
			t.Errorf("expected identifier 'panya-charge-abb-001', got '%v' on %s", ids[0], dp.topic)
		}
		if m, _ := device["manufacturer"].(string); m != "ABB" {
			t.Errorf("expected manufacturer 'ABB', got '%s' on %s", m, dp.topic)
		}
		if m, _ := device["model"].(string); m != "Terra AC W22-G5-R" {
			t.Errorf("expected model 'Terra AC W22-G5-R', got '%s' on %s", m, dp.topic)
		}
	}
}

func TestDiscoveryDeviceBlockDefaultVendor(t *testing.T) {
	c := charger.Charger{ID: "X-01", Vendor: "", Model: ""}
	payloads := buildTestPayloads(t, c)

	for _, dp := range payloads {
		var cfg map[string]any
		_ = json.Unmarshal(dp.encode(), &cfg)
		device := cfg["device"].(map[string]any)
		if m, _ := device["manufacturer"].(string); m != "Panya" {
			t.Errorf("expected default manufacturer 'Panya', got '%s' on %s", m, dp.topic)
		}
		if m, _ := device["model"].(string); m != "EV Charger" {
			t.Errorf("expected default model 'EV Charger', got '%s' on %s", m, dp.topic)
		}
	}
}

func TestDiscoveryUniqueIDs(t *testing.T) {
	c := charger.Charger{ID: "ABB-001"}
	payloads := buildTestPayloads(t, c)

	expected := map[string]string{
		"homeassistant/sensor/panya-charge-abb-001/status/config":          "panya-charge-abb-001-status",
		"homeassistant/sensor/panya-charge-abb-001/power/config":           "panya-charge-abb-001-power",
		"homeassistant/sensor/panya-charge-abb-001/energy/config":          "panya-charge-abb-001-energy",
		"homeassistant/sensor/panya-charge-abb-001/charging_energy/config": "panya-charge-abb-001-charging-energy",
		"homeassistant/sensor/panya-charge-abb-001/grid_power/config":      "panya-charge-abb-001-grid-power",
		"homeassistant/number/panya-charge-abb-001/current/config":         "panya-charge-abb-001-current",
		"homeassistant/switch/panya-charge-abb-001/charging/config":        "panya-charge-abb-001-charging",
		"homeassistant/select/panya-charge-abb-001/charging_mode/config":   "panya-charge-abb-001-charging-mode",
		"homeassistant/number/panya-charge-abb-001/solar_threshold/config": "panya-charge-abb-001-solar-threshold",
		"homeassistant/sensor/panya-charge-abb-001/session_savings/config": "panya-charge-abb-001-session-savings",
	}

	for _, dp := range payloads {
		var cfg map[string]any
		_ = json.Unmarshal(dp.encode(), &cfg)
		uid, _ := cfg["unique_id"].(string)
		if expected[dp.topic] == "" {
			t.Errorf("unexpected topic %s", dp.topic)
			continue
		}
		if uid != expected[dp.topic] {
			t.Errorf("on %s: expected unique_id '%s', got '%s'", dp.topic, expected[dp.topic], uid)
		}
	}
}

func TestDiscoverySensorFields(t *testing.T) {
	c := charger.Charger{ID: "ABB-001", Vendor: "ABB", Model: "Terra AC"}
	payloads := buildDiscoveryPayloads(c, "panya", "panya/grid/power", 6, 32, "THB")

	var powerCfg haSensorConfig
	found := false
	for _, dp := range payloads {
		if dp.topic == "homeassistant/sensor/panya-charge-abb-001/power/config" {
			_ = json.Unmarshal(dp.encode(), &powerCfg)
			found = true
			break
		}
	}
	if !found {
		t.Fatal("power sensor config not found")
	}

	if powerCfg.DeviceClass != "power" {
		t.Errorf("expected device_class 'power', got '%s'", powerCfg.DeviceClass)
	}
	if powerCfg.StateClass != "measurement" {
		t.Errorf("expected state_class 'measurement', got '%s'", powerCfg.StateClass)
	}
	if powerCfg.UnitOfMeasurement != "kW" {
		t.Errorf("expected unit 'kW', got '%s'", powerCfg.UnitOfMeasurement)
	}
	if powerCfg.StateTopic != "panya/charge/ABB-001/power" {
		t.Errorf("expected state_topic 'panya/charge/ABB-001/power', got '%s'", powerCfg.StateTopic)
	}
}

func TestDiscoveryEnergyFields(t *testing.T) {
	c := charger.Charger{ID: "ABB-001"}
	payloads := buildDiscoveryPayloads(c, "panya", "panya/grid/power", 6, 32, "THB")

	var energyCfg haSensorConfig
	for _, dp := range payloads {
		if dp.topic == "homeassistant/sensor/panya-charge-abb-001/energy/config" {
			_ = json.Unmarshal(dp.encode(), &energyCfg)
			break
		}
	}

	if energyCfg.DeviceClass != "energy" {
		t.Errorf("expected device_class 'energy', got '%s'", energyCfg.DeviceClass)
	}
	if energyCfg.StateClass != "total_increasing" {
		t.Errorf("expected state_class 'total_increasing', got '%s'", energyCfg.StateClass)
	}
}

func TestDiscoveryNumberFields(t *testing.T) {
	c := charger.Charger{ID: "ABB-001"}
	payloads := buildDiscoveryPayloads(c, "panya", "panya/grid/power", 6, 32, "THB")

	var numCfg haNumberConfig
	for _, dp := range payloads {
		if dp.topic == "homeassistant/number/panya-charge-abb-001/current/config" {
			_ = json.Unmarshal(dp.encode(), &numCfg)
			break
		}
	}

	if numCfg.Min != 6 {
		t.Errorf("expected min 6, got %v", numCfg.Min)
	}
	if numCfg.Max != 32 {
		t.Errorf("expected max 32, got %v", numCfg.Max)
	}
	if numCfg.Step != 1 {
		t.Errorf("expected step 1, got %v", numCfg.Step)
	}
	if numCfg.Mode != "slider" {
		t.Errorf("expected mode 'slider', got '%s'", numCfg.Mode)
	}
	if numCfg.UnitOfMeasurement != "A" {
		t.Errorf("expected unit 'A', got '%s'", numCfg.UnitOfMeasurement)
	}
	if numCfg.CommandTopic != "panya/charge/ABB-001/command/set_amps" {
		t.Errorf("expected command_topic 'panya/charge/ABB-001/command/set_amps', got '%s'", numCfg.CommandTopic)
	}
}

func TestDiscoverySwitchFields(t *testing.T) {
	c := charger.Charger{ID: "ABB-001"}
	payloads := buildDiscoveryPayloads(c, "panya", "panya/grid/power", 6, 32, "THB")

	var swCfg haSwitchConfig
	for _, dp := range payloads {
		if dp.topic == "homeassistant/switch/panya-charge-abb-001/charging/config" {
			_ = json.Unmarshal(dp.encode(), &swCfg)
			break
		}
	}

	if swCfg.PayloadOn != "start" {
		t.Errorf("expected payload_on 'start', got '%s'", swCfg.PayloadOn)
	}
	if swCfg.PayloadOff != "stop" {
		t.Errorf("expected payload_off 'stop', got '%s'", swCfg.PayloadOff)
	}
	if swCfg.StateOn != "1" {
		t.Errorf("expected state_on '1', got '%s'", swCfg.StateOn)
	}
	if swCfg.StateOff != "0" {
		t.Errorf("expected state_off '0', got '%s'", swCfg.StateOff)
	}
	if swCfg.CommandTopic != "panya/charge/ABB-001/command/state" {
		t.Errorf("expected command_topic 'panya/charge/ABB-001/command/state', got '%s'", swCfg.CommandTopic)
	}
}

func TestDiscoveryAvailability(t *testing.T) {
	c := charger.Charger{ID: "ABB-001"}
	payloads := buildDiscoveryPayloads(c, "panya", "panya/grid/power", 6, 32, "THB")

	for _, dp := range payloads {
		var cfg map[string]any
		_ = json.Unmarshal(dp.encode(), &cfg)

		if at, ok := cfg["availability_topic"].(string); !ok || at == "" {
			t.Errorf("missing availability_topic on %s", dp.topic)
			continue
		}
		if at, _ := cfg["availability_topic"].(string); at != "panya/charge/ABB-001/online" {
			t.Errorf("expected availability_topic 'panya/charge/ABB-001/online', got '%s' on %s", at, dp.topic)
		}
		if pa, _ := cfg["payload_available"].(string); pa != "online" {
			t.Errorf("expected payload_available 'online' on %s, got '%s'", dp.topic, pa)
		}
		if pna, _ := cfg["payload_not_available"].(string); pna != "offline" {
			t.Errorf("expected payload_not_available 'offline' on %s, got '%s'", dp.topic, pna)
		}
	}
}

func TestDiscoveryGridPowerTopic(t *testing.T) {
	c := charger.Charger{ID: "ABB-001"}
	payloads := buildDiscoveryPayloads(c, "panya", "custom/grid/topic", 6, 32, "THB")

	var gridCfg haSensorConfig
	for _, dp := range payloads {
		if dp.topic == "homeassistant/sensor/panya-charge-abb-001/grid_power/config" {
			_ = json.Unmarshal(dp.encode(), &gridCfg)
			break
		}
	}
	if gridCfg.StateTopic != "custom/grid/topic" {
		t.Errorf("expected grid state_topic 'custom/grid/topic', got '%s'", gridCfg.StateTopic)
	}
}

func TestPublishDiscovery_PublishesCurrentSolarThreshold(t *testing.T) {
	client := &fakeClient{}
	p := &Publisher{
		client:    client,
		baseTopic: "panya",
		topics:    map[string]string{"grid_power": "grid/power"},
		logger:    slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	p.SetSolarThresholdGetter(func() int { return 500 })

	c := charger.Charger{ID: "EVSE-01", Vendor: "ABB", Model: "Terra AC"}
	p.PublishDiscovery(c, 6, 32)

	wantTopic := "panya/charge/EVSE-01/solar_threshold"
	for _, pub := range client.published {
		if pub.topic == wantTopic {
			if pub.payload != "500" {
				t.Errorf("solar_threshold payload = %q, want %q (configured value, not 0)", pub.payload, "500")
			}
			if !pub.retained {
				t.Errorf("solar_threshold publish is not retained")
			}
			return
		}
	}
	t.Errorf("no publish to %s, got %+v", wantTopic, client.published)
}

func TestPublishSavingsDiscovery_UsesConfiguredCurrency(t *testing.T) {
	client := &fakeClient{}
	p := &Publisher{
		client:    client,
		baseTopic: "panya",
		topics:    map[string]string{"grid_power": "grid/power"},
		logger:    slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	p.SetCurrencyGetter(func() string { return "EUR" })

	c := charger.Charger{ID: "EVSE-01", Vendor: "ABB", Model: "Terra AC"}
	p.PublishDiscovery(c, 6, 32)
	p.PublishGlobalDiscovery()

	wantTopics := map[string]string{
		"homeassistant/sensor/panya-charge-evse-01/session_savings/config": "EUR",
		"homeassistant/sensor/panya-charge/monthly_savings/config":         "EUR",
	}
	for _, pub := range client.published {
		if wantUnit, ok := wantTopics[pub.topic]; ok {
			var cfg haSensorConfig
			if err := json.Unmarshal([]byte(pub.payload), &cfg); err != nil {
				t.Fatalf("decode %s: %v", pub.topic, err)
			}
			if cfg.UnitOfMeasurement != wantUnit {
				t.Errorf("%s unit_of_measurement = %q, want %q", pub.topic, cfg.UnitOfMeasurement, wantUnit)
			}
			delete(wantTopics, pub.topic)
		}
	}
	for topic := range wantTopics {
		t.Errorf("missing discovery publish for %s", topic)
	}
}

func TestSanitizeID(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"ABB-001", "abb-001"},
		{"EVSE_02", "evse-02"},
		{"Charger 3", "charger-3"},
		{"ABB/Terra", "abbterra"},
		{"UPPER", "upper"},
		{"", "unknown"},
		{"123", "123"},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := sanitizeID(tt.input)
			if result != tt.expected {
				t.Errorf("sanitizeID(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestDiscoveryNodeID(t *testing.T) {
	if id := discoveryNodeID("ABB-001"); id != "panya-charge-abb-001" {
		t.Errorf("expected 'panya-charge-abb-001', got '%s'", id)
	}
}

func TestStrOrDefault(t *testing.T) {
	if v := strOrDefault("", "fallback"); v != "fallback" {
		t.Errorf("expected 'fallback', got '%s'", v)
	}
	if v := strOrDefault("value", "fallback"); v != "value" {
		t.Errorf("expected 'value', got '%s'", v)
	}
}

func TestBuildEnergySensorPayloads_None(t *testing.T) {
	device := haDevice{Identifiers: []string{"test"}}
	payloads := buildEnergySensorPayloads(device, "test-node", "avail", "", "")
	if len(payloads) != 0 {
		t.Errorf("expected 0 payloads with empty topics, got %d", len(payloads))
	}
}

func TestBuildEnergySensorPayloads_SolarOnly(t *testing.T) {
	device := haDevice{Identifiers: []string{"test"}}
	payloads := buildEnergySensorPayloads(device, "test-node", "avail", "solar/topic", "")
	if len(payloads) != 1 {
		t.Fatalf("expected 1 payload, got %d", len(payloads))
	}
	var cfg haSensorConfig
	_ = json.Unmarshal(payloads[0].encode(), &cfg)
	if cfg.Name != "Solar Power" {
		t.Errorf("expected name 'Solar Power', got '%s'", cfg.Name)
	}
	if cfg.StateTopic != "solar/topic" {
		t.Errorf("expected state_topic 'solar/topic', got '%s'", cfg.StateTopic)
	}
	if cfg.UniqueID != "test-node-solar_power" {
		t.Errorf("expected unique_id 'test-node-solar_power', got '%s'", cfg.UniqueID)
	}
	if cfg.DeviceClass != "power" || cfg.StateClass != "measurement" || cfg.UnitOfMeasurement != "W" {
		t.Errorf("unexpected device/state/unit: %s/%s/%s", cfg.DeviceClass, cfg.StateClass, cfg.UnitOfMeasurement)
	}
}

func TestBuildEnergySensorPayloads_ConsumptionOnly(t *testing.T) {
	device := haDevice{Identifiers: []string{"test"}}
	payloads := buildEnergySensorPayloads(device, "test-node", "avail", "", "consumption/topic")
	if len(payloads) != 1 {
		t.Fatalf("expected 1 payload, got %d", len(payloads))
	}
	var cfg haSensorConfig
	_ = json.Unmarshal(payloads[0].encode(), &cfg)
	if cfg.Name != "Home Consumption" {
		t.Errorf("expected name 'Home Consumption', got '%s'", cfg.Name)
	}
	if cfg.StateTopic != "consumption/topic" {
		t.Errorf("expected state_topic 'consumption/topic', got '%s'", cfg.StateTopic)
	}
}

func TestBuildEnergySensorPayloads_Both(t *testing.T) {
	device := haDevice{Identifiers: []string{"test"}}
	payloads := buildEnergySensorPayloads(device, "test-node", "avail", "solar/topic", "consumption/topic")
	if len(payloads) != 2 {
		t.Fatalf("expected 2 payloads, got %d", len(payloads))
	}
}
