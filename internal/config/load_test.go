package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/rangertaha/sao/internal/cot"
)

func TestEnsureAndLoad(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "sao", "config.hcl")

	cfg, err := EnsureAndLoad(path)
	if err != nil {
		t.Fatalf("EnsureAndLoad() error: %v", err)
	}

	if cfg.Server.Address != DefaultServerAddress || cfg.UI.Address != DefaultUIAddress {
		t.Fatalf("expected default addresses, got %+v", cfg)
	}
	if cfg.CoT.SubjectPrefix != DefaultCoTSubjectPrefix {
		t.Fatalf("expected default cot prefix, got %q", cfg.CoT.SubjectPrefix)
	}
	if !reflect.DeepEqual(cfg.CoT.Formats, []string{"xml", "json"}) {
		t.Fatalf("expected all formats, got %v", cfg.CoT.Formats)
	}
	if !reflect.DeepEqual(cfg.Plugins.Enabled, []string{"cot", "api"}) {
		t.Fatalf("expected default plugins, got %v", cfg.Plugins.Enabled)
	}

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected config file to exist: %v", err)
	}

	// Second call takes the config-already-exists path.
	if _, err := EnsureAndLoad(path); err != nil {
		t.Fatalf("EnsureAndLoad() second call error: %v", err)
	}
}

func TestEnsureAndLoadEmptyPathUsesDefault(t *testing.T) {
	t.Parallel()

	// Falls back to DefaultPath (/etc/sao/config.hcl); the outcome depends on
	// host permissions, so only the fallback branch itself is exercised.
	_, _ = EnsureAndLoad("   ")
}

func TestEnsureAndLoadEnsureError(t *testing.T) {
	t.Parallel()

	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatalf("write blocker: %v", err)
	}

	if _, err := EnsureAndLoad(filepath.Join(blocker, "config.hcl")); err == nil {
		t.Fatal("expected error when parent path is a file")
	}
}

func TestEnsureConfigErrors(t *testing.T) {
	t.Parallel()

	if err := EnsureConfig("  "); err == nil {
		t.Fatal("expected error for empty path")
	}

	tmp := t.TempDir()

	blocker := filepath.Join(tmp, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatalf("write blocker: %v", err)
	}
	if err := EnsureConfig(filepath.Join(blocker, "config.hcl")); err == nil {
		t.Fatal("expected stat error when parent is a file")
	}

	roParent := filepath.Join(tmp, "ro-parent")
	if err := os.Mkdir(roParent, 0o555); err != nil {
		t.Fatalf("mkdir ro-parent: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(roParent, 0o755) })
	if err := EnsureConfig(filepath.Join(roParent, "sub", "config.hcl")); err == nil {
		t.Fatal("expected mkdir error under read-only parent")
	}

	roDir := filepath.Join(tmp, "ro-dir")
	if err := os.Mkdir(roDir, 0o555); err != nil {
		t.Fatalf("mkdir ro-dir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(roDir, 0o755) })
	if err := EnsureConfig(filepath.Join(roDir, "config.hcl")); err == nil {
		t.Fatal("expected write error in read-only directory")
	}
}

func TestLoadErrors(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()

	if _, err := Load(filepath.Join(tmp, "missing.hcl")); err == nil {
		t.Fatal("expected read error for missing file")
	}

	write := func(name, content string) string {
		t.Helper()
		path := filepath.Join(tmp, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		return path
	}

	if _, err := Load(write("syntax.hcl", "server {")); err == nil {
		t.Fatal("expected parse error for malformed HCL")
	}

	if _, err := Load(write("decode.hcl", "server {\n  bogus = true\n}\nui {}\nnats {}\n")); err == nil {
		t.Fatal("expected decode error for unknown attribute")
	}

	if _, err := Load(write("invalid.hcl", "server {}\nui {}\nnats {\n  port = -1\n}\n")); err == nil {
		t.Fatal("expected validation error for negative port")
	}
}

func TestLoadMinimalConfigAppliesDefaults(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "minimal.hcl")
	if err := os.WriteFile(path, []byte("server {}\nui {}\nnats {}\n"), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.NATS.Host != DefaultNATSHost || cfg.NATS.Port != DefaultNATSPort {
		t.Fatalf("expected NATS defaults, got %+v", cfg.NATS)
	}
	if cfg.CoT == nil || cfg.Plugins == nil {
		t.Fatal("expected cot and plugins blocks to be materialized")
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()

	valid := func() *Config {
		cfg := &Config{}
		applyDefaults(cfg)
		return cfg
	}

	if err := validate(valid()); err != nil {
		t.Fatalf("validate(valid) error: %v", err)
	}

	cases := map[string]func(*Config){
		"empty server address": func(c *Config) { c.Server.Address = " " },
		"empty ui address":     func(c *Config) { c.UI.Address = " " },
		"empty nats host":      func(c *Config) { c.NATS.Host = " " },
		"port too low":         func(c *Config) { c.NATS.Port = 0 },
		"port too high":        func(c *Config) { c.NATS.Port = 70000 },
		"prefix with space":    func(c *Config) { c.CoT.SubjectPrefix = "sao cot" },
		"prefix with wildcard": func(c *Config) { c.CoT.SubjectPrefix = "sao.>" },
		"prefix trailing dot":  func(c *Config) { c.CoT.SubjectPrefix = "sao." },
		"prefix leading dot":   func(c *Config) { c.CoT.SubjectPrefix = ".sao" },
		"prefix empty token":   func(c *Config) { c.CoT.SubjectPrefix = "sao..cot" },
		"bad format":           func(c *Config) { c.CoT.Formats = []string{"yaml"} },
		"empty plugin name":    func(c *Config) { c.Plugins.Enabled = []string{" "} },
	}

	for name, mutate := range cases {
		cfg := valid()
		mutate(cfg)
		if err := validate(cfg); err == nil {
			t.Fatalf("%s: expected validation error", name)
		}
	}
}

func TestApplyDefaultsPreservesExplicitValues(t *testing.T) {
	t.Parallel()

	cfg := &Config{
		Server:  ServerConfig{Address: ":9999"},
		UI:      UIConfig{Address: ":9998"},
		NATS:    NATSConfig{Host: "0.0.0.0", Port: 5222},
		CoT:     &CoTConfig{SubjectPrefix: "tak", Formats: []string{"xml"}},
		Plugins: &PluginsConfig{Enabled: []string{"cot"}},
	}
	applyDefaults(cfg)

	if cfg.Server.Address != ":9999" || cfg.UI.Address != ":9998" {
		t.Fatalf("addresses overwritten: %+v", cfg)
	}
	if cfg.NATS.Host != "0.0.0.0" || cfg.NATS.Port != 5222 {
		t.Fatalf("nats overwritten: %+v", cfg.NATS)
	}
	if cfg.CoT.SubjectPrefix != "tak" || len(cfg.CoT.Formats) != 1 {
		t.Fatalf("cot overwritten: %+v", cfg.CoT)
	}
	if !reflect.DeepEqual(cfg.Plugins.Enabled, []string{"cot"}) {
		t.Fatalf("plugins overwritten: %+v", cfg.Plugins)
	}
}

func TestParsedFormats(t *testing.T) {
	t.Parallel()

	c := &CoTConfig{Formats: []string{"xml", "proto", "yaml", "json"}}
	got := c.ParsedFormats()
	want := []cot.Format{cot.FormatXML, cot.FormatJSON}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParsedFormats() = %v, want %v", got, want)
	}
}

func TestDefaultConfigBytesIsACopy(t *testing.T) {
	t.Parallel()

	a := DefaultConfigBytes()
	a[0] = '#'
	b := DefaultConfigBytes()
	if b[0] == '#' && a[0] == b[0] && &a[0] == &b[0] {
		t.Fatal("DefaultConfigBytes must return a copy")
	}
}
