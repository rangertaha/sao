package config

import "github.com/rangertaha/sao/internal/cot"

// DefaultPath is the expected SAO config path on Linux systems.
const DefaultPath = "/etc/sao/config.hcl"

// Config is the root SAO configuration.
type Config struct {
	Server  ServerConfig   `hcl:"server,block"`
	UI      UIConfig       `hcl:"ui,block"`
	NATS    NATSConfig     `hcl:"nats,block"`
	CoT     *CoTConfig     `hcl:"cot,block"`
	Plugins *PluginsConfig `hcl:"plugins,block"`
}

// ServerConfig controls the API gateway plugin.
type ServerConfig struct {
	Address string `hcl:"address,optional"`
}

// UIConfig controls the embedded UI HTTP service.
type UIConfig struct {
	Address string `hcl:"address,optional"`
}

// NATSConfig controls embedded NATS startup.
type NATSConfig struct {
	Host string `hcl:"host,optional"`
	Port int    `hcl:"port,optional"`
}

// CoTConfig controls the CoT routing plugin.
type CoTConfig struct {
	// SubjectPrefix roots all CoT bus subjects, e.g. "sao.cot" yields
	// "sao.cot.ingest" and "sao.cot.events.<format>".
	SubjectPrefix string `hcl:"subject_prefix,optional"`
	// Formats lists the encodings fanned out on the bus: xml, json.
	Formats []string `hcl:"formats,optional"`
}

// PluginsConfig selects which plugins the server runs, in start order.
type PluginsConfig struct {
	Enabled []string `hcl:"enabled,optional"`
}

// ParsedFormats converts the configured format names to cot.Format values,
// skipping any invalid names (validate rejects them at load time).
func (c *CoTConfig) ParsedFormats() []cot.Format {
	out := make([]cot.Format, 0, len(c.Formats))
	for _, name := range c.Formats {
		format, err := cot.ParseFormat(name)
		if err != nil {
			continue
		}
		out = append(out, format)
	}
	return out
}
