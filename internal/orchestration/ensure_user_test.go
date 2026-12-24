package orchestration

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	identityv1 "github.com/JiffyCRM/orchestra/api/identity/v1"
	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	userv1 "github.com/JiffyCRM/orchestra/api/user/v1"
)

// ensureReq builds a baseline EnsureUser request.
func ensureReq() *orchestrav1.EnsureUserRequest {
	return &orchestrav1.EnsureUserRequest{
		Provider:        "google",
		ProviderSubject: "sub-1",
		Email:           "ada@example.com",
		Name:            "Ada",
		AvatarUrl:       "https://example.invalid/a.png",
	}
}

// TestEnsureUserCreatesProfileWhenAbsent verifies the full sequence for
// a new user: identity (no caller metadata) → profile absent → upsert
// with the resolved id synthesized as downstream x-user-id.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestEnsureUserCreatesProfileWhenAbsent(t *testing.T) {
	identities := &FakeIdentityReader{User: &identityv1.User{Id: TargetID}}
	users := &FakeUserReader{
		Err:        status.Error(codes.NotFound, "no profile"),
		UpsertUserResp: &userv1.User{InternalId: TargetID, Name: "Ada"},
	}
	svc := New(users, &FakeMembershipReader{}, &FakeEntityReader{}, &FakeRecordReader{}, identities, TestLogger(), time.Second)

	resp, err := svc.EnsureUser(context.Background(), ensureReq())
	require.NoError(t, err)
	assert.Equal(t, TargetID, resp.GetUserId())
	assert.True(t, resp.GetProfileCreated())
	assert.False(t, resp.GetProfileExisted())
	assert.False(t, identities.GotMetadata, "identity leg must not send caller metadata")
	assert.Equal(t, 1, users.UpsertCalls)
	assert.Equal(t, TargetID, users.GotUpsertCallerID, "resolved id synthesized as x-user-id")
	assert.Equal(t, TargetID, users.GotUpsertID)
	assert.Equal(t, "Ada", users.GotUpsertName)
}

// TestEnsureUserDoesNotOverwriteExistingProfile verifies an existing
// profile is detected and left untouched (no clobber on re-sign-in).
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestEnsureUserDoesNotOverwriteExistingProfile(t *testing.T) {
	identities := &FakeIdentityReader{User: &identityv1.User{Id: TargetID}}
	users := &FakeUserReader{User: &userv1.User{InternalId: TargetID, Name: "Edited Name"}}
	svc := New(users, &FakeMembershipReader{}, &FakeEntityReader{}, &FakeRecordReader{}, identities, TestLogger(), time.Second)

	resp, err := svc.EnsureUser(context.Background(), ensureReq())
	require.NoError(t, err)
	assert.True(t, resp.GetProfileExisted())
	assert.False(t, resp.GetProfileCreated())
	assert.Equal(t, 0, users.UpsertCalls)
}

// TestEnsureUserNoNameSkipsProfile verifies no profile handling when the
// OAuth identity carries no display name.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestEnsureUserNoNameSkipsProfile(t *testing.T) {
	identities := &FakeIdentityReader{User: &identityv1.User{Id: TargetID}}
	users := &FakeUserReader{}
	svc := New(users, &FakeMembershipReader{}, &FakeEntityReader{}, &FakeRecordReader{}, identities, TestLogger(), time.Second)

	req := ensureReq()
	req.Name = ""
	resp, err := svc.EnsureUser(context.Background(), req)
	require.NoError(t, err)
	assert.Equal(t, TargetID, resp.GetUserId())
	assert.Equal(t, 0, users.Calls)
	assert.Equal(t, 0, users.UpsertCalls)
}

// TestEnsureUserIdentityErrorPassthrough verifies identity failures fail
// the RPC and no profile leg runs.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestEnsureUserIdentityErrorPassthrough(t *testing.T) {
	identities := &FakeIdentityReader{Err: status.Error(codes.InvalidArgument, "bad email")}
	users := &FakeUserReader{}
	svc := New(users, &FakeMembershipReader{}, &FakeEntityReader{}, &FakeRecordReader{}, identities, TestLogger(), time.Second)

	_, err := svc.EnsureUser(context.Background(), ensureReq())
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Equal(t, 0, users.Calls)
	assert.Equal(t, 0, users.UpsertCalls)
}

// TestEnsureUserProfileFailuresDegrade verifies GetUser non-NotFound
// errors and UpsertUser errors still return the identity (best-effort
// profile, sign-in proceeds).
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestEnsureUserProfileFailuresDegrade(t *testing.T) {
	identities := &FakeIdentityReader{User: &identityv1.User{Id: TargetID}}

	users := &FakeUserReader{Err: status.Error(codes.Unavailable, "down")}
	svc := New(users, &FakeMembershipReader{}, &FakeEntityReader{}, &FakeRecordReader{}, identities, TestLogger(), time.Second)
	resp, err := svc.EnsureUser(context.Background(), ensureReq())
	require.NoError(t, err)
	assert.Equal(t, TargetID, resp.GetUserId())
	assert.False(t, resp.GetProfileCreated())
	assert.Equal(t, 0, users.UpsertCalls)

	users = &FakeUserReader{
		Err:       status.Error(codes.NotFound, "absent"),
		UpsertErr: status.Error(codes.Internal, "boom"),
	}
	svc = New(users, &FakeMembershipReader{}, &FakeEntityReader{}, &FakeRecordReader{}, identities, TestLogger(), time.Second)
	resp, err = svc.EnsureUser(context.Background(), ensureReq())
	require.NoError(t, err)
	assert.False(t, resp.GetProfileCreated(), "identity without profile is accepted")
}

// TestEnsureUserInvalidIdentityRejected verifies empty identity fields
// are rejected before any downstream call.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestEnsureUserInvalidIdentityRejected(t *testing.T) {
	identities := &FakeIdentityReader{}
	svc := New(&FakeUserReader{}, &FakeMembershipReader{}, &FakeEntityReader{}, &FakeRecordReader{}, identities, TestLogger(), time.Second)

	_, err := svc.EnsureUser(context.Background(), &orchestrav1.EnsureUserRequest{Provider: "google"})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Equal(t, 0, identities.Calls)
}
