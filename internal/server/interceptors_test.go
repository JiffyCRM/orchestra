package server

import (
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/JiffyCRM/orchestra/internal/loglevel"
	"github.com/JiffyCRM/orchestra/internal/testutil"
)

// runLoggingInterceptor runs one request through loggingInterceptor with a
// handler returning handlerErr.
// Inputs: method name and the handler error. Output: the captured records.
func runLoggingInterceptor(t *testing.T, method string, handlerErr error) []slog.Record {
	t.Helper()
	collector := testutil.NewLogCollector()
	_, err := loggingInterceptor(slog.New(collector))(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: method}, func(context.Context, any) (any, error) {
		return nil, handlerErr
	})
	assert.Equal(t, handlerErr, err, "handler result must pass through unchanged")
	return collector.Records()
}

// TestLoggingInterceptorLevels verifies per-request system-log levels:
// info on success, warn on caller-caused codes, error on operational
// codes, trace for successful health checks.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestLoggingInterceptorLevels(t *testing.T) {
	cases := []struct {
		name   string
		method string
		err    error
		level  slog.Level
	}{
		{name: "ok", method: "/orchestra.v1.OrchestraService/GetUserProfile", err: nil, level: slog.LevelInfo},
		{name: "health ok", method: "/grpc.health.v1.Health/Check", err: nil, level: loglevel.Trace},
		{name: "not found", method: "/orchestra.v1.OrchestraService/GetUserProfile", err: status.Error(codes.NotFound, "x"), level: slog.LevelWarn},
		{name: "unauthenticated", method: "/orchestra.v1.OrchestraService/GetUserProfile", err: status.Error(codes.Unauthenticated, "x"), level: slog.LevelWarn},
		{name: "internal", method: "/orchestra.v1.OrchestraService/GetUserProfile", err: status.Error(codes.Internal, "x"), level: slog.LevelError},
		{name: "unavailable", method: "/orchestra.v1.OrchestraService/GetUserProfile", err: status.Error(codes.Unavailable, "x"), level: slog.LevelError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			records := runLoggingInterceptor(t, tc.method, tc.err)
			requests := testutil.Find(records, "gRPC request")
			require.Len(t, requests, 1)
			assert.Equal(t, tc.level, requests[0].Level)
			assert.NotEmpty(t, testutil.Attr(requests[0], "request_id"))
			assert.Equal(t, tc.method, testutil.Attr(requests[0], "method"))
			assert.Equal(t, status.Code(tc.err).String(), testutil.Attr(requests[0], "code"))
			assert.NotEmpty(t, testutil.Attr(requests[0], "duration_ms"))
		})
	}
}

// TestRecoveryInterceptor converts a handler panic to an Internal error
// logged at error.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestRecoveryInterceptor(t *testing.T) {
	collector := testutil.NewLogCollector()
	_, err := recoveryInterceptor(slog.New(collector))(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/x"}, func(context.Context, any) (any, error) {
		panic("boom")
	})
	require.Error(t, err)
	assert.Equal(t, codes.Internal, status.Code(err))

	records := testutil.Find(collector.Records(), "panic in gRPC handler")
	require.Len(t, records, 1)
	assert.Equal(t, slog.LevelError, records[0].Level)
}
