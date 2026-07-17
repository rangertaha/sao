package cli

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rangertaha/sao/internal/config"
	embeddednats "github.com/rangertaha/sao/internal/nats"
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

func writeConfig(t *testing.T, natsPort, apiPort int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.hcl")
	content := fmt.Sprintf(`server {
  address = "127.0.0.1:%d"
}

ui {
  address = "127.0.0.1:0"
}

nats {
  host = "127.0.0.1"
  port = %d
}
`, apiPort, natsPort)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func TestNewAppHelp(t *testing.T) {
	t.Parallel()

	app := NewApp()
	if app.Name != "sao" || len(app.Commands) != 2 {
		t.Fatalf("unexpected app structure: %s with %d commands", app.Name, len(app.Commands))
	}
	if err := app.Run(context.Background(), []string{"sao", "--help"}); err != nil {
		t.Fatalf("help error: %v", err)
	}
}

func TestResolveConfigPath(t *testing.T) {
	cases := []struct {
		name string
		flag string
		env  string
		want string
	}{
		{"default flag no env", config.DefaultPath, "", config.DefaultPath},
		{"default flag with env", config.DefaultPath, "/tmp/env.hcl", "/tmp/env.hcl"},
		{"empty flag with env", "", "/tmp/env.hcl", "/tmp/env.hcl"},
		{"custom flag beats env", "/tmp/flag.hcl", "/tmp/env.hcl", "/tmp/flag.hcl"},
		{"custom flag no env", "/tmp/flag.hcl", "", "/tmp/flag.hcl"},
		{"all empty", "", "", config.DefaultPath},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("SAO_CONFIG", tc.env)
			if got := resolveConfigPath(tc.flag); got != tc.want {
				t.Fatalf("resolveConfigPath(%q) = %q, want %q", tc.flag, got, tc.want)
			}
		})
	}
}

// runApp runs the CLI in the background and returns a cancel + wait pair.
func runApp(t *testing.T, args ...string) (context.CancelFunc, chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() { errCh <- NewApp().Run(ctx, args) }()
	return cancel, errCh
}

func waitHTTP(t *testing.T, url string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get(url)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("endpoint %s never became healthy", url)
}

func TestServerCommand(t *testing.T) {
	apiPort := freePort(t)
	path := writeConfig(t, freePort(t), apiPort)
	t.Setenv("SAO_CONFIG", "")

	cancel, errCh := runApp(t, "sao", "server", "--config", path)
	waitHTTP(t, fmt.Sprintf("http://127.0.0.1:%d/v1/health", apiPort))
	waitHTTP(t, fmt.Sprintf("http://127.0.0.1:%d/v1/ready", apiPort))
	cancel()

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("server run error: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("server did not shut down")
	}
}

func TestServerCommandConfigError(t *testing.T) {
	t.Setenv("SAO_CONFIG", "")
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatalf("write blocker: %v", err)
	}

	err := NewApp().Run(context.Background(), []string{"sao", "server", "--config", filepath.Join(blocker, "config.hcl")})
	if err == nil || !strings.Contains(err.Error(), "load config") {
		t.Fatalf("expected config error, got %v", err)
	}
}

func TestServerCommandNATSError(t *testing.T) {
	t.Setenv("SAO_CONFIG", "")
	oldTimeout := embeddednats.ReadyTimeout
	embeddednats.ReadyTimeout = 200 * time.Millisecond
	t.Cleanup(func() { embeddednats.ReadyTimeout = oldTimeout })

	path := filepath.Join(t.TempDir(), "config.hcl")
	content := fmt.Sprintf(`server {
  address = "127.0.0.1:0"
}

ui {}

nats {
  host = "invalid.host.name.sao.test"
  port = %d
}
`, freePort(t))
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	err := NewApp().Run(context.Background(), []string{"sao", "server", "--config", path})
	if err == nil || !strings.Contains(err.Error(), "start embedded nats") {
		t.Fatalf("expected nats error, got %v", err)
	}
}

func TestServerCommandRunError(t *testing.T) {
	t.Setenv("SAO_CONFIG", "")

	// Occupy the API port so the api plugin fails to start.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	defer func() { _ = listener.Close() }()
	apiPort := listener.Addr().(*net.TCPAddr).Port

	path := writeConfig(t, freePort(t), apiPort)
	err = NewApp().Run(context.Background(), []string{"sao", "server", "--config", path})
	if err == nil || !strings.Contains(err.Error(), "run toc server") {
		t.Fatalf("expected run error, got %v", err)
	}
}

func TestUICommand(t *testing.T) {
	uiPort := freePort(t)
	path := filepath.Join(t.TempDir(), "config.hcl")
	content := fmt.Sprintf(`server {}

ui {
  address = "127.0.0.1:%d"
}

nats {}
`, uiPort)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	t.Setenv("SAO_CONFIG", "")

	// Config-supplied address (no --addr override).
	cancel, errCh := runApp(t, "sao", "ui", "--config", path)
	waitUI(t, fmt.Sprintf("http://127.0.0.1:%d/", uiPort))
	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("ui run error: %v", err)
	}

	// Flag override address.
	overridePort := freePort(t)
	cancel, errCh = runApp(t, "sao", "ui", "--config", path, "--addr", fmt.Sprintf("127.0.0.1:%d", overridePort))
	waitUI(t, fmt.Sprintf("http://127.0.0.1:%d/", overridePort))
	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("ui override run error: %v", err)
	}
}

func waitUI(t *testing.T, url string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get(url)
		if err == nil {
			_ = resp.Body.Close()
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("ui %s never came up", url)
}

func TestUICommandConfigError(t *testing.T) {
	t.Setenv("SAO_CONFIG", "")
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatalf("write blocker: %v", err)
	}

	err := NewApp().Run(context.Background(), []string{"sao", "ui", "--config", filepath.Join(blocker, "config.hcl")})
	if err == nil || !strings.Contains(err.Error(), "load config") {
		t.Fatalf("expected config error, got %v", err)
	}
}

func TestUICommandServeError(t *testing.T) {
	t.Setenv("SAO_CONFIG", "")

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	defer func() { _ = listener.Close() }()

	path := writeConfig(t, freePort(t), freePort(t))
	err = NewApp().Run(context.Background(), []string{"sao", "ui", "--config", path, "--addr", listener.Addr().String()})
	if err == nil || !strings.Contains(err.Error(), "serve embedded ui") {
		t.Fatalf("expected serve error, got %v", err)
	}
}
