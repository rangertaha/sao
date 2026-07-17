package toc

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/rangertaha/sao/internal/config"
	embeddednats "github.com/rangertaha/sao/internal/nats"
	"github.com/rangertaha/sao/pkg/plugin"
)

func freePort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	defer func() { _ = listener.Close() }()
	return listener.Addr().(*net.TCPAddr).Port
}

func testConfig(t *testing.T) *config.Config {
	t.Helper()
	return &config.Config{
		Server:  config.ServerConfig{Address: "127.0.0.1:0"},
		UI:      config.UIConfig{Address: "127.0.0.1:0"},
		NATS:    config.NATSConfig{Host: "127.0.0.1", Port: freePort(t)},
		CoT:     &config.CoTConfig{SubjectPrefix: "sao.cot", Formats: []string{"xml", "json"}},
		Plugins: &config.PluginsConfig{Enabled: []string{"cot", "api"}},
	}
}

func startBus(t *testing.T, cfg *config.Config) *embeddednats.Embedded {
	t.Helper()
	runtime, err := embeddednats.Start(cfg.NATS)
	if err != nil {
		t.Fatalf("start embedded nats: %v", err)
	}
	t.Cleanup(func() { _ = runtime.Shutdown(context.Background()) })
	return runtime
}

// recordingPlugin tracks lifecycle calls and can fail on demand.
type recordingPlugin struct {
	name     string
	startErr error
	stopErr  error
	started  bool
	stopped  bool
}

func (p *recordingPlugin) Info() plugin.Info { return plugin.Info{Name: p.name, Version: "0.0.1"} }

func (p *recordingPlugin) Start(context.Context, plugin.Env) error {
	p.started = true
	return p.startErr
}

func (p *recordingPlugin) Stop(context.Context) error {
	p.stopped = true
	return p.stopErr
}

func runServer(t *testing.T, server *Server, cancelAfter time.Duration) error {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() { errCh <- server.Run(ctx) }()

	time.Sleep(cancelAfter)
	cancel()

	select {
	case err := <-errCh:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("Run() did not return after cancellation")
		return nil
	}
}

func TestRunStartsBuiltinsAndCustomPlugin(t *testing.T) {
	t.Parallel()

	cfg := testConfig(t)
	cfg.Plugins.Enabled = []string{"cot", "api", "custom"}
	bus := startBus(t, cfg)

	server := NewServer(cfg, bus)
	custom := &recordingPlugin{name: "custom"}
	if err := server.Registry().Register("custom", func() plugin.Plugin { return custom }); err != nil {
		t.Fatalf("register custom plugin: %v", err)
	}

	if err := runServer(t, server, 300*time.Millisecond); err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	if !custom.started || !custom.stopped {
		t.Fatalf("custom plugin lifecycle incomplete: %+v", custom)
	}
}

func TestRunUnknownPlugin(t *testing.T) {
	t.Parallel()

	cfg := testConfig(t)
	cfg.Plugins.Enabled = []string{"cot", "nope"}
	bus := startBus(t, cfg)

	err := NewServer(cfg, bus).Run(context.Background())
	if err == nil || !contains(err.Error(), "unknown plugin") {
		t.Fatalf("expected unknown plugin error, got %v", err)
	}
}

func TestRunPluginStartError(t *testing.T) {
	t.Parallel()

	cfg := testConfig(t)
	cfg.Plugins.Enabled = []string{"good", "bad"}
	bus := startBus(t, cfg)

	server := NewServer(cfg, bus)
	good := &recordingPlugin{name: "good"}
	bad := &recordingPlugin{name: "bad", startErr: errors.New("boom")}
	_ = server.Registry().Register("good", func() plugin.Plugin { return good })
	_ = server.Registry().Register("bad", func() plugin.Plugin { return bad })

	err := server.Run(context.Background())
	if err == nil || !contains(err.Error(), "start plugin bad") {
		t.Fatalf("expected start error, got %v", err)
	}
	if !good.stopped {
		t.Fatal("expected already-started plugin to be stopped on failure")
	}
}

func TestRunStopError(t *testing.T) {
	t.Parallel()

	cfg := testConfig(t)
	cfg.Plugins.Enabled = []string{"flaky"}
	bus := startBus(t, cfg)

	server := NewServer(cfg, bus)
	flaky := &recordingPlugin{name: "flaky", stopErr: errors.New("stop failed")}
	_ = server.Registry().Register("flaky", func() plugin.Plugin { return flaky })

	err := runServer(t, server, 100*time.Millisecond)
	if err == nil || !contains(err.Error(), "stop plugin flaky") {
		t.Fatalf("expected stop error, got %v", err)
	}
}

func TestRunConnectError(t *testing.T) {
	t.Parallel()

	cfg := testConfig(t)
	bus := startBus(t, cfg)
	if err := bus.Shutdown(context.Background()); err != nil {
		t.Fatalf("shutdown: %v", err)
	}

	err := NewServer(cfg, bus).Run(context.Background())
	if err == nil || !contains(err.Error(), "connect to nats") {
		t.Fatalf("expected connect error, got %v", err)
	}
}

func contains(s, substr string) bool {
	return strings.Contains(s, substr)
}
