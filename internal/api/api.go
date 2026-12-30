// Package api serves the JSON API and the embedded frontend.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/Joshfyn/feedoptima/internal/store"
)

const maxBody = 5 << 20 // 5 MB

type Config struct {
	Version string
	Commit  string
	DB      *store.DB
	Assets  fs.FS  // built frontend: index.html, app.js, app.css
	Pages   []byte // web/pages.json, the page list shared with the frontend
}

// Error is the one shape every API error has.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Field   string `json:"field,omitempty"`
}

type health struct {
	Status   string       `json:"status"`
	Version  string       `json:"version"`
	Commit   string       `json:"commit"`
	Database store.Status `json:"database"`
}

func New(cfg Config) (http.Handler, error) {
	var pages []struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(cfg.Pages, &pages); err != nil {
		return nil, fmt.Errorf("read page list: %w", err)
	}
	known := make(map[string]bool, len(pages))
	for _, p := range pages {
		known[p.Path] = true
	}

	apiMux := http.NewServeMux()
	apiMux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		h := health{Status: "ok", Version: cfg.Version, Commit: cfg.Commit, Database: cfg.DB.Status(ctx)}
		if h.Database.State != "ok" {
			h.Status = "degraded"
		}
		writeJSON(w, http.StatusOK, h)
	})
	apiMux.HandleFunc("/api/health", methodNotAllowed("GET, HEAD"))
	apiMux.HandleFunc("GET /api/schema", func(w http.ResponseWriter, r *http.Request) {
		schema, err := cfg.DB.Schema(r.Context())
		if err != nil {
			internalError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, schema)
	})
	apiMux.HandleFunc("/api/schema", methodNotAllowed("GET, HEAD"))
	apiMux.HandleFunc("POST /api/schema/self-test", func(w http.ResponseWriter, r *http.Request) {
		attempts, err := cfg.DB.SelfTest(r.Context())
		if err != nil {
			internalError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, attempts)
	})
	apiMux.HandleFunc("/api/schema/self-test", methodNotAllowed("POST"))
	apiMux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, Error{Code: "not_found", Message: "There is nothing at this address."})
	})

	root := http.NewServeMux()
	root.Handle("/api/", limitBody(apiMux))
	root.Handle("/", frontend(cfg.Assets, known))
	return secure(recoverPanics(root)), nil
}

func methodNotAllowed(allow string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", allow)
		writeError(w, http.StatusMethodNotAllowed, Error{Code: "method_not_allowed", Message: "This address does not support that action."})
	}
}

// frontend serves built files, and index.html for page addresses. Unknown
// addresses also get index.html, which shows "Page not found", but with a 404.
func frontend(assets fs.FS, known map[string]bool) http.Handler {
	files := http.FileServerFS(assets)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			methodNotAllowed("GET, HEAD")(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name != "index.html" && !strings.HasPrefix(name, ".") {
			if info, err := fs.Stat(assets, name); err == nil && !info.IsDir() {
				files.ServeHTTP(w, r)
				return
			}
		}
		index, err := fs.ReadFile(assets, "index.html")
		if err != nil {
			http.Error(w, "The web pages have not been built yet. Run \"make run\" and open this address again.", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if !known[r.URL.Path] {
			w.WriteHeader(http.StatusNotFound)
		}
		w.Write(index)
	})
}

// limitBody reads the body up front, so every endpoint has the same limit and
// the same error, with or without a Content-Length.
func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, Error{Code: "too_large", Message: "The request is larger than 5 MB."})
			return
		} else if err != nil {
			writeError(w, http.StatusBadRequest, Error{Code: "bad_request", Message: "The request could not be read."})
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		next.ServeHTTP(w, r)
	})
}

func recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				internalError(w, r, fmt.Errorf("panic: %v", v))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

// internalError logs the cause and tells the user nothing technical.
func internalError(w http.ResponseWriter, r *http.Request, err error) {
	slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	writeError(w, http.StatusInternalServerError, Error{Code: "internal", Message: "Something went wrong. Please try again."})
}

func writeError(w http.ResponseWriter, status int, e Error) { writeJSON(w, status, e) }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("write response", "error", err)
	}
}
