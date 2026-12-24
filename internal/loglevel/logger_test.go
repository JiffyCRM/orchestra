package loglevel

import (
	"bytes"
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNewLoggerRendersLevelNames verifies the custom TRACE level renders
// by name and each standard level keeps its name in JSON output.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestNewLoggerRendersLevelNames(t *testing.T) {
	var buf bytes.Buffer
	logger := NewLogger(&buf, Trace)
	ctx := context.Background()
	logger.Log(ctx, Trace, "at trace")
	logger.Log(ctx, slog.LevelDebug, "at debug")
	logger.Log(ctx, slog.LevelInfo, "at info")
	logger.Log(ctx, slog.LevelWarn, "at warn")
	logger.Log(ctx, slog.LevelError, "at error")

	out := buf.String()
	for _, level := range []string{"TRACE", "DEBUG", "INFO", "WARN", "ERROR"} {
		assert.Contains(t, out, `"level":"`+level+`"`)
	}
	assert.NotContains(t, out, "DEBUG-4")
}

// TestNewLoggerFiltersBelowLevel verifies records below the configured
// minimum (trace/debug under info) are dropped.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestNewLoggerFiltersBelowLevel(t *testing.T) {
	var buf bytes.Buffer
	logger := NewLogger(&buf, slog.LevelInfo)
	ctx := context.Background()
	logger.Log(ctx, Trace, "hidden trace")
	logger.Log(ctx, slog.LevelDebug, "hidden debug")
	logger.Log(ctx, slog.LevelInfo, "visible info")

	out := buf.String()
	assert.NotContains(t, out, "hidden trace")
	assert.NotContains(t, out, "hidden debug")
	assert.Contains(t, out, "visible info")
	require.False(t, logger.Enabled(ctx, Trace))
	require.True(t, logger.Enabled(ctx, slog.LevelInfo))
}
