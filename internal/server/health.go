package server

import (
	"context"
	"log/slog"
	"time"

	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/JiffyCRM/orchestra/internal/clients"
	"github.com/JiffyCRM/orchestra/internal/loglevel"
)

// RunHealthLoop periodically gates readiness on downstream health: Orchestra
// reports SERVING only while every downstream checker passes.
// Inputs: ctx for shutdown, the health server, downstream checkers, the
// logger, and the poll interval. Output: none; returns when ctx is done.
func RunHealthLoop(ctx context.Context, healthServer *health.Server, checkers []clients.HealthChecker, logger *slog.Logger, interval time.Duration) {
	check := func() {
		checkCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if err := clients.CheckHealth(checkCtx, checkers); err != nil {
			healthServer.SetServingStatus("", healthpb.HealthCheckResponse_NOT_SERVING)
			logger.Warn("downstream health check failed", "error", err)
			return
		}
		healthServer.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
		logger.Log(ctx, loglevel.Trace, "downstream health check passed")
	}

	check()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			healthServer.Shutdown()
			return
		case <-ticker.C:
			check()
		}
	}
}
