package loglevel

import (
	"log/slog"

	"google.golang.org/grpc/codes"
)

// ForCode maps a gRPC status code to the system-log level used for a
// completed movement, so expected caller errors stay visible at warn
// without masking operational failures at error.
// Inputs: the RPC status code. Output: Info for OK; Warn for caller-caused
// codes (Unauthenticated, InvalidArgument, NotFound, AlreadyExists,
// PermissionDenied, FailedPrecondition, Aborted, OutOfRange, Canceled);
// Error for everything else (Unknown, Internal, Unavailable,
// DeadlineExceeded, DataLoss, Unimplemented).
func ForCode(code codes.Code) slog.Level {
	switch code {
	case codes.OK:
		return slog.LevelInfo
	case codes.Unauthenticated,
		codes.InvalidArgument,
		codes.NotFound,
		codes.AlreadyExists,
		codes.PermissionDenied,
		codes.FailedPrecondition,
		codes.Aborted,
		codes.OutOfRange,
		codes.Canceled:
		return slog.LevelWarn
	default:
		return slog.LevelError
	}
}
