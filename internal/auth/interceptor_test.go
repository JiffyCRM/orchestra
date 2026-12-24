package auth

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const validCaller = "11111111-1111-1111-1111-111111111111"

// runInterceptor invokes the interceptor with a canned handler.
// Inputs: ctx and full method. Output: the handler/interceptor error.
func runInterceptor(ctx context.Context, method string) error {
	_, err := UnaryServerInterceptor()(ctx, nil, &grpc.UnaryServerInfo{FullMethod: method}, func(context.Context, any) (any, error) {
		return nil, nil
	})
	return err
}

// TestInterceptorRejectsBadCallers verifies every malformed x-user-id
// shape is Unauthenticated.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestInterceptorRejectsBadCallers(t *testing.T) {
	cases := map[string]context.Context{
		"no metadata":    context.Background(),
		"empty value":    metadata.NewIncomingContext(context.Background(), metadata.Pairs(MetadataKey, "")),
		"blank value":    metadata.NewIncomingContext(context.Background(), metadata.Pairs(MetadataKey, "   ")),
		"not a uuid":     metadata.NewIncomingContext(context.Background(), metadata.Pairs(MetadataKey, "nope")),
		"nil uuid":       metadata.NewIncomingContext(context.Background(), metadata.Pairs(MetadataKey, "00000000-0000-0000-0000-000000000000")),
		"duplicate keys": metadata.NewIncomingContext(context.Background(), metadata.Pairs(MetadataKey, validCaller, MetadataKey, validCaller)),
	}
	for name, ctx := range cases {
		err := runInterceptor(ctx, "/orchestra.v1.OrchestraService/GetUserProfile")
		require.Error(t, err, name)
		assert.Equal(t, codes.Unauthenticated, status.Code(err), name)
	}
}

// TestInterceptorAcceptsValidCaller verifies a valid UUID reaches the
// handler and is visible via UserIDFromContext.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestInterceptorAcceptsValidCaller(t *testing.T) {
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(MetadataKey, validCaller))
	_, err := UnaryServerInterceptor()(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/orchestra.v1.OrchestraService/GetUserProfile"}, func(ctx context.Context, _ any) (any, error) {
		userID, ok := UserIDFromContext(ctx)
		assert.True(t, ok)
		assert.Equal(t, validCaller, userID.String())
		return nil, nil
	})
	require.NoError(t, err)
}

// TestInterceptorExemptsHealth verifies health checks need no caller ID.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestInterceptorExemptsHealth(t *testing.T) {
	err := runInterceptor(context.Background(), "/grpc.health.v1.Health/Check")
	require.NoError(t, err)
}

// TestInterceptorExemptsEnsureUser verifies EnsureUser needs no caller ID
// (sign-in has no session yet) while other movements still require one.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestInterceptorExemptsEnsureUser(t *testing.T) {
	err := runInterceptor(context.Background(), "/orchestra.v1.OrchestraService/EnsureUser")
	require.NoError(t, err)

	err = runInterceptor(context.Background(), "/orchestra.v1.OrchestraService/CreateOrganizationWithDefaults")
	require.Error(t, err)
	assert.Equal(t, codes.Unauthenticated, status.Code(err))
}
