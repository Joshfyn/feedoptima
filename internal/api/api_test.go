package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Joshfyn/feedoptima/internal/store"
)

func newHandler(t *testing.T) http.Handler {
	t.Helper()
	db := store.Open(t.TempDir())
	t.Cleanup(func() { db.Close() })
	if err := db.Prepare(t.Context()); err != nil {
		t.Fatal(err)
	}
	h, err := New(Config{
		Version: "1.2.3", Commit: "abc1234", DB: db,
		Assets: fstest.MapFS{
			"index.html": {Data: []byte("<title>FeedOptima</title>")},
			"app.js":     {Data: []byte("app()")},
			".gitkeep":   {},
		},
		Pages: []byte(`[{"path":"/"},{"path":"/status"}]`),
	})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func do(h http.Handler, method, path string, body io.Reader) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, path, body))
	return w
}

func TestHealth(t *testing.T) {
	w := do(newHandler(t), "GET", "/api/health", nil)
	var h health
	if err := json.Unmarshal(w.Body.Bytes(), &h); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || h.Status != "ok" || h.Version != "1.2.3" || h.Commit != "abc1234" || h.Database.State != "ok" {
		t.Errorf("got %d %+v", w.Code, h)
	}
}

func TestSchemaEndpoints(t *testing.T) {
	h := newHandler(t)
	var s store.Schema
	w := do(h, "GET", "/api/schema", nil)
	if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil || w.Code != 200 || s.Version == 0 || !s.MoneyOK {
		t.Errorf("schema: %d %+v %v", w.Code, s, err)
	}
	var attempts []store.Attempt
	w = do(h, "POST", "/api/schema/self-test", nil)
	if err := json.Unmarshal(w.Body.Bytes(), &attempts); err != nil || w.Code != 200 || len(attempts) != 3 {
		t.Errorf("self-test: %d %+v %v", w.Code, attempts, err)
	}
}

func TestAPIErrorsShareOneShape(t *testing.T) {
	h := newHandler(t)
	big := strings.Repeat("x", maxBody+1)
	tests := []struct {
		name, method, path string
		body               io.Reader
		status             int
		code               string
	}{
		{"unknown", "GET", "/api/nothing", nil, 404, "not_found"},
		{"wrong method", "DELETE", "/api/health", nil, 405, "method_not_allowed"},
		{"self-test needs POST", "GET", "/api/schema/self-test", nil, 405, "method_not_allowed"},
		{"too large", "POST", "/api/health", strings.NewReader(big), 413, "too_large"},
		// Wrapping the reader hides its length, as a chunked upload does.
		{"too large, no length", "POST", "/api/health", io.MultiReader(strings.NewReader(big)), 413, "too_large"},
		{"at the limit", "POST", "/api/health", strings.NewReader(big[1:]), 405, "method_not_allowed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := do(h, tt.method, tt.path, tt.body)
			var e Error
			if err := json.Unmarshal(w.Body.Bytes(), &e); err != nil {
				t.Fatalf("not JSON: %q", w.Body)
			}
			if w.Code != tt.status || e.Code != tt.code || e.Message == "" {
				t.Errorf("got %d %+v", w.Code, e)
			}
		})
	}
}

func TestPanicIsHidden(t *testing.T) {
	h := recoverPanics(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("secret detail") }))
	w := do(h, "GET", "/api/x", nil)
	if w.Code != 500 || strings.Contains(w.Body.String(), "secret") || !strings.Contains(w.Body.String(), `"internal"`) {
		t.Errorf("got %d %q", w.Code, w.Body)
	}
}

func TestFrontend(t *testing.T) {
	h := newHandler(t)
	tests := []struct {
		path   string
		status int
		want   string
	}{
		{"/", 200, "FeedOptima"},
		{"/status", 200, "FeedOptima"},
		{"/nothing-here", 404, "FeedOptima"},
		{"/app.js", 200, "app()"},
		{"/.gitkeep", 404, "FeedOptima"},
	}
	for _, tt := range tests {
		w := do(h, "GET", tt.path, nil)
		if w.Code != tt.status || !strings.Contains(w.Body.String(), tt.want) {
			t.Errorf("%s: got %d %q", tt.path, w.Code, w.Body)
		}
	}
}
