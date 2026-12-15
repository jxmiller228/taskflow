// Package httpapi contains the HTTP transport layer of the API service.
package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// ReadyFunc reports whether the service is ready to accept traffic.
type ReadyFunc func() bool

// NewRouter builds the HTTP handler with all routes and middleware.
// A nil ready function means the service is always ready.
func NewRouter(log *slog.Logger, ready ReadyFunc) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealthz)
	mux.HandleFunc("GET /readyz", handleReadyz(ready))

	return chain(mux, requestID, accessLog(log), recoverer(log))
}

// handleHealthz is the liveness probe: the process is up and serving.
func handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, statusBody("ok"))
}

// handleReadyz is the readiness probe: it turns to 503 while the service shuts
// down so that a load balancer stops sending new requests.
func handleReadyz(ready ReadyFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		if ready != nil && !ready() {
			writeJSON(w, http.StatusServiceUnavailable, statusBody("not ready"))
			return
		}
		writeJSON(w, http.StatusOK, statusBody("ready"))
	}
}

func statusBody(status string) map[string]string { return map[string]string{"status": status} }

func errorBody(msg string) map[string]string { return map[string]string{"error": msg} }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
