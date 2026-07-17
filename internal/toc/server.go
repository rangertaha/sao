// Package toc hosts the SAO plugin runtime: it connects the embedded NATS
// bus and manages the lifecycle of every enabled plugin.
package toc

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/rangertaha/sao/internal/config"
	embeddednats "github.com/rangertaha/sao/internal/nats"
	"github.com/rangertaha/sao/internal/plugins/apisvc"
	"github.com/rangertaha/sao/internal/plugins/cotsvc"
	"github.com/rangertaha/sao/pkg/plugin"
)

const stopTimeout = 5 * time.Second

// Server orchestrates SAO plugins on top of the embedded NATS bus.
type Server struct {
	cfg      *config.Config
	nats     *embeddednats.Embedded
	registry *plugin.Registry
	logger   *slog.Logger
}

// NewServer creates a plugin host with the built-in plugins registered.
func NewServer(cfg *config.Config, natsRuntime *embeddednats.Embedded) *Server {
	registry := plugin.NewRegistry()

	// Built-in registrations cannot collide, so errors are impossible here;
	// pkg/plugin tests cover the failure modes.
	_ = registry.Register(cotsvc.Name, func() plugin.Plugin {
		return cotsvc.New(cfg.CoT.SubjectPrefix, cfg.CoT.ParsedFormats())
	})
	_ = registry.Register(apisvc.Name, func() plugin.Plugin {
		return apisvc.New(cfg.Server.Address, cfg.CoT.SubjectPrefix)
	})

	return &Server{
		cfg:      cfg,
		nats:     natsRuntime,
		registry: registry,
		logger:   slog.Default(),
	}
}

// Registry exposes the plugin registry so embedders can add plugins before
// calling Run.
func (s *Server) Registry() *plugin.Registry {
	return s.registry
}

// Run starts every enabled plugin, blocks until ctx is done, then stops
// plugins in reverse start order.
func (s *Server) Run(ctx context.Context) error {
	nc, err := s.nats.Connect()
	if err != nil {
		return fmt.Errorf("connect to nats: %w", err)
	}
	defer nc.Close()

	env := plugin.Env{Conn: nc, Logger: s.logger}

	var started []plugin.Plugin
	stopAll := func() error {
		var errs []error
		for i := len(started) - 1; i >= 0; i-- {
			stopCtx, cancel := context.WithTimeout(context.Background(), stopTimeout)
			if err := started[i].Stop(stopCtx); err != nil {
				errs = append(errs, fmt.Errorf("stop plugin %s: %w", started[i].Info().Name, err))
			}
			cancel()
		}
		return errors.Join(errs...)
	}

	for _, name := range s.cfg.Plugins.Enabled {
		factory, ok := s.registry.Lookup(name)
		if !ok {
			return errors.Join(
				fmt.Errorf("unknown plugin %q (registered: %s)", name, strings.Join(s.registry.Names(), ", ")),
				stopAll(),
			)
		}

		p := factory()
		if err := p.Start(ctx, env); err != nil {
			return errors.Join(fmt.Errorf("start plugin %s: %w", name, err), stopAll())
		}
		started = append(started, p)
		s.logger.Info("plugin started", "plugin", name, "version", p.Info().Version)
	}

	<-ctx.Done()
	return stopAll()
}
