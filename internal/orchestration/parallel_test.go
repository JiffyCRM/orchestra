package orchestration

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRunIndependentConcurrent verifies legs actually overlap: each leg
// blocks until every leg has started, which only completes when they run
// in parallel goroutines.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestRunIndependentConcurrent(t *testing.T) {
	barrier := newBarrier(3)
	calls := make([]movementCall, 0, 3)
	for range 3 {
		calls = append(calls, movementCall{
			name: "leg",
			run: func(ctx context.Context) error {
				return barrier.wait(ctx)
			},
		})
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	require.NoError(t, runIndependent(ctx, calls...))
	assert.Equal(t, int32(3), atomic.LoadInt32(&barrier.entered))
}

// TestRunIndependentFirstErrorCancelsSiblings verifies the first leg
// error is returned and sibling legs observe context cancellation. The
// failing leg waits until the sibling is inside its run func, making the
// cancellation observation deterministic.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestRunIndependentFirstErrorCancelsSiblings(t *testing.T) {
	sentinel := errors.New("leg failed")
	started := make(chan struct{})
	siblingCancelled := make(chan struct{})
	var startOnce, cancelOnce sync.Once

	err := runIndependent(context.Background(),
		movementCall{name: "wait", run: func(ctx context.Context) error {
			startOnce.Do(func() { close(started) })
			<-ctx.Done()
			cancelOnce.Do(func() { close(siblingCancelled) })
			return ctx.Err()
		}},
		movementCall{name: "fail", run: func(context.Context) error {
			<-started
			return sentinel
		}},
	)
	require.ErrorIs(t, err, sentinel)
	select {
	case <-siblingCancelled:
	default:
		t.Fatal("sibling leg was not cancelled")
	}
}

// TestRunIndependentEmpty verifies zero legs is a no-op success.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestRunIndependentEmpty(t *testing.T) {
	assert.NoError(t, runIndependent(context.Background()))
}

// barrier releases all waiters once parties callers have arrived.
type barrier struct {
	parties int32
	entered int32
	release chan struct{}
	once    sync.Once
}

// newBarrier creates a barrier for the given number of parties.
// Input: party count. Output: the barrier.
func newBarrier(parties int32) *barrier {
	return &barrier{parties: parties, release: make(chan struct{})}
}

// wait blocks until all parties arrive or ctx ends.
// Inputs: ctx. Output: nil on release, ctx err otherwise (as a plain error).
func (b *barrier) wait(ctx context.Context) error {
	if atomic.AddInt32(&b.entered, 1) == b.parties {
		b.once.Do(func() { close(b.release) })
	}
	select {
	case <-b.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
