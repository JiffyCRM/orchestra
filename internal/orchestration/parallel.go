package orchestration

import (
	"context"
	"sync"
)

// movementCall is one independent leg of a fan-out movement: it runs
// concurrently with the other legs and must only write results it alone
// owns (read them after runIndependent returns).
type movementCall struct {
	name string
	run  func(ctx context.Context) error
}

// runIndependent runs every call concurrently (one goroutine per call,
// joined with a sync.WaitGroup) and returns the first error received, if
// any. The first failure cancels the context given to sibling legs so
// they can stop early. This is the plan's parallelism policy in code:
// no edge between legs → concurrent; dependent legs stay sequential in
// the caller (never invent temporary IDs to force parallelism).
//
// Inputs: ctx (callers apply the downstream timeout) and the legs.
// Output: nil when every leg succeeds, otherwise the earliest leg error
// (already logged by the leg itself).
func runIndependent(ctx context.Context, calls ...movementCall) error {
	return runBounded(ctx, len(calls), calls)
}

// runBounded is runIndependent with at most limit legs executing at once
// (limit <= 0 means unbounded). Used for batched profile resolution,
// where the leg count is data-dependent and must not fan out unboundedly
// against the user service. Goroutines block acquiring a slot (or exit
// on ctx cancel) rather than calling downstream beyond the limit.
// Inputs: ctx, limit, and legs. Output: first leg error, or nil.
func runBounded(ctx context.Context, limit int, calls []movementCall) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	sem := make(chan struct{}, max(limit, 1))
	errCh := make(chan error, len(calls))
	var wg sync.WaitGroup
	for _, call := range calls {
		wg.Add(1)
		go func(call movementCall) {
			defer wg.Done()
			if limit > 0 {
				select {
				case sem <- struct{}{}:
					defer func() { <-sem }()
				case <-ctx.Done():
					errCh <- ctx.Err()
					return
				}
			}
			if err := call.run(ctx); err != nil {
				errCh <- err
				cancel()
			}
		}(call)
	}
	wg.Wait()
	close(errCh)

	for err := range errCh {
		if err != nil {
			return err
		}
	}
	return nil
}
