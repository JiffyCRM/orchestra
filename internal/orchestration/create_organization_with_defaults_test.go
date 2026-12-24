package orchestration

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	entityv1 "github.com/JiffyCRM/orchestra/api/entity/v1"
	membershipv1 "github.com/JiffyCRM/orchestra/api/membership/v1"
	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
)

// runCreateOrg invokes the workflow under the auth interceptor.
// Inputs: svc and request. Output: response and error.
func runCreateOrg(svc *Service, req *orchestrav1.CreateOrganizationWithDefaultsRequest) (*orchestrav1.CreateOrganizationWithDefaultsResponse, error) {
	resp, err := RunThroughAuth(IncomingCtx(CallerID), "/orchestra.v1.OrchestraService/CreateOrganizationWithDefaults", func(ctx context.Context, _ any) (any, error) {
		return svc.CreateOrganizationWithDefaults(ctx, req)
	})
	if err != nil {
		return nil, err
	}
	return resp.(*orchestrav1.CreateOrganizationWithDefaultsResponse), nil
}

// TestCreateOrganizationWithDefaultsSuccess verifies create then seed
// with the created org id and caller as creator.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestCreateOrganizationWithDefaultsSuccess(t *testing.T) {
	memberships := &FakeMembershipReader{
		CreateResp: &membershipv1.Organization{OrganizationId: BootstrapOrgID, Slug: "acme", Name: "Acme"},
	}
	entities := &FakeEntityReader{SeedResp: &entityv1.SeedDefaultEntitiesResponse{
		Entities: []*entityv1.EntityDefinition{{Id: "e1"}, {Id: "e2"}},
	}}
	svc := New(&FakeUserReader{}, memberships, entities, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	resp, err := runCreateOrg(svc, &orchestrav1.CreateOrganizationWithDefaultsRequest{Name: "Acme", Slug: "acme"})
	require.NoError(t, err)
	assert.Equal(t, BootstrapOrgID, resp.GetOrganization().GetOrganizationId())
	assert.Equal(t, int32(2), resp.GetSeededEntityCount())
	assert.Equal(t, BootstrapOrgID, entities.GotSeedOrgID, "seed targets the created org")
	assert.Equal(t, CallerID, entities.GotSeedCreatedBy, "caller recorded as creator")
	assert.Equal(t, CallerID, entities.GotSeedCallerID)
}

// TestCreateOrganizationWithDefaultsCreateErrorSkipsSeed verifies a
// failed create (e.g. slug taken) propagates and seeding never runs.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestCreateOrganizationWithDefaultsCreateErrorSkipsSeed(t *testing.T) {
	memberships := &FakeMembershipReader{CreateErr: status.Error(codes.AlreadyExists, "slug taken")}
	entities := &FakeEntityReader{}
	svc := New(&FakeUserReader{}, memberships, entities, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	_, err := runCreateOrg(svc, &orchestrav1.CreateOrganizationWithDefaultsRequest{Slug: "acme"})
	require.Error(t, err)
	assert.Equal(t, codes.AlreadyExists, status.Code(err))
	assert.Equal(t, 0, entities.SeedCalls)
}

// TestCreateOrganizationWithDefaultsSeedErrorSurfaces verifies a seed
// failure after a successful create fails the RPC with the seed code
// (org exists without defaults: documented partial state).
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestCreateOrganizationWithDefaultsSeedErrorSurfaces(t *testing.T) {
	memberships := &FakeMembershipReader{CreateResp: &membershipv1.Organization{OrganizationId: BootstrapOrgID}}
	entities := &FakeEntityReader{SeedErr: status.Error(codes.Internal, "seed boom")}
	svc := New(&FakeUserReader{}, memberships, entities, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	_, err := runCreateOrg(svc, &orchestrav1.CreateOrganizationWithDefaultsRequest{Slug: "acme"})
	require.Error(t, err)
	assert.Equal(t, codes.Internal, status.Code(err))
	assert.Equal(t, 1, memberships.CreateCalls, "org was created (partial state)")
	assert.Equal(t, 1, entities.SeedCalls)
}

// TestCreateOrganizationWithDefaultsValidation verifies missing caller
// and empty slug are rejected before any downstream call.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestCreateOrganizationWithDefaultsValidation(t *testing.T) {
	memberships := &FakeMembershipReader{}
	svc := New(&FakeUserReader{}, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	_, err := svc.CreateOrganizationWithDefaults(context.Background(), &orchestrav1.CreateOrganizationWithDefaultsRequest{Slug: "acme"})
	require.Error(t, err)
	assert.Equal(t, codes.Unauthenticated, status.Code(err))

	_, err = runCreateOrg(svc, &orchestrav1.CreateOrganizationWithDefaultsRequest{Name: "Acme"})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Equal(t, 0, memberships.CreateCalls)
}
