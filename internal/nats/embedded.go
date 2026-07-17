// Package nats runs the embedded NATS server that acts as SAO's internal
// message bus. Plugins connect to it like ordinary NATS clients.
package nats

import (
	"context"
	"fmt"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	natsclient "github.com/nats-io/nats.go"
	"github.com/rangertaha/sao/internal/config"
)

// ReadyTimeout bounds how long Start waits for the embedded server to
// accept connections. Variable so tests can shorten the failure path.
var ReadyTimeout = 5 * time.Second

// newServer is a seam for tests to inject server construction failures.
var newServer = server.NewServer

// Embedded wraps an in-process NATS server.
type Embedded struct {
	server *server.Server
}

// Start boots an embedded NATS server. The caller owns teardown and must
// call Shutdown when done — deliberately NOT bound to a context, so the bus
// outlives plugin drain on graceful shutdown (plugins stop first, bus last).
func Start(cfg config.NATSConfig) (*Embedded, error) {
	opts := &server.Options{
		Host:   cfg.Host,
		Port:   cfg.Port,
		NoSigs: true,
	}

	ns, err := newServer(opts)
	if err != nil {
		return nil, fmt.Errorf("create nats server: %w", err)
	}

	go ns.Start()
	if !ns.ReadyForConnections(ReadyTimeout) {
		ns.Shutdown() // release the port and the Start goroutine
		return nil, fmt.Errorf("nats server not ready on %s", ns.ClientURL())
	}

	return &Embedded{server: ns}, nil
}

// URL returns the client URL for this embedded NATS server.
func (e *Embedded) URL() string {
	if e == nil || e.server == nil {
		return ""
	}
	return e.server.ClientURL()
}

// Connect opens a client connection to the embedded bus.
func (e *Embedded) Connect() (*natsclient.Conn, error) {
	url := e.URL()
	if url == "" {
		// Never fall through to the nats.go default URL: that could silently
		// connect to an unrelated server on localhost:4222.
		return nil, fmt.Errorf("embedded nats server is not running")
	}

	nc, err := natsclient.Connect(url, natsclient.Name("sao-host"))
	if err != nil {
		return nil, fmt.Errorf("connect to embedded nats: %w", err)
	}
	return nc, nil
}

// Shutdown gracefully terminates embedded NATS.
func (e *Embedded) Shutdown(ctx context.Context) error {
	if e == nil || e.server == nil {
		return nil
	}

	e.server.Shutdown()

	done := make(chan struct{})
	go func() {
		e.server.WaitForShutdown()
		close(done)
	}()

	return awaitDone(ctx, done)
}

// awaitDone waits for done to close or ctx to end, whichever comes first.
func awaitDone(ctx context.Context, done <-chan struct{}) error {
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
