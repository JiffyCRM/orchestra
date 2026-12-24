package server

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/JiffyCRM/orchestra/internal/clients"
	"github.com/JiffyCRM/orchestra/internal/loglevel"
	"github.com/JiffyCRM/orchestra/internal/testutil"
)

// fakeHealthChecker is a clients.HealthChecker with a canned result.
type fakeHealthChecker struct{ err error }

// Healthy returns the canned error.
// Input: ctx (ignored). Output: the canned error (nil = healthy).
func (f fakeHealthChecker) Healthy(context.Context) error { return f.err }

// TestHealthLoopGatesServingOnDownstreams verifies RunHealthLoop reports
// SERVING only when every checker passes, NOT_SERVING otherwise, logging
// failures at warn and passes at trace.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestHealthLoopGatesServingOnDownstreams(t *testing.T) {
	runOnce := func(t *testing.T, checkers []clients.HealthChecker) (*testutil.LogCollector, healthpb.HealthCheckResponse_ServingStatus) {
		t.Helper()
		collector := testutil.NewLogCollector()
		healthServer := health.NewServer()
		healthServer.SetServingStatus("", healthpb.HealthCheckResponse_NOT_SERVING)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			defer close(done)
			RunHealthLoop(ctx, healthServer, checkers, slog.New(collector), time.Hour)
		}()
		// The loop checks immediately, then blocks on the ticker. Read the
		// status before cancel: shutdown clears serving status.
		require.Eventually(t, func() bool {
			return len(testutil.Find(collector.Records(), "downstream health check passed")) > 0 ||
				len(testutil.Find(collector.Records(), "downstream health check failed")) > 0
		}, 2*time.Second, 10*time.Millisecond)
		resp, err := healthServer.Check(context.Background(), &healthpb.HealthCheckRequest{})
		require.NoError(t, err)
		serving := resp.GetStatus()
		cancel()
		<-done
		return collector, serving
	}

	collector, serving := runOnce(t, []clients.HealthChecker{fakeHealthChecker{err: nil}, fakeHealthChecker{err: nil}})
	assert.Equal(t, healthpb.HealthCheckResponse_SERVING, serving)
	passed := testutil.Find(collector.Records(), "downstream health check passed")
	require.NotEmpty(t, passed)
	assert.Equal(t, loglevel.Trace, passed[0].Level)

	collector, serving = runOnce(t, []clients.HealthChecker{fakeHealthChecker{err: nil}, fakeHealthChecker{err: errors.New("down")}})
	assert.Equal(t, healthpb.HealthCheckResponse_NOT_SERVING, serving)
	failedRecords := testutil.Find(collector.Records(), "downstream health check failed")
	require.NotEmpty(t, failedRecords)
	assert.Equal(t, slog.LevelWarn, failedRecords[0].Level)
}
