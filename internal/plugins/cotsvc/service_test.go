package cotsvc

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"testing"
	"time"

	natsclient "github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/micro"
	"github.com/rangertaha/sao/internal/config"
	"github.com/rangertaha/sao/internal/cot"
	embeddednats "github.com/rangertaha/sao/internal/nats"
	"github.com/rangertaha/sao/pkg/plugin"
)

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

func testEnv(nc *natsclient.Conn) plugin.Env {
	return plugin.Env{Conn: nc, Logger: slog.Default()}
}

const sampleXML = `<event version="2.0" uid="A-1" type="a-f-G-U-C" time="2026-07-17T10:00:00.000Z">` +
	`<point lat="1" lon="2" hae="3" ce="4" le="5"/><detail><contact callsign="RANGER"/></detail></event>`

func TestServiceInfoAndAccessors(t *testing.T) {
	t.Parallel()

	svc := New("sao.cot", []cot.Format{cot.FormatXML})
	if svc.Info().Name != Name || svc.Info().Version == "" {
		t.Fatalf("unexpected info: %+v", svc.Info())
	}
	if svc.IngestSubject() != "sao.cot.ingest" {
		t.Fatalf("unexpected ingest subject: %s", svc.IngestSubject())
	}
	if svc.EventSubject(cot.FormatJSON) != "sao.cot.events.json" {
		t.Fatalf("unexpected event subject: %s", svc.EventSubject(cot.FormatJSON))
	}
	if svc.Subscriptions() == nil || svc.Router() == nil {
		t.Fatal("expected non-nil subscriptions and router")
	}
	if err := svc.Stop(context.Background()); err != nil {
		t.Fatalf("Stop() before Start error: %v", err)
	}
}

func TestIngestFansOutAllFormats(t *testing.T) {
	t.Parallel()

	nc := busConn(t)
	svc := New("sao.cot", cot.Formats())
	if err := svc.Start(context.Background(), testEnv(nc)); err != nil {
		t.Fatalf("Start() error: %v", err)
	}
	defer func() { _ = svc.Stop(context.Background()) }()

	// Attach an in-process sink and per-format bus subscribers.
	direct := make(chan cot.Event, 1)
	svc.Subscriptions().Add(cot.Subscription{ID: "direct", Sink: direct})

	subscribers := make(map[cot.Format]*natsclient.Subscription)
	for _, format := range cot.Formats() {
		sub, err := nc.SubscribeSync(svc.EventSubject(format))
		if err != nil {
			t.Fatalf("subscribe %s: %v", format, err)
		}
		subscribers[format] = sub
	}

	msg := &natsclient.Msg{
		Subject: svc.IngestSubject(),
		Data:    []byte(sampleXML),
		Header:  natsclient.Header{"Content-Type": []string{"application/xml"}},
	}
	reply, err := nc.RequestMsg(msg, 5*time.Second)
	if err != nil {
		t.Fatalf("request: %v", err)
	}

	var ack Ack
	if err := json.Unmarshal(reply.Data, &ack); err != nil {
		t.Fatalf("unmarshal ack: %v", err)
	}
	if ack.UID != "A-1" || ack.Delivered != 1 || len(ack.Formats) != 2 {
		t.Fatalf("unexpected ack: %+v", ack)
	}

	select {
	case evt := <-direct:
		if evt.UID != "A-1" {
			t.Fatalf("unexpected direct event: %+v", evt)
		}
	default:
		t.Fatal("expected direct in-process delivery")
	}

	for format, sub := range subscribers {
		out, err := sub.NextMsg(5 * time.Second)
		if err != nil {
			t.Fatalf("no %s fanout: %v", format, err)
		}
		evt, err := cot.Decode(out.Data, format)
		if err != nil {
			t.Fatalf("decode %s fanout: %v", format, err)
		}
		if evt.UID != "A-1" || evt.Detail == "" {
			t.Fatalf("lossy %s fanout: %+v", format, evt)
		}
	}
}

func TestIngestDetectsFormatWithoutContentType(t *testing.T) {
	t.Parallel()

	nc := busConn(t)
	svc := New("sao.cot", cot.Formats())
	if err := svc.Start(context.Background(), testEnv(nc)); err != nil {
		t.Fatalf("Start() error: %v", err)
	}
	defer func() { _ = svc.Stop(context.Background()) }()

	// A bare NATS publisher with no Content-Type header: JSON is sniffed.
	reply, err := nc.Request(svc.IngestSubject(),
		[]byte(`{"uid":"A-3","type":"a-f-G","point":{"lat":1,"lon":2,"hae":3,"ce":4,"le":5}}`),
		5*time.Second)
	if err != nil {
		t.Fatalf("request: %v", err)
	}

	var ack Ack
	if err := json.Unmarshal(reply.Data, &ack); err != nil {
		t.Fatalf("unmarshal ack: %v", err)
	}
	if ack.UID != "A-3" || len(ack.Formats) != 2 {
		t.Fatalf("unexpected ack: %+v", ack)
	}
}

func TestIngestErrors(t *testing.T) {
	t.Parallel()

	nc := busConn(t)
	svc := New("sao.cot", cot.Formats())
	if err := svc.Start(context.Background(), testEnv(nc)); err != nil {
		t.Fatalf("Start() error: %v", err)
	}
	defer func() { _ = svc.Stop(context.Background()) }()

	request := func(contentType string, body []byte) *natsclient.Msg {
		t.Helper()
		msg := &natsclient.Msg{
			Subject: svc.IngestSubject(),
			Data:    body,
			Header:  natsclient.Header{"Content-Type": []string{contentType}},
		}
		reply, err := nc.RequestMsg(msg, 5*time.Second)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		return reply
	}

	if reply := request("text/plain", []byte(sampleXML)); reply.Header.Get(micro.ErrorCodeHeader) != "415" {
		t.Fatalf("expected 415, got %v", reply.Header)
	}
	if reply := request("application/xml", []byte("<oops")); reply.Header.Get(micro.ErrorCodeHeader) != "400" {
		t.Fatalf("expected 400, got %v", reply.Header)
	}

	// NaN latitude decodes from XML but cannot encode to JSON: encode error.
	nanXML := `<event uid="A-2" type="a-f"><point lat="NaN" lon="0" hae="0" ce="0" le="0"/></event>`
	if reply := request("application/xml", []byte(nanXML)); reply.Header.Get(micro.ErrorCodeHeader) != "500" {
		t.Fatalf("expected 500 encode error, got %v", reply.Header)
	}
}

func TestStartAddServiceError(t *testing.T) {
	oldAddService := addService
	addService = func(*natsclient.Conn, micro.Config) (micro.Service, error) {
		return nil, errors.New("boom")
	}
	t.Cleanup(func() { addService = oldAddService })

	svc := New("sao.cot", cot.Formats())
	if err := svc.Start(context.Background(), testEnv(nil)); err == nil {
		t.Fatal("expected AddService error")
	}
}

func TestStartAddEndpointError(t *testing.T) {
	t.Parallel()

	nc := busConn(t)
	bad := New("bad prefix", cot.Formats())
	if err := bad.Start(context.Background(), testEnv(nc)); err == nil {
		t.Fatal("expected AddEndpoint error for invalid subject")
	}
}

func TestIngestPublishError(t *testing.T) {
	t.Parallel()

	svc := New("sao.cot", cot.Formats())
	closed := busConn(t)
	closed.Close()
	svc.env = plugin.Env{Conn: closed, Logger: slog.Default()}

	req := &fakeRequest{
		data:    []byte(sampleXML),
		headers: micro.Headers{"Content-Type": []string{"application/xml"}},
	}
	svc.handleIngest(req)
	if req.errorCode != "500" {
		t.Fatalf("expected 500 publish error, got %q", req.errorCode)
	}
}

// fakeRequest implements micro.Request for direct handler tests.
type fakeRequest struct {
	data      []byte
	headers   micro.Headers
	responded []byte
	errorCode string
}

func (f *fakeRequest) Respond(data []byte, _ ...micro.RespondOpt) error {
	f.responded = data
	return nil
}

func (f *fakeRequest) RespondJSON(v any, _ ...micro.RespondOpt) error {
	data, err := json.Marshal(v)
	f.responded = data
	return err
}

func (f *fakeRequest) Error(code, _ string, _ []byte, _ ...micro.RespondOpt) error {
	f.errorCode = code
	return nil
}

func (f *fakeRequest) Data() []byte           { return f.data }
func (f *fakeRequest) Headers() micro.Headers { return f.headers }
func (f *fakeRequest) Subject() string        { return "sao.cot.ingest" }
func (f *fakeRequest) Reply() string          { return "_INBOX.fake" }
