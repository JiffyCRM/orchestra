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

// runEntities invokes GetOrganizationEntities under the interceptor.
// Inputs: svc, org id. Output: response and error.
func runEntities(svc *Service, orgID string) (*orchestrav1.GetOrganizationEntitiesResponse, error) {
	resp, err := RunThroughAuth(IncomingCtx(CallerID), MethodEnt, func(ctx context.Context, _ any) (any, error) {
		return svc.GetOrganizationEntities(ctx, &orchestrav1.GetOrganizationEntitiesRequest{OrganizationId: orgID})
	})
	if err != nil {
		return nil, err
	}
	return resp.(*orchestrav1.GetOrganizationEntitiesResponse), nil
}

// entitySchemaResp builds a one-entity downstream schema response.
func entitySchemaResp() *entityv1.GetOrganizationEntitiesJsonResponse {
	return &entityv1.GetOrganizationEntitiesJsonResponse{
		Entities: []*entityv1.EntityWithFields{{
			Entity: &entityv1.EntityDefinition{
				Id: "e1", OrganizationId: BootstrapOrgID, Name: "account", DisplayName: "Account", CreatedBy: CallerID,
			},
			Fields: []*entityv1.FieldDefinition{{
				Id: "f1", EntityId: "e1", Name: "status", FieldType: entityv1.FieldType_FIELD_TYPE_ENUM, CreatedBy: CallerID,
			}},
		}},
		Json: `{"entities":[]}`,
	}
}

// TestGetOrganizationEntitiesSuccess verifies schema mapping (field-type
// label, created_by dropped by construction) + one batched capability
// check for all three flags + JSON passthrough.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetOrganizationEntitiesSuccess(t *testing.T) {
	memberships := &FakeMembershipReader{
		Resp: gateResp(),
		ChecksResp: &membershipv1.CheckPermissionsResponse{Results: map[string]bool{
			permEntityDelete: true, permEntityUpdate: false, permRecordCreate: true,
		}},
	}
	entities := &FakeEntityReader{Resp: entitySchemaResp()}
	svc := New(&FakeUserReader{}, memberships, entities, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	resp, err := runEntities(svc, BootstrapOrgID)
	require.NoError(t, err)
	require.Len(t, resp.GetEntities(), 1)
	assert.Equal(t, "account", resp.GetEntities()[0].GetEntity().GetName())
	require.Len(t, resp.GetEntities()[0].GetFields(), 1)
	assert.Equal(t, "enum", resp.GetEntities()[0].GetFields()[0].GetFieldType())
	assert.Equal(t, `{"entities":[]}`, resp.GetJson())
	assert.True(t, resp.GetCanDeleteEntities())
	assert.False(t, resp.GetCanUpdateEntities())
	assert.True(t, resp.GetCanCreateRecords())
	assert.Equal(t, int32(1), int32(memberships.ChecksCalls), "one batched capability check")
	assert.Equal(t, []string{permEntityDelete, permEntityUpdate, permRecordCreate}, memberships.GotChecks)
	assert.Equal(t, CallerID, entities.GotCallerID)
}

// TestGetOrganizationEntitiesCapabilityFailureDegrades verifies failed
// capability checks yield false flags without failing the RPC.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetOrganizationEntitiesCapabilityFailureDegrades(t *testing.T) {
	memberships := &FakeMembershipReader{Resp: gateResp(), ChecksErr: status.Error(codes.Unavailable, "down")}
	entities := &FakeEntityReader{Resp: entitySchemaResp()}
	svc := New(&FakeUserReader{}, memberships, entities, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	resp, err := runEntities(svc, BootstrapOrgID)
	require.NoError(t, err)
	assert.False(t, resp.GetCanDeleteEntities())
	assert.False(t, resp.GetCanUpdateEntities())
	assert.False(t, resp.GetCanCreateRecords())
}

// TestGetOrganizationEntitiesSchemaErrorPassthrough verifies entity
// downstream errors propagate; gate blocks non-members first.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestGetOrganizationEntitiesSchemaErrorPassthrough(t *testing.T) {
	memberships := &FakeMembershipReader{Resp: gateResp()}
	entities := &FakeEntityReader{Err: status.Error(codes.PermissionDenied, "no")}
	svc := New(&FakeUserReader{}, memberships, entities, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)
	_, err := runEntities(svc, BootstrapOrgID)
	require.Error(t, err)
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	memberships = &FakeMembershipReader{Resp: &membershipv1.ListOrganizationsResponse{}}
	entities = &FakeEntityReader{Resp: entitySchemaResp()}
	svc = New(&FakeUserReader{}, memberships, entities, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)
	_, err = runEntities(svc, BootstrapOrgID)
	require.Error(t, err)
	assert.Equal(t, codes.NotFound, status.Code(err))
	assert.Equal(t, 0, entities.Calls)
}
