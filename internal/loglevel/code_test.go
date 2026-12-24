package loglevel

import (
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/codes"
)

// TestForCode verifies the code-to-level mapping for every gRPC code.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestForCode(t *testing.T) {
	assert.Equal(t, slog.LevelInfo, ForCode(codes.OK))

	for _, code := range []codes.Code{
		codes.Unauthenticated,
		codes.InvalidArgument,
		codes.NotFound,
		codes.AlreadyExists,
		codes.PermissionDenied,
		codes.FailedPrecondition,
		codes.Aborted,
		codes.OutOfRange,
		codes.Canceled,
	} {
		assert.Equal(t, slog.LevelWarn, ForCode(code), "code=%s", code)
	}

	for _, code := range []codes.Code{
		codes.Unknown,
		codes.Internal,
		codes.Unavailable,
		codes.DeadlineExceeded,
		codes.DataLoss,
		codes.Unimplemented,
	} {
		assert.Equal(t, slog.LevelError, ForCode(code), "code=%s", code)
	}
}
