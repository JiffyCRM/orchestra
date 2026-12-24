package auth

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/metadata"

	"github.com/google/uuid"
)

// TestUserIDFromContext verifies absent and nil-typed contexts report no
// caller.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestUserIDFromContext(t *testing.T) {
	_, ok := UserIDFromContext(context.Background())
	assert.False(t, ok)

	ctx := context.WithValue(context.Background(), userIDKey{}, uuid.Nil)
	_, ok = UserIDFromContext(ctx)
	assert.False(t, ok)
}

// TestOutgoingContext verifies the caller identity is forwarded unchanged,
// and absent callers leave the context without outgoing metadata.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestOutgoingContext(t *testing.T) {
	caller := uuid.MustParse(validCaller)
	ctx := context.WithValue(context.Background(), userIDKey{}, caller)

	out := OutgoingContext(ctx)
	md, ok := metadata.FromOutgoingContext(out)
	require.True(t, ok)
	assert.Equal(t, []string{validCaller}, md.Get(MetadataKey))

	_, ok = metadata.FromOutgoingContext(OutgoingContext(context.Background()))
	assert.False(t, ok)
}
