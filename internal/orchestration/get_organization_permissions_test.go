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

// runPermissions invokes GetOrganizationPermissions under the interceptor.
// Inputs: svc, org id. Output: response and error.
func runPermissions(svc *Service, orgID string) (*orchestrav1.GetOrganizationPermissionsResponse, error) {
	resp, err := RunThroughAuth(IncomingCtx(CallerID), MethodPrm, func(ctx context.Context, _ any) (any, error) {
		return svc.GetOrganizationPermissions(ctx, &orchestrav1.GetOrganizationPermissionsRequest{OrganizationId: orgID})
	})
	if err != nil {
		return nil, err
	}
	return resp.(*orchestrav1.GetOrganizationPermissionsResponse), nil
}

// TestGetOrganizationPermissionsSuccess verifies catalogue + effective
// codes + has flag in one RPC.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetOrganizationPermissionsSuccess(t *testing.T) {
	memberships := &FakeMembershipReader{
		Resp: gateResp(),
		CatalogueResp: &membershipv1.ListPermissionsResponse{Permissions: []*membershipv1.Permission{
			{PermissionId: "p1", Code: "record.read", Description: "read"},
		}},
		PermsResp: &membershipv1.EffectivePermissions{Permissions: []string{"record.read"}},
	}
	svc := New(&FakeUserReader{}, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	resp, err := runPermissions(svc, BootstrapOrgID)
	require.NoError(t, err)
	require.Len(t, resp.GetPermissions(), 1)
	assert.Equal(t, "record.read", resp.GetPermissions()[0].GetCode())
	assert.Equal(t, []string{"record.read"}, resp.GetEffectivePermissions())
	assert.True(t, resp.GetHasEffectivePermissions())
}

// TestGetOrganizationPermissionsEffectiveFailureDegrades verifies a
// failed effective lookup yields has=false without failing the RPC.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetOrganizationPermissionsEffectiveFailureDegrades(t *testing.T) {
	memberships := &FakeMembershipReader{
		Resp:          gateResp(),
		CatalogueResp: &membershipv1.ListPermissionsResponse{},
		PermsErr:      status.Error(codes.Unavailable, "down"),
	}
	svc := New(&FakeUserReader{}, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	resp, err := runPermissions(svc, BootstrapOrgID)
	require.NoError(t, err)
	assert.False(t, resp.GetHasEffectivePermissions())
	assert.Empty(t, resp.GetEffectivePermissions())
}

// TestGetOrganizationPermissionsCatalogueErrorPassthrough verifies
// catalogue failures propagate; gate blocks non-members first.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetOrganizationPermissionsCatalogueErrorPassthrough(t *testing.T) {
	memberships := &FakeMembershipReader{Resp: gateResp(), CatalogueErr: status.Error(codes.PermissionDenied, "no")}
	svc := New(&FakeUserReader{}, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)
	_, err := runPermissions(svc, BootstrapOrgID)
	require.Error(t, err)
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	memberships = &FakeMembershipReader{Resp: &membershipv1.ListOrganizationsResponse{}}
	svc = New(&FakeUserReader{}, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)
	_, err = runPermissions(svc, BootstrapOrgID)
	require.Error(t, err)
	assert.Equal(t, codes.NotFound, status.Code(err))
	assert.Equal(t, 0, memberships.CatalogueCalls)
}
