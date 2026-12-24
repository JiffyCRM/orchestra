package loglevel

import (
	"io"
	"log/slog"
)

// NewLogger creates the process system logger: JSON to w at the given
// minimum level, with the custom Trace level rendered as "TRACE" (slog's
// default rendering of level -8 would be the unreadable "DEBUG-4").
// Inputs: destination writer and minimum level (from Parse). Output: the
// configured logger (also suitable as slog.Default).
func NewLogger(w io.Writer, level slog.Level) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if a.Key == slog.LevelKey {
				if lvl, ok := a.Value.Any().(slog.Level); ok {
					if name, ok := levelNames[lvl]; ok {
						a.Value = slog.StringValue(name)
					}
				}
			}
			return a
		},
	}))
}

// levelNames maps the levels Orchestra emits to their display names.
var levelNames = map[slog.Level]string{
	Trace:           "TRACE",
	slog.LevelDebug: "DEBUG",
	slog.LevelInfo:  "INFO",
	slog.LevelWarn:  "WARN",
	slog.LevelError: "ERROR",
}
