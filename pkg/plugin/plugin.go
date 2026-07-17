// Package plugin defines the SAO plugin SDK.
//
// SAO is composed of plugins wired together over an embedded NATS bus.
// A plugin is a self-contained service (typically a NATS micro service)
// with a managed lifecycle. Conceptually a plugin is just another client
// of the CoT router: it publishes events to the ingest subject and
// subscribes to the per-format event subjects, exactly like an external
// client would. That keeps the router unaware of what extends it —
// video streaming, image upload, or AI agent services all attach the
// same way.
//
// Built-in plugins live in internal/plugins; external code can implement
// Plugin and register it on a Registry to extend a SAO host.
package plugin

import (
	"context"
	"log/slog"

	"github.com/nats-io/nats.go"
)

// Info describes a plugin for discovery, logging, and UIs.
type Info struct {
	Name        string
	Version     string
	Description string
}

// Env carries the shared runtime handed to every plugin.
type Env struct {
	// Conn is the connection to the SAO NATS bus shared by all plugins.
	Conn *nats.Conn
	// Logger is the host logger; plugins should log through it.
	Logger *slog.Logger
}

// Plugin is a unit of SAO functionality with a managed lifecycle.
//
// Start must be non-blocking: register subscriptions, micro service
// endpoints, or listeners, then return. Stop must release everything
// Start acquired and is called at most once, after Start succeeded.
type Plugin interface {
	Info() Info
	Start(ctx context.Context, env Env) error
	Stop(ctx context.Context) error
}
