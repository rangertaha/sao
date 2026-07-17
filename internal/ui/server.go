// Package ui serves the embedded SAO web UI.
package ui

import (
	"context"
	"errors"
	"net/http"
	"time"

	uiassets "github.com/rangertaha/sao/web/ui"
)

const shutdownTimeout = 5 * time.Second

// AssetHandler returns an HTTP handler for embedded UI assets.
func AssetHandler() http.Handler {
	return uiassets.FileServer()
}

// Serve starts serving embedded UI assets and stops on context cancellation.
func Serve(ctx context.Context, addr string) error {
	server := &http.Server{
		Addr:              addr,
		Handler:           AssetHandler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	case err := <-errCh:
		return err
	}
}
