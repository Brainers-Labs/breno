package logger

import (
	"context"
	"log/slog"
	"os"
	"sync"
)

var (
	once sync.Once
	log  *slog.Logger
)

// InitLogger sets up a standardized structured logger using slog
func InitLogger(levelStr, formatStr string) {
	once.Do(func() {
		var level slog.Level
		switch levelStr {
		case "debug":
			level = slog.LevelDebug
		case "info":
			level = slog.LevelInfo
		case "warn":
			level = slog.LevelWarn
		case "error":
			level = slog.LevelError
		default:
			level = slog.LevelInfo
		}

		var handler slog.Handler
		if formatStr == "text" {
			// Human-readable format for local development
			handler = slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
				Level: level,
			})
		} else {
			// Standard production JSON format
			handler = slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
				Level: level,
			})
		}

		log = slog.New(handler)
		slog.SetDefault(log)
	})
}

// Log returns the default structured logger instance
func Log() *slog.Logger {
	if log == nil {
		InitLogger("info", "json")
	}
	return log
}

// Context keys definition
type contextKey string

const RequestIDKey contextKey = "request_id"

// WithRequestID attaches standard RequestID attributes to logs context
func WithRequestID(ctx context.Context, logger *slog.Logger) *slog.Logger {
	if reqID, ok := ctx.Value(RequestIDKey).(string); ok {
		return logger.With("request_id", reqID)
	}
	return logger
}
