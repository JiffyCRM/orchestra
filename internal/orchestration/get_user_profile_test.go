package orchestration

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	userv1 "github.com/JiffyCRM/orchestra/api/user/v1"
)

// TestGetUserProfileMapsAndForwards verifies field mapping and that the
// caller identity is forwarded unchanged while the target may differ.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetUserProfileMapsAndForwards(t *testing.T) {
	users := &FakeUserReader{user: &userv1.User{
		InternalId: TargetID,
		Name:       "Ada",
		AvatarUrl:  "https://example.invalid/a.png",
	}}
	svc := New(users, &FakeMembershipReader{}, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	resp, err := RunThroughAuth(IncomingCtx(CallerID), MethodGet, func(ctx context.Context, _ any) (any, error) {
		return svc.GetUserProfile(ctx, &orchestrav1.GetUserProfileRequest{InternalId: TargetID})
	})
	require.NoError(t, err)
	profile := resp.(*orchestrav1.GetUserProfileResponse).GetProfile()
	assert.Equal(t, TargetID, profile.GetInternalId())
	assert.Equal(t, "Ada", profile.GetName())
	assert.Equal(t, "https://example.invalid/a.png", profile.GetAvatarUrl())
	assert.Equal(t, CallerID, users.GotCallerID, "caller x-user-id forwarded unchanged")
	assert.Equal(t, TargetID, users.gotTarget)
	assert.Equal(t, 1, users.Calls)
}

// TestGetUserProfileDownstreamErrorPassthrough verifies downstream status
// codes are not collapsed (the UI onboarding gate depends on NotFound).
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetUserProfileDownstreamErrorPassthrough(t *testing.T) {
	users := &FakeUserReader{err: status.Error(codes.NotFound, "no profile")}
	svc := New(users, &FakeMembershipReader{}, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	_, err := RunThroughAuth(IncomingCtx(CallerID), MethodGet, func(ctx context.Context, _ any) (any, error) {
		return svc.GetUserProfile(ctx, &orchestrav1.GetUserProfileRequest{InternalId: TargetID})
	})
	require.Error(t, err)
	assert.Equal(t, codes.NotFound, status.Code(err))
}

// TestGetUserProfileInvalidTarget verifies a malformed internal_id is
// rejected before any downstream call.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetUserProfileInvalidTarget(t *testing.T) {
	users := &FakeUserReader{}
	svc := New(users, &FakeMembershipReader{}, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	_, err := RunThroughAuth(IncomingCtx(CallerID), MethodGet, func(ctx context.Context, _ any) (any, error) {
		return svc.GetUserProfile(ctx, &orchestrav1.GetUserProfileRequest{InternalId: "not-a-uuid"})
	})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Equal(t, 0, users.Calls)
}

// TestMissingCallerRejected verifies the auth interceptor rejects requests
// without x-user-id metadata and the downstream is never called.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestMissingCallerRejected(t *testing.T) {
	users := &FakeUserReader{}
	svc := New(users, &FakeMembershipReader{}, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	_, err := RunThroughAuth(IncomingCtx(""), MethodGet, func(ctx context.Context, _ any) (any, error) {
		return svc.GetUserProfile(ctx, &orchestrav1.GetUserProfileRequest{InternalId: TargetID})
	})
	require.Error(t, err)
	assert.Equal(t, codes.Unauthenticated, status.Code(err))
	assert.Equal(t, 0, users.Calls)
}

// TestEveryDownstreamCodePassesThroughGetUserProfile verifies the
// user.GetUser movement preserves every downstream status code.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestEveryDownstreamCodePassesThroughGetUserProfile(t *testing.T) {
	for _, code := range PassthroughCodes {
		t.Run(code.String(), func(t *testing.T) {
			users := &FakeUserReader{err: status.Error(code, "downstream")}
			svc := New(users, &FakeMembershipReader{}, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

			_, err := RunThroughAuth(IncomingCtx(CallerID), MethodGet, func(ctx context.Context, _ any) (any, error) {
				return svc.GetUserProfile(ctx, &orchestrav1.GetUserProfileRequest{InternalId: TargetID})
			})
			require.Error(t, err)
			assert.Equal(t, code, status.Code(err))
			assert.Equal(t, 1, users.Calls)
		})
	}
}

// TestGetUserProfileInvalidTargetsRejected verifies empty, malformed, and
// nil-UUID targets are rejected before any downstream movement.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetUserProfileInvalidTargetsRejected(t *testing.T) {
	for _, target := range []string{"", "   ", "not-a-uuid", "00000000-0000-0000-0000-000000000000"} {
		users := &FakeUserReader{}
		svc := New(users, &FakeMembershipReader{}, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

		_, err := RunThroughAuth(IncomingCtx(CallerID), MethodGet, func(ctx context.Context, _ any) (any, error) {
			return svc.GetUserProfile(ctx, &orchestrav1.GetUserProfileRequest{InternalId: target})
		})
		require.Error(t, err, "target=%q", target)
		assert.Equal(t, codes.InvalidArgument, status.Code(err), "target=%q", target)
		assert.Equal(t, 0, users.Calls, "target=%q must not reach downstream", target)
	}
}

// TestGetUserProfileMissingCallerByService verifies a direct handler call
// without an authenticated caller context is Unauthenticated (defense in
// depth when the interceptor is bypassed).
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetUserProfileMissingCallerByService(t *testing.T) {
	users := &FakeUserReader{}
	svc := New(users, &FakeMembershipReader{}, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	_, err := svc.GetUserProfile(context.Background(), &orchestrav1.GetUserProfileRequest{InternalId: TargetID})
	require.Error(t, err)
	assert.Equal(t, codes.Unauthenticated, status.Code(err))
	assert.Equal(t, 0, users.Calls)
}

// TestGetUserProfileNilResponseInternal verifies an empty (nil, nil)
// downstream reply surfaces as Internal.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetUserProfileNilResponseInternal(t *testing.T) {
	svc := New(&FakeUserReader{}, &FakeMembershipReader{}, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	_, err := RunThroughAuth(IncomingCtx(CallerID), MethodGet, func(ctx context.Context, _ any) (any, error) {
		return svc.GetUserProfile(ctx, &orchestrav1.GetUserProfileRequest{InternalId: TargetID})
	})
	require.Error(t, err)
	assert.Equal(t, codes.Internal, status.Code(err))
}

// TestGetUserProfileDownstreamTimeout verifies a downstream exceeding
// DOWNSTREAM_TIMEOUT surfaces DeadlineExceeded.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetUserProfileDownstreamTimeout(t *testing.T) {
	users := &FakeUserReader{block: true}
	svc := New(users, &FakeMembershipReader{}, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), 20*time.Millisecond)

	_, err := RunThroughAuth(IncomingCtx(CallerID), MethodGet, func(ctx context.Context, _ any) (any, error) {
		return svc.GetUserProfile(ctx, &orchestrav1.GetUserProfileRequest{InternalId: TargetID})
	})
	require.Error(t, err)
	assert.Equal(t, codes.DeadlineExceeded, status.Code(err))
}
