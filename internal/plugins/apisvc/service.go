// Package apisvc is the HTTP API gateway plugin. It exposes SAO's REST
// endpoints and forwards CoT publishes to the cot plugin over NATS
// request/reply, keeping HTTP handling and routing fully decoupled.
package apisvc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/micro"
	"github.com/rangertaha/sao/internal/plugins/cotsvc"
	"github.com/rangertaha/sao/pkg/plugin"
)

// Name is the registry name of this plugin.
const Name = "api"

const (
	version         = "0.1.0"
	maxBodyBytes    = 1 << 20 // 1MB CoT payload safeguard.
	pingTimeout     = 250 * time.Millisecond
	cotPingSubject  = "$SRV.PING." + cotsvc.ServiceName
	jsonContentType = "application/json"
)

// requestTimeout bounds ingest round-trips over the bus. Variable so tests
// can shorten the timeout path.
var requestTimeout = 2 * time.Second

// Service serves the SAO HTTP API.
type Service struct {
	addr       string
	cotSubject string
	nc         *nats.Conn
	listener   net.Listener
	httpServer *http.Server
}

// New creates the API plugin listening on addr and forwarding CoT events
// to the ingest subject derived from cotPrefix.
func New(addr, cotPrefix string) *Service {
	return &Service{
		addr:       addr,
		cotSubject: cotPrefix + ".ingest",
	}
}

// Info implements plugin.Plugin.
func (s *Service) Info() plugin.Info {
	return plugin.Info{
		Name:        Name,
		Version:     version,
		Description: "HTTP API gateway bridging REST clients onto the NATS bus",
	}
}

// Address reports the bound listen address once started (useful with ":0").
func (s *Service) Address() string {
	if s.listener == nil {
		return s.addr
	}
	return s.listener.Addr().String()
}

// Start implements plugin.Plugin.
func (s *Service) Start(_ context.Context, env plugin.Env) error {
	s.nc = env.Conn

	mux := http.NewServeMux()
	mux.HandleFunc("/v1/health", s.handleHealth)
	mux.HandleFunc("/v1/ready", s.handleReady)
	mux.HandleFunc("/v1/cot/events", s.handleCoTEvents)

	listener, err := net.Listen("tcp", s.addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", s.addr, err)
	}

	s.listener = listener
	s.httpServer = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() { _ = s.httpServer.Serve(listener) }()
	return nil
}

// Stop implements plugin.Plugin.
func (s *Service) Stop(ctx context.Context) error {
	if s.httpServer == nil {
		return nil
	}
	return s.httpServer.Shutdown(ctx)
}

func (s *Service) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"status":   "ok",
		"nats_url": s.nc.ConnectedUrl(),
	})
}

func (s *Service) handleReady(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	checks := map[string]bool{
		"config_loaded": s.addr != "" && s.cotSubject != ".ingest",
		"nats_ready":    s.nc.Status() == nats.CONNECTED,
		"runtime_ready": s.cotServiceReady(),
	}

	ready := true
	for _, ok := range checks {
		ready = ready && ok
	}

	status := http.StatusOK
	if !ready {
		status = http.StatusServiceUnavailable
	}
	writeJSON(w, status, map[string]any{
		"ready":  ready,
		"checks": checks,
	})
}

// cotServiceReady pings the cot micro service over the bus.
func (s *Service) cotServiceReady() bool {
	_, err := s.nc.Request(cotPingSubject, nil, pingTimeout)
	return err == nil
}

func (s *Service) handleCoTEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, fmt.Sprintf("body exceeds %d bytes", tooLarge.Limit), http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, fmt.Sprintf("read body: %v", err), http.StatusBadRequest)
		return
	}

	msg := &nats.Msg{
		Subject: s.cotSubject,
		Data:    body,
		Header:  nats.Header{"Content-Type": []string{r.Header.Get("Content-Type")}},
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	reply, err := s.nc.RequestMsgWithContext(ctx, msg)
	if err != nil {
		switch {
		case errors.Is(err, nats.ErrNoResponders):
			http.Error(w, "cot service unavailable", http.StatusServiceUnavailable)
		case errors.Is(err, context.DeadlineExceeded):
			// Upstream is reachable but did not answer in time: 504, not 502.
			http.Error(w, "cot service timed out", http.StatusGatewayTimeout)
		default:
			http.Error(w, fmt.Sprintf("cot request: %v", err), http.StatusBadGateway)
		}
		return
	}

	if code := reply.Header.Get(micro.ErrorCodeHeader); code != "" {
		status, err := strconv.Atoi(code)
		if err != nil || status < http.StatusBadRequest || status > 599 {
			status = http.StatusBadGateway
		}
		http.Error(w, reply.Header.Get(micro.ErrorHeader), status)
		return
	}

	w.Header().Set("Content-Type", jsonContentType)
	w.WriteHeader(http.StatusAccepted)
	_, _ = w.Write(reply.Data)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", jsonContentType)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
