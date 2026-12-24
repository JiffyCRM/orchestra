package orchestration

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	membershipv1 "github.com/JiffyCRM/orchestra/api/membership/v1"
	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
)

// runRoles invokes GetOrganizationRoles under the auth interceptor.
// Inputs: svc, org id. Output: response and error.
func runRoles(svc *Service, orgID string) (*orchestrav1.GetOrganizationRolesResponse, error) {
	resp, err := RunThroughAuth(IncomingCtx(CallerID), MethodRol, func(ctx context.Context, _ any) (any, error) {
		return svc.GetOrganizationRoles(ctx, &orchestrav1.GetOrganizationRolesRequest{OrganizationId: orgID})
	})
	if err != nil {
		return nil, err
	}
	return resp.(*orchestrav1.GetOrganizationRolesResponse), nil
}

// TestGetOrganizationRolesSuccess verifies roles + manage flag in one RPC.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetOrganizationRolesSuccess(t *testing.T) {
	memberships := &FakeMembershipReader{
		Resp: gateResp(),
		RolesResp: &membershipv1.ListRolesResponse{Roles: []*membershipv1.Role{
			{RoleId: "r1", Name: "Sales", Position: 1},
		}},
		CheckResp: &membershipv1.CheckPermissionResponse{Allowed: true},
	}
	svc := New(&FakeUserReader{}, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	resp, err := runRoles(svc, BootstrapOrgID)
	require.NoError(t, err)
	require.Len(t, resp.GetRoles(), 1)
	assert.Equal(t, "Sales", resp.GetRoles()[0].GetName())
	assert.True(t, resp.GetCanManageRoles())
}

// TestGetOrganizationRolesCapabilityFailureDegrades verifies a failed
// check yields can_manage_roles=false without failing the RPC.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetOrganizationRolesCapabilityFailureDegrades(t *testing.T) {
	memberships := &FakeMembershipReader{
		Resp:      gateResp(),
		RolesResp: &membershipv1.ListRolesResponse{},
		CheckErr:  status.Error(codes.Unavailable, "down"),
	}
	svc := New(&FakeUserReader{}, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	resp, err := runRoles(svc, BootstrapOrgID)
	require.NoError(t, err)
	assert.False(t, resp.GetCanManageRoles())
}

// TestGetOrganizationRolesListErrorPassthrough verifies ListRoles errors
// propagate, and the gate blocks non-members with NotFound first.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetOrganizationRolesListErrorPassthrough(t *testing.T) {
	memberships := &FakeMembershipReader{Resp: gateResp(), RolesErr: status.Error(codes.PermissionDenied, "no")}
	svc := New(&FakeUserReader{}, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)
	_, err := runRoles(svc, BootstrapOrgID)
	require.Error(t, err)
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	memberships = &FakeMembershipReader{Resp: &membershipv1.ListOrganizationsResponse{}}
	svc = New(&FakeUserReader{}, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)
	_, err = runRoles(svc, BootstrapOrgID)
	require.Error(t, err)
	assert.Equal(t, codes.NotFound, status.Code(err))
	assert.Equal(t, 0, memberships.RolesCalls)
}
