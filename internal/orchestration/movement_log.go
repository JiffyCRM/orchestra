package orchestration

import (
	"context"
	"log/slog"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/JiffyCRM/orchestra/internal/loglevel"
)

// Movement logging is Orchestra's local system/debug logging (slog to
// stdout), separate from the business audit log: no record data, profile
// fields, or payloads are logged — only movement/downstream names, opaque
// IDs, status codes, counts, and durations. Developers run with
// LOG_LEVEL=trace to see each movement start, debug for completions, and
// read warn (caller-caused) / error (operational) failures.

// logMovementStart emits the trace record written before a downstream call.
// Inputs: ctx, the Orchestra movement and downstream names, and extra
// key/value attrs (e.g. target_id). Output: none.
func (s *Service) logMovementStart(ctx context.Context, movement, downstream string, extra ...any) {
	attrs := []any{"movement", movement, "downstream", downstream}
	attrs = append(attrs, extra...)
	s.Logger.Log(ctx, loglevel.Trace, "orchestra downstream call", attrs...)
}

// logMovementSuccess emits the debug record written after a downstream
// call succeeds, with its wall-clock duration.
// Inputs: ctx, movement/downstream names, the call start time, and extra
// key/value attrs (e.g. result_count). Output: none.
func (s *Service) logMovementSuccess(ctx context.Context, movement, downstream string, start time.Time, extra ...any) {
	attrs := []any{
		"movement", movement,
		"downstream", downstream,
		"code", codes.OK.String(),
		"duration_ms", time.Since(start).Milliseconds(),
	}
	attrs = append(attrs, extra...)
	s.Logger.Log(ctx, slog.LevelDebug, "orchestra downstream call completed", attrs...)
}

// logMovementFailure emits the warn/error record for a failed downstream
// call; the level comes from loglevel.ForCode so caller-caused codes are
// warn and operational codes are error. Legs cancelled because a sibling
// failed (ctx done + Canceled) log at trace instead.
// Inputs: ctx, movement/downstream names, the call start time, and the
// downstream error. Output: none.
func (s *Service) logMovementFailure(ctx context.Context, movement, downstream string, start time.Time, err error) {
	code := status.Code(err)
	level := loglevel.ForCode(code)
	// A sibling leg failing cancels this leg's context; that expected
	// cancellation is trace-level noise, not a warn-worthy failure.
	if code == codes.Canceled && ctx.Err() != nil {
		level = loglevel.Trace
	}
	s.Logger.Log(ctx, level, "orchestra downstream call failed",
		"movement", movement,
		"downstream", downstream,
		"code", code.String(),
		"duration_ms", time.Since(start).Milliseconds(),
		"error", err,
	)
}

// logRejected emits the debug record for a request rejected before any
// downstream movement (missing caller or invalid input).
// Inputs: ctx, the movement name, and a short reason token. Output: none.
func (s *Service) logRejected(ctx context.Context, movement, reason string) {
	s.Logger.Log(ctx, slog.LevelDebug, "orchestra request rejected",
		"movement", movement,
		"reason", reason,
	)
}
