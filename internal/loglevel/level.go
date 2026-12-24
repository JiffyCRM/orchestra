// Package loglevel defines Orchestra's local system-logging levels.
//
// System/debug logging is owned by this process via slog (stdout JSON) and
// is deliberately separate from the business audit log service: nothing in
// this package writes audit entries, and log.AppendLog is never called
// here (reads produce none, and v1 writes none either). Developers debug a
// movement by running with LOG_LEVEL=trace (per-call detail) or debug
// (per-movement timing), reading warn for expected caller errors, and
// error for downstream/operational failures.
package loglevel

import (
	"fmt"
	"log/slog"
	"strings"
)

// Trace is the most verbose level (below slog.LevelDebug): one record per
// downstream movement, emitted before the call is made.
const Trace slog.Level = -8

// Parse converts a LOG_LEVEL string to an slog Level.
// Input: raw env value (case-insensitive); "" means info. Accepted:
// trace, debug, info, warn/warning, error.
// Output: the level, or an error naming the accepted values.
func Parse(raw string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "info":
		return slog.LevelInfo, nil
	case "trace":
		return Trace, nil
	case "debug":
		return slog.LevelDebug, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return slog.LevelInfo, fmt.Errorf("LOG_LEVEL must be one of trace, debug, info, warn, error")
	}
}
