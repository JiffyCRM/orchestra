package clients

import (
	"context"
	"fmt"
	"sync"

	"google.golang.org/grpc"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

// HealthChecker is implemented by each downstream client wrapper used for
// readiness checks.
// Input: a context with a deadline. Output: nil when the downstream reports
// SERVING, an error otherwise.
type HealthChecker interface {
	Healthy(ctx context.Context) error
}

// healthClient adapts a gRPC health stub to HealthChecker.
type healthClient struct {
	stub healthpb.HealthClient
}

// Healthy reports whether the downstream health service returns SERVING.
// Input: ctx (callers apply a short timeout). Output: nil if SERVING, an
// error describing the failure otherwise.
func (h healthClient) Healthy(ctx context.Context) error {
	resp, err := h.stub.Check(ctx, &healthpb.HealthCheckRequest{})
	if err != nil {
		return err
	}
	if resp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		return fmt.Errorf("downstream status %s", resp.GetStatus())
	}
	return nil
}

// healthConnHealth is a HealthChecker backed by a Health stub on conn.
func healthStub(conn grpc.ClientConnInterface) HealthChecker {
	return healthClient{stub: healthpb.NewHealthClient(conn)}
}

// HealthCheckers returns one HealthChecker per downstream connection so the
// server health loop can gate readiness on downstream availability.
// Input: none. Output: checkers for the user and membership services, in
// that order.
func (c *Clients) HealthCheckers() []HealthChecker {
	checkers := make([]HealthChecker, 0, len(c.conns))
	for _, conn := range c.conns {
		checkers = append(checkers, healthStub(conn))
	}
	return checkers
}

// CheckHealth runs every downstream health check concurrently, one
// goroutine per checker joined with a sync.WaitGroup — checkers are
// independent, so they never wait on each other.
// Input: ctx (callers apply a short timeout). Output: the first failure
// recorded, or nil when every downstream reports SERVING.
func CheckHealth(ctx context.Context, checkers []HealthChecker) error {
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	for _, checker := range checkers {
		wg.Add(1)
		go func(checker HealthChecker) {
			defer wg.Done()
			if err := checker.Healthy(ctx); err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
			}
		}(checker)
	}
	wg.Wait()
	return firstErr
}
