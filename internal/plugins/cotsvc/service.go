// Package cotsvc is the CoT routing plugin. It runs as a NATS micro
// service: clients send CoT payloads (XML or JSON) to the
// ingest subject and every accepted event is fanned out on a per-format
// subject so downstream plugins subscribe in whichever encoding they want.
package cotsvc

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/nats-io/nats.go/micro"
	"github.com/rangertaha/sao/internal/cot"
	"github.com/rangertaha/sao/pkg/plugin"
)

// Name is the registry name of this plugin.
const Name = "cot"

// ServiceName is the NATS micro service name (discoverable via $SRV.PING).
const ServiceName = "sao-cot"

const version = "0.1.0"

// addService is a seam for tests to inject micro service registration
// failures.
var addService = micro.AddService

// Ack is the reply returned for each ingested CoT event.
type Ack struct {
	UID       string   `json:"uid"`
	Type      string   `json:"type"`
	Delivered int      `json:"delivered"`
	Formats   []string `json:"formats"`
}

// Service routes CoT events between NATS subjects and in-process subscribers.
type Service struct {
	prefix  string
	formats []cot.Format
	subs    *cot.Subscriptions
	router  *cot.Router
	env     plugin.Env
	svc     micro.Service
}

// New creates the CoT plugin publishing under subjectPrefix in the given
// formats.
func New(subjectPrefix string, formats []cot.Format) *Service {
	subs := cot.NewSubscriptions()
	return &Service{
		prefix:  subjectPrefix,
		formats: formats,
		subs:    subs,
		router:  cot.NewRouter(subs),
	}
}

// Info implements plugin.Plugin.
func (s *Service) Info() plugin.Info {
	return plugin.Info{
		Name:        Name,
		Version:     version,
		Description: "CoT ingest, routing, and per-format fanout over NATS",
	}
}

// IngestSubject is where the service accepts CoT payloads via request/reply.
func (s *Service) IngestSubject() string {
	return s.prefix + ".ingest"
}

// EventSubject is the fanout subject for a given format.
func (s *Service) EventSubject(format cot.Format) string {
	return s.prefix + ".events." + string(format)
}

// Subscriptions exposes the in-process subscription table so other plugins
// (for example future transport plugins) can attach direct event sinks.
func (s *Service) Subscriptions() *cot.Subscriptions {
	return s.subs
}

// Router exposes routing metrics.
func (s *Service) Router() *cot.Router {
	return s.router
}

// Start implements plugin.Plugin by registering the micro service.
func (s *Service) Start(_ context.Context, env plugin.Env) error {
	s.env = env

	svc, err := addService(env.Conn, micro.Config{
		Name:        ServiceName,
		Version:     version,
		Description: s.Info().Description,
	})
	if err != nil {
		return fmt.Errorf("add cot micro service: %w", err)
	}

	if err := svc.AddEndpoint(
		"ingest",
		micro.HandlerFunc(s.handleIngest),
		micro.WithEndpointSubject(s.IngestSubject()),
	); err != nil {
		_ = svc.Stop()
		return fmt.Errorf("add ingest endpoint: %w", err)
	}

	s.svc = svc
	return nil
}

// Stop implements plugin.Plugin.
func (s *Service) Stop(context.Context) error {
	if s.svc == nil {
		return nil
	}
	return s.svc.Stop()
}

func (s *Service) handleIngest(req micro.Request) {
	// An explicit Content-Type wins; without one, sniff the payload so bare
	// NATS publishers can send either encoding.
	format := cot.DetectFormat(req.Data())
	if contentType := req.Headers().Get("Content-Type"); strings.TrimSpace(contentType) != "" {
		parsed, err := cot.FormatFromContentType(contentType)
		if err != nil {
			_ = req.Error("415", err.Error(), nil)
			return
		}
		format = parsed
	}

	evt, err := cot.Decode(req.Data(), format)
	if err != nil {
		_ = req.Error("400", err.Error(), nil)
		return
	}

	// Encode every fanout payload before publishing any, so an encode
	// failure cannot leave subscribers with a partial fanout.
	payloads := make([][]byte, len(s.formats))
	for i, f := range s.formats {
		payloads[i], err = cot.Encode(evt, f)
		if err != nil {
			_ = req.Error("500", fmt.Sprintf("encode %s: %v", f, err), nil)
			return
		}
	}

	delivered := s.router.Route(evt)

	published := make([]string, 0, len(s.formats))
	for i, f := range s.formats {
		if err := s.env.Conn.Publish(s.EventSubject(f), payloads[i]); err != nil {
			_ = req.Error("500", fmt.Sprintf("publish %s: %v", f, err), nil)
			return
		}
		published = append(published, string(f))
	}

	ack, _ := json.Marshal(Ack{
		UID:       evt.UID,
		Type:      evt.Type,
		Delivered: delivered,
		Formats:   published,
	})
	_ = req.Respond(ack)
}
