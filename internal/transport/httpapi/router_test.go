package httpapi

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestRoutes(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		ready      bool
		wantStatus int
		wantBody   string // empty means "do not check"
	}{
		{"healthz", http.MethodGet, "/healthz", true, http.StatusOK, `{"status":"ok"}`},
		{"healthz stays ok when not ready", http.MethodGet, "/healthz", false, http.StatusOK, `{"status":"ok"}`},
		{"readyz when ready", http.MethodGet, "/readyz", true, http.StatusOK, `{"status":"ready"}`},
		{"readyz when not ready", http.MethodGet, "/readyz", false, http.StatusServiceUnavailable, `{"status":"not ready"}`},
		{"unknown path", http.MethodGet, "/nope", true, http.StatusNotFound, ""},
		{"wrong method", http.MethodPost, "/healthz", true, http.StatusMethodNotAllowed, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := NewRouter(discardLogger(), func() bool { return tt.ready })
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if tt.wantBody != "" {
				if got := strings.TrimSpace(rec.Body.String()); got != tt.wantBody {
					t.Fatalf("body = %q, want %q", got, tt.wantBody)
				}
				if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
					t.Fatalf("Content-Type = %q, want application/json", ct)
				}
			}
		})
	}
}

func TestReadyzWithNilReadyFuncIsReady(t *testing.T) {
	h := NewRouter(discardLogger(), nil)
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestRequestID(t *testing.T) {
	tests := []struct {
		name     string
		incoming string
		wantSame bool
	}{
		{name: "generated when missing", incoming: ""},
		{name: "valid id is propagated", incoming: "abc-123_XYZ", wantSame: true},
		{name: "id with spaces is replaced", incoming: "bad id"},
		{name: "too long id is replaced", incoming: strings.Repeat("a", maxRequestIDLen+1)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := NewRouter(discardLogger(), nil)
			req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
			if tt.incoming != "" {
				req.Header.Set(requestIDHeader, tt.incoming)
			}
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, req)

			got := rec.Header().Get(requestIDHeader)
			if got == "" {
				t.Fatal("response has no X-Request-ID")
			}
			if tt.wantSame && got != tt.incoming {
				t.Fatalf("X-Request-ID = %q, want %q", got, tt.incoming)
			}
			if !tt.wantSame && got == tt.incoming {
				t.Fatalf("X-Request-ID = %q, expected a new value", got)
			}
		})
	}
}

func TestRequestIDFromContextWithoutMiddleware(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if got := RequestIDFromContext(req.Context()); got != "" {
		t.Fatalf("RequestIDFromContext() = %q, want empty", got)
	}
}

func TestAccessLogLevels(t *testing.T) {
	tests := []struct {
		name      string
		path      string
		level     slog.Level
		wantEntry bool
	}{
		{"business request is logged at info", "/nope", slog.LevelInfo, true},
		{"probe is hidden at info", "/healthz", slog.LevelInfo, false},
		{"probe is visible at debug", "/healthz", slog.LevelDebug, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			log := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: tt.level}))
			h := NewRouter(log, nil)

			h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, tt.path, nil))

			got := strings.Contains(buf.String(), `"path":"`+tt.path+`"`)
			if got != tt.wantEntry {
				t.Fatalf("log entry present = %v, want %v; log: %s", got, tt.wantEntry, buf.String())
			}
		})
	}
}

func TestRecovererReturns500AndLogsPanic(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	h := chain(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}), requestID, accessLog(log), recoverer(log))
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"error":"internal server error"}` {
		t.Fatalf("body = %q", got)
	}
	if !strings.Contains(buf.String(), "panic recovered") {
		t.Fatalf("panic was not logged: %s", buf.String())
	}
}

func TestRecovererKeepsAlreadyWrittenResponse(t *testing.T) {
	h := chain(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		panic("late failure")
	}), accessLog(discardLogger()), recoverer(discardLogger()))
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusAccepted)
	}
}

func TestRecovererRepanicsOnAbortHandler(t *testing.T) {
	h := chain(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	}), recoverer(discardLogger()))

	defer func() {
		p := recover()
		if err, ok := p.(error); !ok || !errors.Is(err, http.ErrAbortHandler) {
			t.Fatalf("recovered %v, want http.ErrAbortHandler", p)
		}
	}()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	t.Fatal("expected panic")
}

func TestStatusRecorder(t *testing.T) {
	t.Run("write without header implies 200", func(t *testing.T) {
		rec := &statusRecorder{ResponseWriter: httptest.NewRecorder(), status: http.StatusOK}
		if _, err := rec.Write([]byte("hello")); err != nil {
			t.Fatal(err)
		}
		if rec.status != http.StatusOK || rec.bytes != 5 || !rec.wrote {
			t.Fatalf("got status=%d bytes=%d wrote=%v", rec.status, rec.bytes, rec.wrote)
		}
	})

	t.Run("first status code wins", func(t *testing.T) {
		rec := &statusRecorder{ResponseWriter: httptest.NewRecorder(), status: http.StatusOK}
		rec.WriteHeader(http.StatusCreated)
		rec.WriteHeader(http.StatusTeapot)
		if rec.status != http.StatusCreated {
			t.Fatalf("status = %d, want %d", rec.status, http.StatusCreated)
		}
	})

	t.Run("unwrap returns the underlying writer", func(t *testing.T) {
		inner := httptest.NewRecorder()
		rec := &statusRecorder{ResponseWriter: inner}
		if rec.Unwrap() != http.ResponseWriter(inner) {
			t.Fatal("Unwrap() did not return the wrapped writer")
		}
	})
}
