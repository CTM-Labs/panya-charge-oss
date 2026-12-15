package csmsfactory

import (
	"fmt"

	"github.com/CTM-Labs/panya-charge-oss/internal/config"
	internalcsms "github.com/CTM-Labs/panya-charge-oss/internal/csms"
	"github.com/CTM-Labs/panya-charge-oss/pkg/csms"
)

type Config struct {
	Server   ServerConfig
	MQTT     MQTTConfig
	Charging config.ChargingConfig
	Energy   config.EnergyConfig
	Tariff   config.TariffConfig
}

type ServerConfig struct {
	OCPPPort  int
	OCPPPath  string
	LogLevel  string
	LogFormat string
}

type MQTTConfig struct {
	Broker                 string
	ClientID               string
	Username               string
	Password               string
	BaseTopic              string
	Topics                 map[string]string
	DisconnectThresholdSec int
}

func New(cfg Config) (csms.Facade, error) {
	if cfg.Charging.MinAmps != 0 && cfg.Charging.MinAmps < 6 {
		return nil, fmt.Errorf("charging.min_amps must be >= 6, got %d", cfg.Charging.MinAmps)
	}
	if cfg.Charging.MaxAmps > 32 {
		return nil, fmt.Errorf("charging.max_amps must be <= 32, got %d", cfg.Charging.MaxAmps)
	}

	ocppPort := cfg.Server.OCPPPort
	if ocppPort == 0 {
		ocppPort = 8887
	}
	ocppPath := cfg.Server.OCPPPath
	if ocppPath == "" {
		ocppPath = "/{ws}"
	}
	logLevel := cfg.Server.LogLevel
	if logLevel == "" {
		logLevel = "info"
	}
	broker := cfg.MQTT.Broker
	if broker == "" {
		broker = "tcp://localhost:1883"
	}
	baseTopic := cfg.MQTT.BaseTopic
	if baseTopic == "" {
		baseTopic = "panya"
	}
	disconnectSec := cfg.MQTT.DisconnectThresholdSec
	if disconnectSec == 0 {
		disconnectSec = 60
	}
	charging := cfg.Charging
	if charging.MinAmps == 0 {
		charging.MinAmps = 6
	}
	if charging.MaxAmps == 0 {
		charging.MaxAmps = 32
	}

	internalCfg := config.Config{
		Server: config.ServerConfig{
			OCPPPort:  ocppPort,
			OCPPPath:  ocppPath,
			LogLevel:  logLevel,
			LogFormat: cfg.Server.LogFormat,
		},
		MQTT: config.MQTTConfig{
			Broker:                 broker,
			ClientID:               cfg.MQTT.ClientID,
			Username:               cfg.MQTT.Username,
			Password:               cfg.MQTT.Password,
			BaseTopic:              baseTopic,
			Topics:                 cfg.MQTT.Topics,
			DisconnectThresholdSec: disconnectSec,
		},
		Charging: charging,
		Energy:   cfg.Energy,
		Tariff:   cfg.Tariff,
	}

	return internalcsms.New(internalCfg)
}
