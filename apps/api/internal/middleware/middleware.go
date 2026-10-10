package middleware

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"company-brain/api/internal/logger"
	"company-brain/api/internal/observability/sentryhook"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
)

// requestLogger is the logger these middlewares log through. It is a var only
// so a test can point it at a buffer and read what was written: production
// always gets logger.Log(), the process-wide structured logger. The access log
// is the line an operator joins to a trace, and it can only be asserted by
// capturing the output.
var requestLogger = logger.Log

// ResponseWriterWrapper intercepts status codes written to standard writer
type ResponseWriterWrapper struct {
	http.ResponseWriter
	StatusCode int
}

func NewResponseWriterWrapper(w http.ResponseWriter) *ResponseWriterWrapper {
	return &ResponseWriterWrapper{ResponseWriter: w, StatusCode: http.StatusOK}
}

func (rw *ResponseWriterWrapper) WriteHeader(code int) {
	rw.StatusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

// Flush forwards http.Flusher so SSE responses can stream through the
// logging wrapper (same requirement as the metrics statusWriter).
func (rw *ResponseWriterWrapper) Flush() {
	if f, ok := rw.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// 1. RequestID Middleware
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := r.Header.Get("X-Request-ID")
		if reqID == "" {
			b := make([]byte, 8)
			_, _ = rand.Read(b)
			reqID = hex.EncodeToString(b)
		}

		w.Header().Set("X-Request-ID", reqID)

		// 1. Standard slog logger request context integration
		ctx := context.WithValue(r.Context(), logger.RequestIDKey, reqID)

		// 2. Custom Application RequestContext abstraction mapping
		reqCtx := &types.RequestContext{
			RequestID: reqID,
			UserID:    r.Header.Get("X-User-ID"),  // Stubbed user-id support if present
			TraceID:   r.Header.Get("X-Trace-ID"), // Stubbed trace-id support if present
		}
		ctx = types.ToContext(ctx, reqCtx)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// 2. Logging Middleware
func RequestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rw := NewResponseWriterWrapper(w)

		next.ServeHTTP(rw, r)

		duration := time.Since(start)
		log := logger.WithRequestID(r.Context(), requestLogger())

		// InfoContext, not Info: the logger's traceHandler reads the span out of
		// the record's context, and Info hands it context.Background(). The
		// access log is the one line an operator joins to a trace by hand, so
		// without this it is the one line that never carries the trace id —
		// even though the server span is still live here (Tracing ends it
		// after this middleware returns).
		log.InfoContext(r.Context(), "Request completed",
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", rw.StatusCode),
			slog.Duration("latency", duration),
			slog.String("ip", r.RemoteAddr),
		)
	})
}

// 3. Recovery Middleware
func Recovery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				log := logger.WithRequestID(r.Context(), requestLogger())
				log.ErrorContext(r.Context(), "Request panic recovered",
					slog.Any("error", err),
					slog.String("stack", string(debug.Stack())),
				)
				sentryhook.RecoverAndReport(err)
				response.Error(w, http.StatusInternalServerError, "PANIC_RECOVERY_ERROR", "An unexpected panic crash was intercepted on the server.", nil)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// 4. CORS Middleware
func CORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Request-ID, X-User-ID, X-Trace-ID, X-Hackathon-Token, Mcp-Session-Id, MCP-Protocol-Version, Last-Event-ID")
		// MCP clients read the session id from the initialize response and
		// the OAuth challenge from a 401.
		w.Header().Set("Access-Control-Expose-Headers", "Mcp-Session-Id, WWW-Authenticate")

		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// 5. Timeout Middleware
// TimeoutByPath applies long to requests whose path starts with one of
// longPrefixes (answer generation: retrieval, generation, critic and grounding
// audit are several model calls) and def to everything else.
func TimeoutByPath(def, long time.Duration, longPrefixes ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		short, extended := Timeout(def)(next), Timeout(long)(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			for _, p := range longPrefixes {
				if strings.HasPrefix(r.URL.Path, p) {
					extended.ServeHTTP(w, r)
					return
				}
			}
			short.ServeHTTP(w, r)
		})
	}
}

func Timeout(duration time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// SSE endpoints are long-lived by design: a request deadline
			// would sever the events feed every 30s and cut generation
			// streams mid-answer. Their lifetime is governed by client
			// disconnect (request context cancellation) instead.
			if strings.HasSuffix(r.URL.Path, "/stream") {
				next.ServeHTTP(w, r)
				return
			}

			ctx, cancel := context.WithTimeout(r.Context(), duration)
			defer cancel()

			r = r.WithContext(ctx)

			done := make(chan struct{})
			go func() {
				// This goroutine's stack is invisible to the outer Recovery
				// middleware's deferred recover() — that only guards the
				// goroutine it was declared in. Without its own recover, a
				// panic here (e.g. a malformed-file parser panic) is fatal
				// to the whole process, taking down every in-flight request,
				// not just this one. Confirmed in production: a malformed
				// PDF upload panicked here and crashed/restarted the server.
				defer func() {
					if err := recover(); err != nil {
						log := logger.WithRequestID(r.Context(), requestLogger())
						log.ErrorContext(r.Context(), "Request panic recovered (timeout goroutine)",
							slog.Any("error", err),
							slog.String("stack", string(debug.Stack())),
						)
						sentryhook.RecoverAndReport(err)
						response.Error(w, http.StatusInternalServerError, "PANIC_RECOVERY_ERROR", "An unexpected panic crash was intercepted on the server.", nil)
					}
					close(done)
				}()
				next.ServeHTTP(w, r)
			}()

			select {
			case <-done:
				return
			case <-ctx.Done():
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusGatewayTimeout)
				response.Error(w, http.StatusGatewayTimeout, "REQUEST_TIMEOUT", fmt.Sprintf("Request processing timed out after %v", duration), nil)
			}
		})
	}
}

// 6. Security Headers Middleware
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-XSS-Protection", "1; mode=block")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline';")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains; preload")
		w.Header().Set("Permissions-Policy", "geolocation=(), camera=(), microphone=()")
		next.ServeHTTP(w, r)
	})
}

// 7. Content Type Middleware
func ContentJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		next.ServeHTTP(w, r)
	})
}
