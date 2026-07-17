package config

import "strings"

// Default values applied to any setting the config file leaves unset.
const (
	DefaultServerAddress    = ":8080"
	DefaultUIAddress        = ":8081"
	DefaultNATSHost         = "127.0.0.1"
	DefaultNATSPort         = 4222
	DefaultCoTSubjectPrefix = "sao.cot"
)

func applyDefaults(cfg *Config) {
	if strings.TrimSpace(cfg.Server.Address) == "" {
		cfg.Server.Address = DefaultServerAddress
	}
	if strings.TrimSpace(cfg.UI.Address) == "" {
		cfg.UI.Address = DefaultUIAddress
	}
	if strings.TrimSpace(cfg.NATS.Host) == "" {
		cfg.NATS.Host = DefaultNATSHost
	}
	if cfg.NATS.Port == 0 {
		cfg.NATS.Port = DefaultNATSPort
	}

	if cfg.CoT == nil {
		cfg.CoT = &CoTConfig{}
	}
	if strings.TrimSpace(cfg.CoT.SubjectPrefix) == "" {
		cfg.CoT.SubjectPrefix = DefaultCoTSubjectPrefix
	}
	if len(cfg.CoT.Formats) == 0 {
		cfg.CoT.Formats = []string{"xml", "json"}
	}

	if cfg.Plugins == nil {
		cfg.Plugins = &PluginsConfig{}
	}
	if len(cfg.Plugins.Enabled) == 0 {
		cfg.Plugins.Enabled = []string{"cot", "api"}
	}
}
