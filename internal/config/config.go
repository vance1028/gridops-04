package config

import (
	"encoding/json"
	"os"
	"strconv"
)

// Config holds all runtime configuration.
type Config struct {
	Server   ServerConfig   `json:"server"`
	Dispatch DispatchConfig `json:"dispatch"`
	Store    StoreConfig    `json:"store"`
}

// ServerConfig holds HTTP server settings.
type ServerConfig struct {
	Port int `json:"port"`
}

// DispatchConfig holds escalation and load-switch timeout settings.
type DispatchConfig struct {
	EscalationTimeoutMinutes int `json:"escalation_timeout_minutes"`
	LoadSwitchTimeoutMinutes int `json:"load_switch_timeout_minutes"`
	CheckIntervalSeconds     int `json:"check_interval_seconds"`
}

// StoreConfig holds persistence settings.
type StoreConfig struct {
	Path string `json:"path"`
}

// Default returns a Config populated with production-safe defaults.
func Default() *Config {
	return &Config{
		Server: ServerConfig{Port: 53702},
		Dispatch: DispatchConfig{
			EscalationTimeoutMinutes: 30,
			LoadSwitchTimeoutMinutes: 15,
			CheckIntervalSeconds:     10,
		},
		Store: StoreConfig{Path: "/tmp/gridops-state.json"},
	}
}

// Load reads configuration from a JSON file (if it exists) and applies
// environment-variable overrides. Missing files yield defaults.
func Load(path string) (*Config, error) {
	cfg := Default()
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		if err == nil {
			if err := json.Unmarshal(data, cfg); err != nil {
				return nil, err
			}
		}
	}
	applyEnv(cfg)
	return cfg, nil
}

// applyEnv overrides config fields from environment variables.
func applyEnv(cfg *Config) {
	if v := os.Getenv("GRIDOPS_PORT"); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			cfg.Server.Port = p
		}
	}
	if v := os.Getenv("GRIDOPS_STORE_PATH"); v != "" {
		cfg.Store.Path = v
	}
	if v := os.Getenv("GRIDOPS_ESCALATION_TIMEOUT_MIN"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.Dispatch.EscalationTimeoutMinutes = n
		}
	}
	if v := os.Getenv("GRIDOPS_LOADSWITCH_TIMEOUT_MIN"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.Dispatch.LoadSwitchTimeoutMinutes = n
		}
	}
	if v := os.Getenv("GRIDOPS_CHECK_INTERVAL_SEC"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.Dispatch.CheckIntervalSeconds = n
		}
	}
}
