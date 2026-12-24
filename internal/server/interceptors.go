package server

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/JiffyCRM/orchestra/internal/loglevel"
)

// recoveryInterceptor converts handler panics to Internal errors.
// Inputs: the standard interceptor arguments. Output: the handler result,
// or Internal after logging the panic.
func recoveryInterceptor(logger *slog.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.Error("panic in gRPC handler", "method", info.FullMethod, "panic", recovered)
				err = status.Error(codes.Internal, "internal error")
			}
		}()
		return handler(ctx, req)
	}
}

const healthMethodPrefix = "/grpc.health.v1.Health/"

// loggingInterceptor writes one local system log line per request with a
// fresh request_id, method, status code, and duration. Level follows
// loglevel.ForCode: info on success, warn for caller-caused codes, error
// for operational codes; successful health checks are demoted to trace so
// polling does not drown request logs. This is Orchestra's system/debug
// logging (slog); it never calls the audit log service.
// Inputs: the standard interceptor arguments. Output: the handler result,
// unchanged.
func loggingInterceptor(logger *slog.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()
		requestID := uuid.NewString()
		resp, err := handler(ctx, req)
		duration := time.Since(start)
		code := status.Code(err)

		level := loglevel.ForCode(code)
		if level == slog.LevelInfo && strings.HasPrefix(info.FullMethod, healthMethodPrefix) {
			level = loglevel.Trace
		}
		logger.Log(ctx, level, "gRPC request",
			"request_id", requestID,
			"method", info.FullMethod,
			"code", code.String(),
			"duration_ms", duration.Milliseconds(),
		)
		return resp, err
	}
}
