package orchestration

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	membershipv1 "github.com/JiffyCRM/orchestra/api/membership/v1"
	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	userv1 "github.com/JiffyCRM/orchestra/api/user/v1"
	"github.com/JiffyCRM/orchestra/internal/loglevel"
	"github.com/JiffyCRM/orchestra/internal/testutil"
)

// TestMovementLoggingSuccess verifies a successful movement logs trace
// (start, with target) then debug (completed, with code+duration), and
// nothing at warn/error.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestMovementLoggingSuccess(t *testing.T) {
	collector := testutil.NewLogCollector()
	users := &FakeUserReader{User: &userv1.User{InternalId: TargetID, Name: "Ada"}}
	svc := New(users, &FakeMembershipReader{}, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, slog.New(collector), time.Second)

	_, err := RunThroughAuth(IncomingCtx(CallerID), MethodGet, func(ctx context.Context, _ any) (any, error) {
		return svc.GetUserProfile(ctx, &orchestrav1.GetUserProfileRequest{InternalId: TargetID})
	})
	require.NoError(t, err)

	records := collector.Records()
	starts := testutil.Find(records, "orchestra downstream call")
	require.Len(t, starts, 1)
	assert.Equal(t, loglevel.Trace, starts[0].Level)
	assert.Equal(t, "GetUserProfile", testutil.Attr(starts[0], "movement"))
	assert.Equal(t, "user.GetUser", testutil.Attr(starts[0], "downstream"))
	assert.Equal(t, TargetID, testutil.Attr(starts[0], "target_id"))

	done := testutil.Find(records, "orchestra downstream call completed")
	require.Len(t, done, 1)
	assert.Equal(t, slog.LevelDebug, done[0].Level)
	assert.Equal(t, codes.OK.String(), testutil.Attr(done[0], "code"))
	assert.NotEmpty(t, testutil.Attr(done[0], "duration_ms"))

	for _, r := range records {
		assert.Less(t, r.Level, slog.LevelWarn, "no warn/error on success: %s", r.Message)
	}
}

// TestMovementLoggingFailureLevels verifies downstream failures log at
// warn for caller-caused codes and error for operational codes, with the
// movement, downstream, and code attrs a developer needs.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestMovementLoggingFailureLevels(t *testing.T) {
	cases := []struct {
		code  codes.Code
		level slog.Level
	}{
		{code: codes.NotFound, level: slog.LevelWarn},
		{code: codes.PermissionDenied, level: slog.LevelWarn},
		{code: codes.Unavailable, level: slog.LevelError},
		{code: codes.Internal, level: slog.LevelError},
		{code: codes.DeadlineExceeded, level: slog.LevelError},
	}
	for _, tc := range cases {
		collector := testutil.NewLogCollector()
		users := &FakeUserReader{Err: status.Error(tc.code, "downstream")}
		svc := New(users, &FakeMembershipReader{}, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, slog.New(collector), time.Second)

		_, err := RunThroughAuth(IncomingCtx(CallerID), MethodGet, func(ctx context.Context, _ any) (any, error) {
			return svc.GetUserProfile(ctx, &orchestrav1.GetUserProfileRequest{InternalId: TargetID})
		})
		require.Error(t, err)

		failed := testutil.Find(collector.Records(), "orchestra downstream call failed")
		require.Len(t, failed, 1, "code=%s", tc.code)
		assert.Equal(t, tc.level, failed[0].Level, "code=%s", tc.code)
		assert.Equal(t, "GetUserProfile", testutil.Attr(failed[0], "movement"))
		assert.Equal(t, "user.GetUser", testutil.Attr(failed[0], "downstream"))
		assert.Equal(t, tc.code.String(), testutil.Attr(failed[0], "code"))
		assert.NotEmpty(t, testutil.Attr(failed[0], "error"))
	}
}

// TestMovementLoggingListSuccess verifies the membership movement logs its
// downstream name and result count at debug.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestMovementLoggingListSuccess(t *testing.T) {
	collector := testutil.NewLogCollector()
	memberships := &FakeMembershipReader{Resp: &membershipv1.ListOrganizationsResponse{
		Organizations: []*membershipv1.Organization{{OrganizationId: "33333333-3333-3333-3333-333333333333"}},
	}}
	svc := New(&FakeUserReader{}, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, slog.New(collector), time.Second)

	_, err := RunThroughAuth(IncomingCtx(CallerID), MethodLst, func(ctx context.Context, _ any) (any, error) {
		return svc.ListMyOrganizations(ctx, &orchestrav1.ListMyOrganizationsRequest{})
	})
	require.NoError(t, err)

	records := collector.Records()
	done := testutil.Find(records, "orchestra downstream call completed")
	require.Len(t, done, 1)
	assert.Equal(t, "membership.ListMyOrganizations", testutil.Attr(done[0], "downstream"))
	assert.Equal(t, "1", testutil.Attr(done[0], "result_count"))
}

// TestMovementLoggingRejected verifies pre-downstream rejections log at
// debug with a reason token and emit no downstream trace record.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestMovementLoggingRejected(t *testing.T) {
	collector := testutil.NewLogCollector()
	svc := New(&FakeUserReader{}, &FakeMembershipReader{}, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, slog.New(collector), time.Second)

	_, err := RunThroughAuth(IncomingCtx(CallerID), MethodGet, func(ctx context.Context, _ any) (any, error) {
		return svc.GetUserProfile(ctx, &orchestrav1.GetUserProfileRequest{InternalId: "bad"})
	})
	require.Error(t, err)

	records := collector.Records()
	rejected := testutil.Find(records, "orchestra request rejected")
	require.Len(t, rejected, 1)
	assert.Equal(t, slog.LevelDebug, rejected[0].Level)
	assert.Equal(t, "invalid_internal_id", testutil.Attr(rejected[0], "reason"))
	assert.Empty(t, testutil.Find(records, "orchestra downstream call"), "rejected requests must not start a movement")
}
