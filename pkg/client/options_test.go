package client

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNewErrors(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"empty":          "  ",
		"unparseable":    "http://exa\nmple.com",
		"missing scheme": "example.com/api",
		"missing host":   "http://",
	}
	for name, baseURL := range cases {
		if _, err := New(baseURL); err == nil {
			t.Fatalf("%s: expected error for %q", name, baseURL)
		}
	}

	if _, err := New("http://localhost", WithUserAgent("  ")); err == nil {
		t.Fatal("expected option error to propagate")
	}
}

func TestOptionValidation(t *testing.T) {
	t.Parallel()

	bad := []Option{
		WithHTTPClient(nil),
		WithUserAgent(""),
		WithHealthPath("no-slash"),
		WithHealthPath(""),
		WithReadyPath("no-slash"),
		WithCoTEventsPath("no-slash"),
	}
	for i, opt := range bad {
		if _, err := New("http://localhost", opt); err == nil {
			t.Fatalf("option %d: expected error", i)
		}
	}
}

func TestOptionsApplied(t *testing.T) {
	t.Parallel()

	var gotPath, gotUA string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotUA = r.Header.Get("User-Agent")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer server.Close()

	c, err := New(server.URL,
		WithHTTPClient(server.Client()),
		WithUserAgent("sao-test/9.9"),
		WithHealthPath("/custom/health"),
		WithReadyPath("/custom/ready"),
		WithCoTEventsPath("/custom/events"),
	)
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}

	if _, err := c.Health(context.Background()); err != nil {
		t.Fatalf("Health() error: %v", err)
	}
	if gotPath != "/custom/health" || gotUA != "sao-test/9.9" {
		t.Fatalf("unexpected request: path=%s ua=%s", gotPath, gotUA)
	}

	if _, err := c.Ready(context.Background()); err != nil {
		t.Fatalf("Ready() error: %v", err)
	}
	if gotPath != "/custom/ready" {
		t.Fatalf("unexpected ready path: %s", gotPath)
	}

	if err := c.PublishCoTWithContentType(context.Background(), "application/json", []byte(`{"uid":"A"}`)); err != nil {
		t.Fatalf("PublishCoTWithContentType() error: %v", err)
	}
	if gotPath != "/custom/events" {
		t.Fatalf("unexpected events path: %s", gotPath)
	}
}

type failingDoer struct{ err error }

func (d failingDoer) Do(*http.Request) (*http.Response, error) { return nil, d.err }

type badBodyDoer struct{}

func (badBodyDoer) Do(*http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(failingReader{}),
	}, nil
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, fmt.Errorf("read failure") }

func TestDoErrors(t *testing.T) {
	t.Parallel()

	c, err := New("http://localhost:1", WithHTTPClient(failingDoer{err: fmt.Errorf("dial failure")}))
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}
	if _, err := c.Health(context.Background()); err == nil {
		t.Fatal("expected transport error from Health")
	}
	if _, err := c.Ready(context.Background()); err == nil {
		t.Fatal("expected transport error from Ready")
	}
	if err := c.PublishCoT(context.Background(), []byte("<event/>")); err == nil {
		t.Fatal("expected transport error from PublishCoT")
	}

	c2, err := New("http://localhost:1", WithHTTPClient(badBodyDoer{}))
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}
	if _, err := c2.Health(context.Background()); err == nil {
		t.Fatal("expected body read error")
	}
}

func TestNewRequestErrors(t *testing.T) {
	t.Parallel()

	c, err := New("http://localhost:1")
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}

	if _, err := c.newRequest(context.Background(), "GET", "/%zz", "", nil); err == nil {
		t.Fatal("expected path resolution error")
	}
	if _, err := c.newRequest(context.Background(), "bad method", "/ok", "", nil); err == nil {
		t.Fatal("expected invalid method error")
	}

	var nilCtx context.Context
	req, err := c.newRequest(nilCtx, "GET", "/ok", "", nil)
	if err != nil {
		t.Fatalf("newRequest(nil ctx) error: %v", err)
	}
	if req.Context() == nil {
		t.Fatal("expected background context substitution")
	}
}

func TestEndpointPathErrors(t *testing.T) {
	t.Parallel()

	c, err := New("http://localhost:1",
		WithHealthPath("/%zz"),
		WithReadyPath("/%zz"),
		WithCoTEventsPath("/%zz"),
	)
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}

	if _, err := c.Health(context.Background()); err == nil {
		t.Fatal("expected health request build error")
	}
	if _, err := c.Ready(context.Background()); err == nil {
		t.Fatal("expected ready request build error")
	}
	if err := c.PublishCoT(context.Background(), []byte("<event/>")); err == nil {
		t.Fatal("expected publish request build error")
	}
}

func TestDecodeErrors(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("not-json"))
	}))
	defer server.Close()

	c, err := New(server.URL)
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}
	if _, err := c.Health(context.Background()); err == nil {
		t.Fatal("expected health decode error")
	}
	if _, err := c.Ready(context.Background()); err == nil {
		t.Fatal("expected ready decode error")
	}
}

func TestPublishCoTEmptyPayload(t *testing.T) {
	t.Parallel()

	c, err := New("http://localhost:1")
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}
	if err := c.PublishCoT(context.Background(), []byte("   ")); err == nil {
		t.Fatal("expected empty payload error")
	}
	if err := c.PublishCoTWithContentType(context.Background(), "application/json", nil); err == nil {
		t.Fatal("expected nil payload error")
	}
}

func TestReadyParses503Payload(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"ready":false,"checks":{"runtime_ready":false}}`))
	}))
	defer server.Close()

	c, err := New(server.URL)
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}

	status, err := c.Ready(context.Background())
	if err != nil {
		t.Fatalf("Ready() should parse a 503 readiness payload: %v", err)
	}
	if status.Ready || status.Checks["runtime_ready"] {
		t.Fatalf("unexpected status: %+v", status)
	}
}

func TestReady503WithGarbageBodyIsAnError(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("upstream proxy exploded"))
	}))
	defer server.Close()

	c, err := New(server.URL)
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}
	if _, err := c.Ready(context.Background()); err == nil {
		t.Fatal("expected error for non-JSON 503 body")
	}
}

func TestAPIErrorMessage(t *testing.T) {
	t.Parallel()

	apiErr := &APIError{StatusCode: 418, Body: []byte("  teapot  ")}
	if got := apiErr.Error(); !strings.Contains(got, "418") || !strings.Contains(got, "teapot") {
		t.Fatalf("unexpected error message: %s", got)
	}
}
