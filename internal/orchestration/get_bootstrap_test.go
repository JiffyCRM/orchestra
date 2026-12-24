package orchestration

import (
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	membershipv1 "github.com/JiffyCRM/orchestra/api/membership/v1"
	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	userv1 "github.com/JiffyCRM/orchestra/api/user/v1"
	"github.com/JiffyCRM/orchestra/internal/loglevel"
	"github.com/JiffyCRM/orchestra/internal/testutil"
)

// BarrierUserReader blocks in GetUser until its barrier releases, so a
// sequential caller deadlocks into its downstream timeout.
type BarrierUserReader struct {
	Barrier      *barrier
	User         *userv1.User
	Err          error
	Calls        int32
	LastCallNano int64
}

// GetUser waits on the barrier, then returns the canned result.
// Inputs: downstream ctx and request. Output: canned user or error.
func (f *BarrierUserReader) GetUser(ctx context.Context, _ *userv1.GetUserRequest, _ ...grpc.CallOption) (*userv1.User, error) {
	atomic.AddInt32(&f.Calls, 1)
	defer func() { atomic.StoreInt64(&f.LastCallNano, time.Now().UnixNano()) }()
	if f.Barrier != nil {
		if err := f.Barrier.wait(ctx); err != nil {
			return nil, status.FromContextError(err).Err()
		}
	}
	return f.User, f.Err
}

// BarrierMembershipReader blocks in both membership calls on the barrier.
type BarrierMembershipReader struct {
	Barrier       *barrier
	FanoutBarrier *barrier
	MembersResp   *membershipv1.ListMembersResponse
	ChecksResp    *membershipv1.CheckPermissionsResponse
	CapsDelay     time.Duration
	CapsDoneNano  int64
	Resp          *membershipv1.ListOrganizationsResponse
	permsResp     *membershipv1.EffectivePermissions
	Err           error
	PermsErr      error
	ListCalls     int32
	PermsCalls    int32
	gotPermsOrgID string
}

// ListMyOrganizations waits on the barrier, then returns canned data.
// Inputs: downstream ctx and request. Output: canned response or error.
func (f *BarrierMembershipReader) ListMyOrganizations(ctx context.Context, _ *membershipv1.ListMyOrganizationsRequest, _ ...grpc.CallOption) (*membershipv1.ListOrganizationsResponse, error) {
	atomic.AddInt32(&f.ListCalls, 1)
	if f.Barrier != nil {
		if err := f.Barrier.wait(ctx); err != nil {
			return nil, status.FromContextError(err).Err()
		}
	}
	return f.Resp, f.Err
}

// GetEffectivePermissions records the org, waits on the barrier, then
// returns canned data.
// Inputs: downstream ctx and request. Output: canned permissions or error.
func (f *BarrierMembershipReader) GetEffectivePermissions(ctx context.Context, in *membershipv1.GetEffectivePermissionsRequest, _ ...grpc.CallOption) (*membershipv1.EffectivePermissions, error) {
	atomic.AddInt32(&f.PermsCalls, 1)
	f.gotPermsOrgID = in.GetOrganizationId()
	if f.Barrier != nil {
		if err := f.Barrier.wait(ctx); err != nil {
			return nil, status.FromContextError(err).Err()
		}
	}
	return f.permsResp, f.PermsErr
}


// runBootstrap invokes GetBootstrap under the auth interceptor.
// Inputs: svc, inbound ctx, and request. Output: response and error.
func runBootstrap(svc *Service, ctx context.Context, req *orchestrav1.GetBootstrapRequest) (*orchestrav1.GetBootstrapResponse, error) {
	resp, err := RunThroughAuth(ctx, MethodBts, func(ctx context.Context, _ any) (any, error) {
		return svc.GetBootstrap(ctx, req)
	})
	if err != nil {
		return nil, err
	}
	return resp.(*orchestrav1.GetBootstrapResponse), nil
}

// TestGetBootstrapRunsLegsConcurrently proves the three legs (profile,
// organizations, permissions) overlap: every fake blocks on a shared
// barrier that only releases when all legs have started, so sequential
// execution would hit the downstream timeout instead of succeeding.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetBootstrapRunsLegsConcurrently(t *testing.T) {
	barrier := newBarrier(3)
	users := &BarrierUserReader{Barrier: barrier, User: &userv1.User{InternalId: TargetID, Name: "Ada"}}
	memberships := &BarrierMembershipReader{
		Barrier:   barrier,
		Resp:      &membershipv1.ListOrganizationsResponse{Organizations: []*membershipv1.Organization{{OrganizationId: BootstrapOrgID, Slug: "acme"}}},
		permsResp: &membershipv1.EffectivePermissions{Permissions: []string{"record.read"}},
	}
	svc := New(users, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), 500*time.Millisecond)

	resp, err := runBootstrap(svc, IncomingCtx(CallerID), &orchestrav1.GetBootstrapRequest{
		InternalId:     TargetID,
		OrganizationId: BootstrapOrgID,
	})
	require.NoError(t, err)
	require.NotNil(t, resp.GetProfile())
	assert.Equal(t, "Ada", resp.GetProfile().GetName())
	require.Len(t, resp.GetOrganizations(), 1)
	assert.Equal(t, []string{"record.read"}, resp.GetPermissions())
	assert.Equal(t, BootstrapOrgID, memberships.gotPermsOrgID)
}

// TestGetBootstrapProfileNotFoundIsAbsent verifies a missing profile is a
// defined absent result, not an RPC error, while orgs still return.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetBootstrapProfileNotFoundIsAbsent(t *testing.T) {
	users := &BarrierUserReader{Err: status.Error(codes.NotFound, "no profile")}
	memberships := &BarrierMembershipReader{
		Resp: &membershipv1.ListOrganizationsResponse{Organizations: []*membershipv1.Organization{{OrganizationId: BootstrapOrgID}}},
	}
	svc := New(users, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	resp, err := runBootstrap(svc, IncomingCtx(CallerID), &orchestrav1.GetBootstrapRequest{InternalId: TargetID})
	require.NoError(t, err)
	assert.Nil(t, resp.GetProfile())
	assert.Len(t, resp.GetOrganizations(), 1)
	assert.Equal(t, int32(0), atomic.LoadInt32(&memberships.PermsCalls), "no org requested => no permissions leg")
}

// TestGetBootstrapOrgErrorFailsFast verifies a failing leg fails the RPC
// with that leg's code (siblings are cancelled by runIndependent).
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetBootstrapOrgErrorFailsFast(t *testing.T) {
	barrier := newBarrier(2)
	users := &BarrierUserReader{Barrier: barrier, User: &userv1.User{InternalId: TargetID}}
	memberships := &BarrierMembershipReader{Err: status.Error(codes.Internal, "membership down")}
	svc := New(users, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), 2*time.Second)

	_, err := runBootstrap(svc, IncomingCtx(CallerID), &orchestrav1.GetBootstrapRequest{InternalId: TargetID})
	require.Error(t, err)
	assert.Equal(t, codes.Internal, status.Code(err))
}

// TestGetBootstrapInvalidOrgRejected verifies a malformed organization_id
// is rejected before any downstream leg starts.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetBootstrapInvalidOrgRejected(t *testing.T) {
	users := &BarrierUserReader{}
	memberships := &BarrierMembershipReader{}
	svc := New(users, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	_, err := runBootstrap(svc, IncomingCtx(CallerID), &orchestrav1.GetBootstrapRequest{
		InternalId:     TargetID,
		OrganizationId: "not-a-uuid",
	})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Equal(t, int32(0), atomic.LoadInt32(&users.Calls))
	assert.Equal(t, int32(0), atomic.LoadInt32(&memberships.ListCalls))
	assert.Equal(t, int32(0), atomic.LoadInt32(&memberships.PermsCalls))
}

// TestGetBootstrapMissingCaller verifies no caller identity means no
// downstream movement at all.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetBootstrapMissingCaller(t *testing.T) {
	users := &BarrierUserReader{}
	svc := New(users, &BarrierMembershipReader{}, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	_, err := runBootstrap(svc, IncomingCtx(""), &orchestrav1.GetBootstrapRequest{InternalId: TargetID})
	require.Error(t, err)
	assert.Equal(t, codes.Unauthenticated, status.Code(err))
	assert.Equal(t, int32(0), atomic.LoadInt32(&users.Calls))
}

// TestGetBootstrapSiblingCancelLogsTrace verifies a leg cancelled by a
// failing sibling logs its failure at trace, while the failing leg logs
// at error.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetBootstrapSiblingCancelLogsTrace(t *testing.T) {
	collector := testutil.NewLogCollector()
	barrier := newBarrier(2)
	users := &BarrierUserReader{Barrier: barrier, User: &userv1.User{InternalId: TargetID}}
	memberships := &BarrierMembershipReader{Err: status.Error(codes.Internal, "down")}
	svc := New(users, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, slog.New(collector), 2*time.Second)

	_, err := runBootstrap(svc, IncomingCtx(CallerID), &orchestrav1.GetBootstrapRequest{InternalId: TargetID})
	require.Error(t, err)
	assert.Equal(t, codes.Internal, status.Code(err))

	failed := testutil.Find(collector.Records(), "orchestra downstream call failed")
	require.Len(t, failed, 2)
	byDownstream := map[string]slog.Record{}
	for _, r := range failed {
		byDownstream[testutil.Attr(r, "downstream")] = r
	}
	assert.Equal(t, slog.LevelError, byDownstream["membership.ListMyOrganizations"].Level)
	assert.Equal(t, "GetBootstrap", testutil.Attr(byDownstream["membership.ListMyOrganizations"], "movement"))
	if rec, ok := byDownstream["user.GetUser"]; ok {
		assert.Equal(t, testutil.Attr(rec, "code"), "Canceled")
		// level asserted via loglevel.Trace identity below
		assert.Equal(t, loglevel.Trace, rec.Level, "cancelled sibling must log at trace")
	}
}

// TestGetBootstrapLogging verifies each leg logs a debug completion
// under the GetBootstrap movement with its downstream name.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetBootstrapLogging(t *testing.T) {
	collector := testutil.NewLogCollector()
	users := &BarrierUserReader{User: &userv1.User{InternalId: TargetID, Name: "Ada"}}
	memberships := &BarrierMembershipReader{
		Resp:      &membershipv1.ListOrganizationsResponse{Organizations: []*membershipv1.Organization{{OrganizationId: BootstrapOrgID}}},
		permsResp: &membershipv1.EffectivePermissions{Permissions: []string{"record.read"}},
	}
	svc := New(users, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, slog.New(collector), time.Second)

	_, err := runBootstrap(svc, IncomingCtx(CallerID), &orchestrav1.GetBootstrapRequest{
		InternalId:     TargetID,
		OrganizationId: BootstrapOrgID,
	})
	require.NoError(t, err)

	records := collector.Records()
	done := testutil.Find(records, "orchestra downstream call completed")
	require.Len(t, done, 3, "one completion per leg")
	seen := map[string]bool{}
	for _, r := range done {
		assert.Equal(t, slog.LevelDebug, r.Level)
		assert.Equal(t, "GetBootstrap", testutil.Attr(r, "movement"))
		seen[testutil.Attr(r, "downstream")] = true
	}
	assert.True(t, seen["user.GetUser"])
	assert.True(t, seen["membership.ListMyOrganizations"])
	assert.True(t, seen["membership.GetEffectivePermissions"])
}

// ListMembers waits on the fanout barrier (when set), then returns canned data.
// Inputs: downstream ctx and request. Output: canned members.
func (f *BarrierMembershipReader) ListMembers(ctx context.Context, _ *membershipv1.ListMembersRequest, _ ...grpc.CallOption) (*membershipv1.ListMembersResponse, error) {
	if f.FanoutBarrier != nil {
		if err := f.FanoutBarrier.wait(ctx); err != nil {
			return nil, status.FromContextError(err).Err()
		}
	}
	return f.MembersResp, nil
}

// ListRoles is unused by bootstrap; stubs satisfy membershipReader.
func (f *BarrierMembershipReader) ListRoles(_ context.Context, _ *membershipv1.ListRolesRequest, _ ...grpc.CallOption) (*membershipv1.ListRolesResponse, error) {
	return nil, status.Error(codes.Unimplemented, "unused")
}

// ListPermissions is unused by bootstrap; stubs satisfy membershipReader.
func (f *BarrierMembershipReader) ListPermissions(_ context.Context, _ *membershipv1.ListPermissionsRequest, _ ...grpc.CallOption) (*membershipv1.ListPermissionsResponse, error) {
	return nil, status.Error(codes.Unimplemented, "unused")
}

// CheckPermission is unused by bootstrap; stubs satisfy membershipReader.
func (f *BarrierMembershipReader) CheckPermission(_ context.Context, _ *membershipv1.CheckPermissionRequest, _ ...grpc.CallOption) (*membershipv1.CheckPermissionResponse, error) {
	return nil, status.Error(codes.Unimplemented, "unused")
}

// CheckPermissions waits on the fanout barrier (when set), then returns canned data.
// Inputs: downstream ctx and request. Output: canned batch result.
func (f *BarrierMembershipReader) CheckPermissions(ctx context.Context, _ *membershipv1.CheckPermissionsRequest, _ ...grpc.CallOption) (*membershipv1.CheckPermissionsResponse, error) {
	defer func() { atomic.StoreInt64(&f.CapsDoneNano, time.Now().UnixNano()) }()
	if f.CapsDelay > 0 {
		select {
		case <-time.After(f.CapsDelay):
		case <-ctx.Done():
			return nil, status.FromContextError(ctx.Err()).Err()
		}
	}
	if f.FanoutBarrier != nil {
		if err := f.FanoutBarrier.wait(ctx); err != nil {
			return nil, status.FromContextError(err).Err()
		}
	}
	return f.ChecksResp, nil
}

// UpsertUser is unused by bootstrap; stubs satisfy userReader.
func (f *BarrierUserReader) UpsertUser(_ context.Context, _ *userv1.UpsertUserRequest, _ ...grpc.CallOption) (*userv1.User, error) {
	return nil, status.Error(codes.Unimplemented, "unused")
}

// DeleteUser is unused by bootstrap; stubs satisfy userReader.
func (f *BarrierUserReader) DeleteUser(_ context.Context, _ *userv1.DeleteUserRequest, _ ...grpc.CallOption) (*emptypb.Empty, error) {
	return &emptypb.Empty{}, nil
}

// CreateOrganization is unused by bootstrap; stubs satisfy membershipReader.
func (f *BarrierMembershipReader) CreateOrganization(_ context.Context, _ *membershipv1.CreateOrganizationRequest, _ ...grpc.CallOption) (*membershipv1.Organization, error) {
	return nil, status.Error(codes.Unimplemented, "unused")
}

// CreateRole is unused by bootstrap; stubs satisfy membershipReader.
func (f *BarrierMembershipReader) CreateRole(_ context.Context, _ *membershipv1.CreateRoleRequest, _ ...grpc.CallOption) (*membershipv1.Role, error) {
	return nil, status.Error(codes.Unimplemented, "unused")
}

// UpdateRole is unused by bootstrap; stubs satisfy membershipReader.
func (f *BarrierMembershipReader) UpdateRole(_ context.Context, _ *membershipv1.UpdateRoleRequest, _ ...grpc.CallOption) (*membershipv1.Role, error) {
	return nil, status.Error(codes.Unimplemented, "unused")
}

// DeleteRole is unused by bootstrap; stubs satisfy membershipReader.
func (f *BarrierMembershipReader) DeleteRole(_ context.Context, _ *membershipv1.DeleteRoleRequest, _ ...grpc.CallOption) (*emptypb.Empty, error) {
	return nil, status.Error(codes.Unimplemented, "unused")
}

// ReorderRoles is unused by bootstrap; stubs satisfy membershipReader.
func (f *BarrierMembershipReader) ReorderRoles(_ context.Context, _ *membershipv1.ReorderRolesRequest, _ ...grpc.CallOption) (*membershipv1.ListRolesResponse, error) {
	return nil, status.Error(codes.Unimplemented, "unused")
}

// AssignRoles is unused by bootstrap; stubs satisfy membershipReader.
func (f *BarrierMembershipReader) AssignRoles(_ context.Context, _ *membershipv1.AssignRolesRequest, _ ...grpc.CallOption) (*membershipv1.Member, error) {
	return nil, status.Error(codes.Unimplemented, "unused")
}

// RemoveRoles is unused by bootstrap; stubs satisfy membershipReader.
func (f *BarrierMembershipReader) RemoveRoles(_ context.Context, _ *membershipv1.RemoveRolesRequest, _ ...grpc.CallOption) (*membershipv1.Member, error) {
	return nil, status.Error(codes.Unimplemented, "unused")
}

// RemoveMember is unused by bootstrap; stubs satisfy membershipReader.
func (f *BarrierMembershipReader) RemoveMember(_ context.Context, _ *membershipv1.RemoveMemberRequest, _ ...grpc.CallOption) (*emptypb.Empty, error) {
	return nil, status.Error(codes.Unimplemented, "unused")
}

// CreateInvitation is unused by bootstrap; stubs satisfy membershipReader.
func (f *BarrierMembershipReader) CreateInvitation(_ context.Context, _ *membershipv1.CreateInvitationRequest, _ ...grpc.CallOption) (*membershipv1.CreateInvitationResponse, error) {
	return nil, status.Error(codes.Unimplemented, "unused")
}

// AcceptInvitation is unused by bootstrap; stubs satisfy membershipReader.
func (f *BarrierMembershipReader) AcceptInvitation(_ context.Context, _ *membershipv1.AcceptInvitationRequest, _ ...grpc.CallOption) (*membershipv1.Member, error) {
	return nil, status.Error(codes.Unimplemented, "unused")
}
