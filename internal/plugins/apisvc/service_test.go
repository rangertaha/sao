package apisvc

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	natsclient "github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/micro"
	"github.com/rangertaha/sao/internal/config"
	"github.com/rangertaha/sao/internal/cot"
	embeddednats "github.com/rangertaha/sao/internal/nats"
	"github.com/rangertaha/sao/internal/plugins/cotsvc"
	"github.com/rangertaha/sao/pkg/plugin"
)

const sampleXML = `<event version="2.0" uid="A-1" type="a-f-G-U-C">` +
	`<point lat="1" lon="2" hae="3" ce="4" le="5"/><detail><contact callsign="RANGER"/></detail></event>`

func busConn(t *testing.T) *natsclient.Conn {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()

	runtime, err := embeddednats.Start(config.NATSConfig{Host: "127.0.0.1", Port: port})
	if err != nil {
		t.Fatalf("start embedded nats: %v", err)
	}
	t.Cleanup(func() { _ = runtime.Shutdown(context.Background()) })

	nc, err := runtime.Connect()
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(nc.Close)
	return nc
}

// startStack starts the api plugin, optionally with the cot plugin behind it.
func startStack(t *testing.T, nc *natsclient.Conn, withCoT bool) *Service {
	t.Helper()

	env := plugin.Env{Conn: nc, Logger: slog.Default()}
	if withCoT {
		cotPlugin := cotsvc.New("sao.cot", cot.Formats())
		if err := cotPlugin.Start(context.Background(), env); err != nil {
			t.Fatalf("start cot plugin: %v", err)
		}
		t.Cleanup(func() { _ = cotPlugin.Stop(context.Background()) })
	}

	api := New("127.0.0.1:0", "sao.cot")
	if err := api.Start(context.Background(), env); err != nil {
		t.Fatalf("start api plugin: %v", err)
	}
	t.Cleanup(func() { _ = api.Stop(context.Background()) })
	return api
}

func TestInfoAndAddress(t *testing.T) {
	t.Parallel()

	api := New("127.0.0.1:0", "sao.cot")
	if api.Info().Name != Name || api.Info().Version == "" {
		t.Fatalf("unexpected info: %+v", api.Info())
	}
	if api.Address() != "127.0.0.1:0" {
		t.Fatalf("unexpected pre-start address: %s", api.Address())
	}
	if err := api.Stop(context.Background()); err != nil {
		t.Fatalf("Stop() before Start error: %v", err)
	}
}

func TestEndToEndPublish(t *testing.T) {
	t.Parallel()

	nc := busConn(t)
	api := startStack(t, nc, true)
	base := "http://" + api.Address()

	if api.Address() == "127.0.0.1:0" {
		t.Fatal("expected bound address after start")
	}

	// Health.
	resp, err := http.Get(base + "/v1/health")
	if err != nil {
		t.Fatalf("health: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health status: %d", resp.StatusCode)
	}
	var health map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&health); err != nil {
		t.Fatalf("decode health: %v", err)
	}
	if health["status"] != "ok" || health["nats_url"] == "" {
		t.Fatalf("unexpected health: %v", health)
	}

	// Readiness with the cot service up.
	ready, err := http.Get(base + "/v1/ready")
	if err != nil {
		t.Fatalf("ready: %v", err)
	}
	defer func() { _ = ready.Body.Close() }()
	if ready.StatusCode != http.StatusOK {
		t.Fatalf("ready status: %d", ready.StatusCode)
	}

	// Publish in every supported format.
	evt, err := cot.Decode([]byte(sampleXML), cot.FormatXML)
	if err != nil {
		t.Fatalf("decode sample: %v", err)
	}
	for _, format := range cot.Formats() {
		payload, err := cot.Encode(evt, format)
		if err != nil {
			t.Fatalf("encode %s: %v", format, err)
		}
		resp, err := http.Post(base+"/v1/cot/events", format.ContentType(), strings.NewReader(string(payload)))
		if err != nil {
			t.Fatalf("post %s: %v", format, err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusAccepted {
			t.Fatalf("post %s status %d: %s", format, resp.StatusCode, body)
		}
		var ack cotsvc.Ack
		if err := json.Unmarshal(body, &ack); err != nil {
			t.Fatalf("decode %s ack: %v", format, err)
		}
		if ack.UID != "A-1" || len(ack.Formats) != 2 {
			t.Fatalf("unexpected %s ack: %+v", format, ack)
		}
	}

	// Error mapping from the cot service.
	resp415, err := http.Post(base+"/v1/cot/events", "text/plain", strings.NewReader("x"))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	_ = resp415.Body.Close()
	if resp415.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 415, got %d", resp415.StatusCode)
	}

	resp400, err := http.Post(base+"/v1/cot/events", "application/xml", strings.NewReader("<oops"))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	_ = resp400.Body.Close()
	if resp400.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp400.StatusCode)
	}

	// Method checks.
	for _, path := range []string{"/v1/health", "/v1/ready"} {
		resp, err := http.Post(base+path, "text/plain", strings.NewReader(""))
		if err != nil {
			t.Fatalf("post %s: %v", path, err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Fatalf("%s: expected 405, got %d", path, resp.StatusCode)
		}
	}
	respGet, err := http.Get(base + "/v1/cot/events")
	if err != nil {
		t.Fatalf("get events: %v", err)
	}
	_ = respGet.Body.Close()
	if respGet.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", respGet.StatusCode)
	}
	if allow := respGet.Header.Get("Allow"); allow != http.MethodPost {
		t.Fatalf("expected Allow: POST on 405, got %q", allow)
	}
}

func TestWithoutCoTService(t *testing.T) {
	t.Parallel()

	nc := busConn(t)
	api := startStack(t, nc, false)
	base := "http://" + api.Address()

	ready, err := http.Get(base + "/v1/ready")
	if err != nil {
		t.Fatalf("ready: %v", err)
	}
	defer func() { _ = ready.Body.Close() }()
	if ready.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", ready.StatusCode)
	}
	var status struct {
		Ready  bool            `json:"ready"`
		Checks map[string]bool `json:"checks"`
	}
	if err := json.NewDecoder(ready.Body).Decode(&status); err != nil {
		t.Fatalf("decode ready: %v", err)
	}
	if status.Ready || status.Checks["runtime_ready"] {
		t.Fatalf("expected runtime_ready=false: %+v", status)
	}

	resp, err := http.Post(base+"/v1/cot/events", "application/xml", strings.NewReader(sampleXML))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 without cot service, got %d", resp.StatusCode)
	}
}

func TestSilentResponderTimesOut(t *testing.T) {
	oldTimeout := requestTimeout
	requestTimeout = 150 * time.Millisecond
	t.Cleanup(func() { requestTimeout = oldTimeout })

	nc := busConn(t)

	// A responder that never replies forces the context deadline path.
	sub, err := nc.Subscribe("sao.cot.ingest", func(*natsclient.Msg) {})
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	defer func() { _ = sub.Unsubscribe() }()

	api := startStack(t, nc, false)
	resp, err := http.Post("http://"+api.Address()+"/v1/cot/events", "application/xml", strings.NewReader(sampleXML))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusGatewayTimeout {
		t.Fatalf("expected 504 on upstream timeout, got %d", resp.StatusCode)
	}
}

func TestBogusServiceErrorCode(t *testing.T) {
	t.Parallel()

	nc := busConn(t)
	sub, err := nc.Subscribe("sao.cot.ingest", func(msg *natsclient.Msg) {
		reply := natsclient.NewMsg(msg.Reply)
		reply.Header.Set(micro.ErrorCodeHeader, "not-a-number")
		reply.Header.Set(micro.ErrorHeader, "weird failure")
		_ = nc.PublishMsg(reply)
	})
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	defer func() { _ = sub.Unsubscribe() }()

	api := startStack(t, nc, false)
	resp, err := http.Post("http://"+api.Address()+"/v1/cot/events", "application/xml", strings.NewReader(sampleXML))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("expected 502 for bogus error code, got %d", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), "weird failure") {
		t.Fatalf("expected error description passthrough, got %q", body)
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, fmt.Errorf("read failure") }

func TestBusRequestErrorIsBadGateway(t *testing.T) {
	t.Parallel()

	nc := busConn(t)
	nc.Close() // a closed connection yields ErrConnectionClosed, not a timeout

	api := New("127.0.0.1:0", "sao.cot")
	api.nc = nc

	req := httptest.NewRequest(http.MethodPost, "/v1/cot/events", strings.NewReader(sampleXML))
	req.Header.Set("Content-Type", "application/xml")
	rec := httptest.NewRecorder()
	api.handleCoTEvents(rec, req)

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 for a broken bus link, got %d", rec.Code)
	}
}

func TestBodyReadError(t *testing.T) {
	t.Parallel()

	nc := busConn(t)
	api := New("127.0.0.1:0", "sao.cot")
	api.nc = nc

	req := httptest.NewRequest(http.MethodPost, "/v1/cot/events", failingReader{})
	rec := httptest.NewRecorder()
	api.handleCoTEvents(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for body read error, got %d", rec.Code)
	}
}

func TestOversizedBodyRejected(t *testing.T) {
	t.Parallel()

	nc := busConn(t)
	api := startStack(t, nc, false)

	huge := strings.Repeat("x", maxBodyBytes+1)
	resp, err := http.Post("http://"+api.Address()+"/v1/cot/events", "application/xml", strings.NewReader(huge))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversized body, got %d", resp.StatusCode)
	}
}

func TestStartListenError(t *testing.T) {
	t.Parallel()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	defer func() { _ = listener.Close() }()

	api := New(listener.Addr().String(), "sao.cot")
	if err := api.Start(context.Background(), plugin.Env{Conn: busConn(t), Logger: slog.Default()}); err == nil {
		t.Fatal("expected listen error on occupied port")
	}
}
