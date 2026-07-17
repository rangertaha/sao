package nats

import (
	"context"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/rangertaha/sao/internal/config"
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

func startEmbedded(t *testing.T) *Embedded {
	t.Helper()
	runtime, err := Start(config.NATSConfig{Host: "127.0.0.1", Port: freePort(t)})
	if err != nil {
		t.Fatalf("Start() error: %v", err)
	}
	t.Cleanup(func() { _ = runtime.Shutdown(context.Background()) })
	return runtime
}

func TestStartConnectShutdown(t *testing.T) {
	t.Parallel()

	runtime := startEmbedded(t)
	if runtime.URL() == "" {
		t.Fatal("expected non-empty client URL")
	}

	nc, err := runtime.Connect()
	if err != nil {
		t.Fatalf("Connect() error: %v", err)
	}
	if !nc.IsConnected() {
		t.Fatal("expected connected client")
	}
	nc.Close()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	if err := runtime.Shutdown(shutdownCtx); err != nil {
		t.Fatalf("Shutdown() error: %v", err)
	}
}

func TestShutdownStopsServer(t *testing.T) {
	t.Parallel()

	runtime := startEmbedded(t)
	if err := runtime.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() error: %v", err)
	}
	if runtime.server.Running() {
		t.Fatal("server still running after Shutdown")
	}
}

func TestConnectErrorAfterShutdown(t *testing.T) {
	t.Parallel()

	runtime := startEmbedded(t)
	if err := runtime.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() error: %v", err)
	}

	if _, err := runtime.Connect(); err == nil {
		t.Fatal("expected connect error after shutdown")
	}
}

func TestStartNotReady(t *testing.T) {
	oldTimeout := ReadyTimeout
	ReadyTimeout = 200 * time.Millisecond
	t.Cleanup(func() { ReadyTimeout = oldTimeout })

	_, err := Start(config.NATSConfig{
		Host: "invalid.host.name.sao.test",
		Port: freePort(t),
	})
	if err == nil {
		t.Fatal("expected error for unresolvable host")
	}
}

func TestStartServerCreationError(t *testing.T) {
	oldNewServer := newServer
	newServer = func(*server.Options) (*server.Server, error) {
		return nil, fmt.Errorf("boom")
	}
	t.Cleanup(func() { newServer = oldNewServer })

	if _, err := Start(config.NATSConfig{Host: "127.0.0.1", Port: 1}); err == nil {
		t.Fatal("expected server creation error")
	}
}

func TestNilReceivers(t *testing.T) {
	t.Parallel()

	var runtime *Embedded
	if runtime.URL() != "" {
		t.Fatal("expected empty URL on nil receiver")
	}
	if err := runtime.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() on nil receiver error: %v", err)
	}
	if (&Embedded{}).URL() != "" {
		t.Fatal("expected empty URL on empty struct")
	}
	if _, err := (&Embedded{}).Connect(); err == nil {
		t.Fatal("expected Connect() error on unstarted runtime")
	}
}

func TestAwaitDone(t *testing.T) {
	t.Parallel()

	closed := make(chan struct{})
	close(closed)
	if err := awaitDone(context.Background(), closed); err != nil {
		t.Fatalf("awaitDone(closed) error: %v", err)
	}

	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := awaitDone(canceled, make(chan struct{})); err == nil {
		t.Fatal("expected context error")
	}
}
