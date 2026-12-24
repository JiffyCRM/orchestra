package clients

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeChecker is a HealthChecker with a canned result.
type fakeChecker struct{ err error }

// Healthy returns the canned error.
// Input: ctx (ignored). Output: the canned error (nil = healthy).
func (f fakeChecker) Healthy(context.Context) error { return f.err }

// TestCheckHealth verifies concurrent checking: nil only when every
// downstream is healthy, the first failure otherwise.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestCheckHealth(t *testing.T) {
	require.NoError(t, CheckHealth(context.Background(), nil))
	require.NoError(t, CheckHealth(context.Background(), []HealthChecker{
		fakeChecker{err: nil}, fakeChecker{err: nil},
	}))

	errDown := errors.New("down")
	err := CheckHealth(context.Background(), []HealthChecker{
		fakeChecker{err: nil}, fakeChecker{err: errDown},
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, errDown)
}
