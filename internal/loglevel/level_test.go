package loglevel

import (
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestParse verifies every accepted LOG_LEVEL value and rejection of
// unknown values.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestParse(t *testing.T) {
	cases := []struct {
		raw  string
		want slog.Level
		ok   bool
	}{
		{raw: "", want: slog.LevelInfo, ok: true},
		{raw: "info", want: slog.LevelInfo, ok: true},
		{raw: "TRACE", want: Trace, ok: true},
		{raw: " debug ", want: slog.LevelDebug, ok: true},
		{raw: "warn", want: slog.LevelWarn, ok: true},
		{raw: "warning", want: slog.LevelWarn, ok: true},
		{raw: "error", want: slog.LevelError, ok: true},
		{raw: "verbose", ok: false},
	}
	for _, tc := range cases {
		got, err := Parse(tc.raw)
		if !tc.ok {
			require.Error(t, err, "raw=%q", tc.raw)
			continue
		}
		require.NoError(t, err, "raw=%q", tc.raw)
		assert.Equal(t, tc.want, got, "raw=%q", tc.raw)
	}

	assert.Less(t, Trace, slog.LevelDebug, "trace must be more verbose than debug")
}
