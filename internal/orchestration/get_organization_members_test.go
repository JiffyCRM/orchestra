package orchestration

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	membershipv1 "github.com/JiffyCRM/orchestra/api/membership/v1"
	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	userv1 "github.com/JiffyCRM/orchestra/api/user/v1"
)

// gateResp builds a ListMyOrganizations response containing the org.
func gateResp() *membershipv1.ListOrganizationsResponse {
	return &membershipv1.ListOrganizationsResponse{
		Organizations: []*membershipv1.Organization{{OrganizationId: BootstrapOrgID}},
	}
}

// runMembers invokes GetOrganizationMembers under the auth interceptor.
// Inputs: svc, org id. Output: response and error.
func runMembers(svc *Service, orgID string) (*orchestrav1.GetOrganizationMembersResponse, error) {
	resp, err := RunThroughAuth(IncomingCtx(CallerID), MethodMem, func(ctx context.Context, _ any) (any, error) {
		return svc.GetOrganizationMembers(ctx, &orchestrav1.GetOrganizationMembersRequest{OrganizationId: orgID})
	})
	if err != nil {
		return nil, err
	}
	return resp.(*orchestrav1.GetOrganizationMembersResponse), nil
}

// TestGetOrganizationMembersSuccess verifies gate + fan-out + batched
// capability check (one call) + profile enrichment in one RPC.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetOrganizationMembersSuccess(t *testing.T) {
	memberships := &FakeMembershipReader{
		Resp: gateResp(),
		MembersResp: &membershipv1.ListMembersResponse{Members: []*membershipv1.Member{
			{OrganizationId: BootstrapOrgID, InternalId: TargetID, Status: "active"},
			{OrganizationId: BootstrapOrgID, InternalId: CallerID, Status: "active"},
		}},
		ChecksResp: &membershipv1.CheckPermissionsResponse{Results: map[string]bool{permMembersManage: true, permRolesAssign: false}},
	}
	users := &FakeUserReader{User: &userv1.User{Name: "Ada", AvatarUrl: "https://example.invalid/a.png"}}
	svc := New(users, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	resp, err := runMembers(svc, BootstrapOrgID)
	require.NoError(t, err)
	require.Len(t, resp.GetMembers(), 2)
	assert.Equal(t, "Ada", resp.GetMembers()[0].GetName())
	assert.True(t, resp.GetCanManageMembers())
	assert.False(t, resp.GetCanAssignRoles())
	assert.Equal(t, CallerID, resp.GetCurrentUserId())
	assert.Equal(t, int32(1), int32(memberships.ChecksCalls), "capabilities use one batched check")
	assert.Equal(t, []string{permMembersManage, permRolesAssign}, memberships.GotChecks)
}

// TestGetOrganizationMembersGateNotFound verifies a non-member org is
// NotFound before any fan-out leg runs (UI 404 parity).
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetOrganizationMembersGateNotFound(t *testing.T) {
	memberships := &FakeMembershipReader{Resp: &membershipv1.ListOrganizationsResponse{}}
	svc := New(&FakeUserReader{}, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	_, err := runMembers(svc, BootstrapOrgID)
	require.Error(t, err)
	assert.Equal(t, codes.NotFound, status.Code(err))
	assert.Equal(t, 0, memberships.MembersCalls)
	assert.Equal(t, 0, memberships.ChecksCalls)
}

// TestGetOrganizationMembersListErrorPassthrough verifies ListMembers
// PermissionDenied reaches the caller unchanged (UI 403).
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetOrganizationMembersListErrorPassthrough(t *testing.T) {
	memberships := &FakeMembershipReader{Resp: gateResp(), MembersErr: status.Error(codes.PermissionDenied, "no")}
	svc := New(&FakeUserReader{}, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	_, err := runMembers(svc, BootstrapOrgID)
	require.Error(t, err)
	assert.Equal(t, codes.PermissionDenied, status.Code(err))
}

// TestGetOrganizationMembersCapabilityFailureDegrades verifies a failed
// capability check yields false flags without failing the RPC.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetOrganizationMembersCapabilityFailureDegrades(t *testing.T) {
	memberships := &FakeMembershipReader{
		Resp:        gateResp(),
		MembersResp: &membershipv1.ListMembersResponse{},
		ChecksErr:   status.Error(codes.Unavailable, "down"),
	}
	svc := New(&FakeUserReader{}, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	resp, err := runMembers(svc, BootstrapOrgID)
	require.NoError(t, err)
	assert.False(t, resp.GetCanManageMembers())
	assert.False(t, resp.GetCanAssignRoles())
}

// TestGetOrganizationMembersProfileFailureDegrades verifies a missing
// profile yields an empty name/avatar without failing the RPC.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetOrganizationMembersProfileFailureDegrades(t *testing.T) {
	memberships := &FakeMembershipReader{
		Resp: gateResp(),
		MembersResp: &membershipv1.ListMembersResponse{Members: []*membershipv1.Member{
			{OrganizationId: BootstrapOrgID, InternalId: TargetID},
		}},
	}
	users := &FakeUserReader{Err: status.Error(codes.NotFound, "no profile")}
	svc := New(users, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	resp, err := runMembers(svc, BootstrapOrgID)
	require.NoError(t, err)
	require.Len(t, resp.GetMembers(), 1)
	assert.Empty(t, resp.GetMembers()[0].GetName())
	assert.Empty(t, resp.GetMembers()[0].GetAvatarUrl())
}

// TestGetOrganizationMembersFanoutConcurrent proves ListMembers and the
// batched capability check run in parallel (shared barrier, sequential
// execution would hit the downstream timeout).
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetOrganizationMembersFanoutConcurrent(t *testing.T) {
	fanout := newBarrier(2)
	memberships := &BarrierMembershipReader{
		Resp:          gateResp(),
		FanoutBarrier: fanout,
		MembersResp:   &membershipv1.ListMembersResponse{},
		ChecksResp:    &membershipv1.CheckPermissionsResponse{Results: map[string]bool{}},
	}
	svc := New(&FakeUserReader{}, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), 500*time.Millisecond)

	_, err := runMembers(svc, BootstrapOrgID)
	require.NoError(t, err)
}

// TestGetOrganizationMembersProfilesPipelineWithCapabilities proves
// profile resolution is pipelined into the ListMembers leg: with the
// capability check artificially delayed, profiles for the returned
// members complete BEFORE the capability check finishes (under the old
// join-then-resolve sequencing they could only start after it).
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetOrganizationMembersProfilesPipelineWithCapabilities(t *testing.T) {
	memberships := &BarrierMembershipReader{
		Resp: gateResp(),
		MembersResp: &membershipv1.ListMembersResponse{Members: []*membershipv1.Member{
			{OrganizationId: BootstrapOrgID, InternalId: TargetID, Status: "active"},
		}},
		ChecksResp: &membershipv1.CheckPermissionsResponse{Results: map[string]bool{permMembersManage: true}},
		CapsDelay:  300 * time.Millisecond,
	}
	users := &BarrierUserReader{User: &userv1.User{InternalId: TargetID, Name: "Ada"}}
	svc := New(users, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), 5*time.Second)

	resp, err := runMembers(svc, BootstrapOrgID)
	require.NoError(t, err)
	require.Len(t, resp.GetMembers(), 1)
	assert.Equal(t, "Ada", resp.GetMembers()[0].GetName())

	profileDone := atomic.LoadInt64(&users.LastCallNano)
	capsDone := atomic.LoadInt64(&memberships.CapsDoneNano)
	require.Positive(t, profileDone)
	require.Positive(t, capsDone)
	assert.Less(t, profileDone, capsDone,
		"profiles must resolve while the capability check is still running")
}
