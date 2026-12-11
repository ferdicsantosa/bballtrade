package middleware

import (
	"log/slog"
	"net/http"
	"time"

	chimw "github.com/go-chi/chi/v5/middleware"
)

// RequestLogger logs each HTTP request as structured JSON compatible with Google Cloud Logging.
func RequestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := chimw.NewWrapResponseWriter(w, r.ProtoMajor)

		next.ServeHTTP(ww, r)

		// Skip noisy CORS preflight requests from INFO logs.
		if r.Method == http.MethodOptions {
			return
		}

		status := ww.Status()
		if status == 0 {
			status = http.StatusOK
		}
		durationMs := time.Since(start).Milliseconds()

		attrs := []any{
			"request_id", chimw.GetReqID(r.Context()),
			"method", r.Method,
			"path", r.URL.Path,
			"status", status,
			"bytes", ww.BytesWritten(),
			"duration_ms", durationMs,
			"remote_ip", r.RemoteAddr,
		}

		switch {
		case status >= 500:
			slog.Error("http request failed", attrs...)
		case status >= 400:
			slog.Warn("http request client error", attrs...)
		default:
			slog.Info("http request", attrs...)
		}
	})
}
