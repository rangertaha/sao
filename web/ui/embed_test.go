package ui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFileServerSPAFallback(t *testing.T) {
	t.Parallel()

	handler := FileServer()

	cases := []struct {
		path       string
		wantStatus int
		wantIndex  bool
	}{
		{"/", http.StatusOK, true},
		{"/routes/deeply/nested", http.StatusOK, true},
		{"/missing-asset.js", http.StatusNotFound, false},
	}

	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != tc.wantStatus {
			t.Fatalf("%s: status %d, want %d", tc.path, rec.Code, tc.wantStatus)
		}
		if tc.wantIndex && !strings.Contains(rec.Body.String(), "<title>SAO</title>") {
			t.Fatalf("%s: expected index content, got %q", tc.path, rec.Body.String())
		}
	}
}

func TestFileServerEmptyPath(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.URL.Path = ""
	rec := httptest.NewRecorder()
	FileServer().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("empty path: status %d", rec.Code)
	}
}
