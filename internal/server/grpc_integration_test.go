package server

import (
	"context"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/grpc/test/bufconn"

	entityv1 "github.com/JiffyCRM/orchestra/api/entity/v1"
	identityv1 "github.com/JiffyCRM/orchestra/api/identity/v1"
	membershipv1 "github.com/JiffyCRM/orchestra/api/membership/v1"
	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	recordv1 "github.com/JiffyCRM/orchestra/api/record/v1"
	userv1 "github.com/JiffyCRM/orchestra/api/user/v1"
	"github.com/JiffyCRM/orchestra/internal/auth"
	"github.com/JiffyCRM/orchestra/internal/orchestration"
)

// fakeUsers is an in-memory user.v1.UserServiceServer for integration tests.
// Input: GetUserRequest via gRPC. Output: one known profile, NotFound for
// the dedicated missing ID.
type fakeUsers struct {
	userv1.UnimplementedUserServiceServer
}

// GetUser returns Ada's profile for her ID and NotFound otherwise.
// Inputs: ctx (ignored) and the request. Output: the profile or NotFound.
func (f *fakeUsers) GetUser(_ context.Context, in *userv1.GetUserRequest) (*userv1.User, error) {
	if in.GetInternalId() == missingID {
		return nil, status.Error(codes.NotFound, "no profile")
	}
	return &userv1.User{InternalId: in.GetInternalId(), Name: "Ada"}, nil
}

// fakeMemberships is an in-memory membership.v1.MembershipServiceServer.
// Input: ListMyOrganizationsRequest via gRPC. Output: one organization.
type fakeMemberships struct {
	membershipv1.UnimplementedMembershipServiceServer
}

// ListMyOrganizations returns a single fixed organization.
// Inputs: ctx (ignored) and the request. Output: one organization.
func (f *fakeMemberships) ListMyOrganizations(_ context.Context, _ *membershipv1.ListMyOrganizationsRequest) (*membershipv1.ListOrganizationsResponse, error) {
	return &membershipv1.ListOrganizationsResponse{
		Organizations: []*membershipv1.Organization{{
			OrganizationId: orgID,
			Name:           "Acme",
			Slug:           "acme",
			Status:         "active",
		}},
	}, nil
}

// fakeEntities is an in-memory entity.v1.EntityServiceServer.
// Input: GetOrganizationEntitiesJsonRequest. Output: one entity + JSON.
type fakeEntities struct {
	entityv1.UnimplementedEntityServiceServer
}

// GetOrganizationEntitiesJson returns one account entity with one field.
// Inputs: ctx (ignored) and request. Output: the canned schema + JSON.
func (f *fakeEntities) GetOrganizationEntitiesJson(_ context.Context, _ *entityv1.GetOrganizationEntitiesJsonRequest) (*entityv1.GetOrganizationEntitiesJsonResponse, error) {
	return &entityv1.GetOrganizationEntitiesJsonResponse{
		Entities: []*entityv1.EntityWithFields{{
			Entity: &entityv1.EntityDefinition{
				Id:             "55555555-5555-5555-5555-555555555555",
				OrganizationId: orgID,
				Name:           "account",
				DisplayName:    "Account",
			},
			Fields: []*entityv1.FieldDefinition{{
				Id:        "66666666-6666-6666-6666-666666666666",
				EntityId:  "55555555-5555-5555-5555-555555555555",
				Name:      "name",
				FieldType: entityv1.FieldType_FIELD_TYPE_TEXT,
			}},
		}},
		Json: `{"entities":[]}`,
	}, nil
}

const (
	callerID  = "11111111-1111-1111-1111-111111111111"
	profileID = "22222222-2222-2222-2222-222222222222"
	missingID = "99999999-9999-9999-9999-999999999999"
	orgID     = "33333333-3333-3333-3333-333333333333"
)

// dialBuf dials a bufconn listener with insecure credentials.
// Inputs: the listener. Output: a client connection (caller closes it).
func dialBuf(t *testing.T, lis *bufconn.Listener) *grpc.ClientConn {
	t.Helper()
	conn, err := grpc.NewClient(
		"passthrough://bufconn",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// serveBuf starts srv on a bufconn listener until test cleanup.
// Inputs: the server to serve. Output: the listener to dial.
func serveBuf(t *testing.T, srv *grpc.Server) *bufconn.Listener {
	t.Helper()
	lis := bufconn.Listen(1024 * 1024)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	return lis
}

// newTestOrchestraClient wires fake downstreams behind a real Orchestra
// server (with the given logger) on bufconn.
// Inputs: test handle and server logger. Output: the Orchestra client and
// its connection (for health checks).
func newTestOrchestraClient(t *testing.T, logger *slog.Logger) (orchestrav1.OrchestraServiceClient, *grpc.ClientConn) {
	t.Helper()

	userGRPC := grpc.NewServer()
	userv1.RegisterUserServiceServer(userGRPC, &fakeUsers{})
	userConn := dialBuf(t, serveBuf(t, userGRPC))

	membershipGRPC := grpc.NewServer()
	membershipv1.RegisterMembershipServiceServer(membershipGRPC, &fakeMemberships{})
	membershipConn := dialBuf(t, serveBuf(t, membershipGRPC))

	entityGRPC := grpc.NewServer()
	entityv1.RegisterEntityServiceServer(entityGRPC, &fakeEntities{})
	entityConn := dialBuf(t, serveBuf(t, entityGRPC))

	identityGRPC := grpc.NewServer()
	identityv1.RegisterIdentityServiceServer(identityGRPC, &fakeIdentities{})
	identityConn := dialBuf(t, serveBuf(t, identityGRPC))

	recordGRPC := grpc.NewServer()
	recordv1.RegisterRecordServiceServer(recordGRPC, &fakeRecords{})
	recordConn := dialBuf(t, serveBuf(t, recordGRPC))

	orchestraService := orchestration.New(
		userv1.NewUserServiceClient(userConn),
		membershipv1.NewMembershipServiceClient(membershipConn),
		entityv1.NewEntityServiceClient(entityConn),
		recordv1.NewRecordServiceClient(recordConn),
		identityv1.NewIdentityServiceClient(identityConn),
		logger,
		time.Second,
	)
	orchestraGRPC, _ := NewGRPCServer(orchestraService, logger)
	conn := dialBuf(t, serveBuf(t, orchestraGRPC))
	return orchestrav1.NewOrchestraServiceClient(conn), conn
}

// TestOrchestraEndToEnd runs the real Orchestra server and generated
// clients over bufconn against fake downstream servers.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestOrchestraEndToEnd(t *testing.T) {
	client, _ := newTestOrchestraClient(t, slog.New(slog.DiscardHandler))

	ctx := metadata.AppendToOutgoingContext(context.Background(), auth.MetadataKey, callerID)

	profile, err := client.GetUserProfile(ctx, &orchestrav1.GetUserProfileRequest{InternalId: profileID})
	require.NoError(t, err)
	assert.Equal(t, "Ada", profile.GetProfile().GetName())

	_, err = client.GetUserProfile(ctx, &orchestrav1.GetUserProfileRequest{InternalId: missingID})
	require.Error(t, err)
	assert.Equal(t, codes.NotFound, status.Code(err), "downstream NotFound passes through unchanged")

	orgs, err := client.ListMyOrganizations(ctx, &orchestrav1.ListMyOrganizationsRequest{})
	require.NoError(t, err)
	require.Len(t, orgs.GetOrganizations(), 1)
	assert.Equal(t, orgID, orgs.GetOrganizations()[0].GetOrganizationId())

	bootstrap, err := client.GetBootstrap(ctx, &orchestrav1.GetBootstrapRequest{InternalId: profileID})
	require.NoError(t, err)
	assert.Equal(t, "Ada", bootstrap.GetProfile().GetName())
	require.Len(t, bootstrap.GetOrganizations(), 1)
	assert.Equal(t, orgID, bootstrap.GetOrganizations()[0].GetOrganizationId())

	bootstrap, err = client.GetBootstrap(ctx, &orchestrav1.GetBootstrapRequest{InternalId: missingID})
	require.NoError(t, err)
	assert.Nil(t, bootstrap.GetProfile(), "missing profile is absent, not an error, in bootstrap")

	members, err := client.GetOrganizationMembers(ctx, &orchestrav1.GetOrganizationMembersRequest{OrganizationId: orgID})
	require.NoError(t, err)
	require.Len(t, members.GetMembers(), 1)
	assert.Equal(t, "Ada", members.GetMembers()[0].GetName())
	assert.True(t, members.GetCanManageMembers())
	assert.Equal(t, callerID, members.GetCurrentUserId())

	roles, err := client.GetOrganizationRoles(ctx, &orchestrav1.GetOrganizationRolesRequest{OrganizationId: orgID})
	require.NoError(t, err)
	assert.True(t, roles.GetCanManageRoles())

	perms, err := client.GetOrganizationPermissions(ctx, &orchestrav1.GetOrganizationPermissionsRequest{OrganizationId: orgID})
	require.NoError(t, err)
	assert.True(t, perms.GetHasEffectivePermissions())

	schema, err := client.GetOrganizationEntities(ctx, &orchestrav1.GetOrganizationEntitiesRequest{OrganizationId: orgID})
	require.NoError(t, err)
	require.Len(t, schema.GetEntities(), 1)
	assert.Equal(t, "text", schema.GetEntities()[0].GetFields()[0].GetFieldType())
	assert.True(t, schema.GetCanCreateRecords())

	_, err = client.GetOrganizationMembers(ctx, &orchestrav1.GetOrganizationMembersRequest{OrganizationId: missingID})
	require.Error(t, err)
	assert.Equal(t, codes.NotFound, status.Code(err), "gate: unknown org is NotFound")

	ensured, err := client.EnsureUser(context.Background(), &orchestrav1.EnsureUserRequest{
		Provider: "google", ProviderSubject: "sub-1", Email: "ada@example.com",
	})
	require.NoError(t, err, "EnsureUser needs no caller metadata (sign-in)")
	assert.Equal(t, profileID, ensured.GetUserId())

	created, err := client.CreateOrganizationWithDefaults(ctx, &orchestrav1.CreateOrganizationWithDefaultsRequest{
		Name: "Acme", Slug: "acme",
	})
	require.NoError(t, err)
	assert.Equal(t, orgID, created.GetOrganization().GetOrganizationId())
	assert.Equal(t, int32(1), created.GetSeededEntityCount())

	_, err = client.ListMyOrganizations(context.Background(), &orchestrav1.ListMyOrganizationsRequest{})
	require.Error(t, err)
	assert.Equal(t, codes.Unauthenticated, status.Code(err), "missing x-user-id is rejected by the interceptor")
}

// ListMembers returns one member used by the screen e2e calls.
// Inputs: ctx (ignored) and request. Output: one member.
func (f *fakeMemberships) ListMembers(_ context.Context, _ *membershipv1.ListMembersRequest) (*membershipv1.ListMembersResponse, error) {
	return &membershipv1.ListMembersResponse{Members: []*membershipv1.Member{
		{OrganizationId: orgID, InternalId: profileID, Status: "active"},
	}}, nil
}

// ListRoles returns one role for the screen e2e calls.
// Inputs: ctx (ignored) and request. Output: one role.
func (f *fakeMemberships) ListRoles(_ context.Context, _ *membershipv1.ListRolesRequest) (*membershipv1.ListRolesResponse, error) {
	return &membershipv1.ListRolesResponse{Roles: []*membershipv1.Role{
		{RoleId: "r1", OrganizationId: orgID, Name: "Sales"},
	}}, nil
}

// ListPermissions returns one catalogue entry for the screen e2e calls.
// Inputs: ctx (ignored) and request. Output: one permission.
func (f *fakeMemberships) ListPermissions(_ context.Context, _ *membershipv1.ListPermissionsRequest) (*membershipv1.ListPermissionsResponse, error) {
	return &membershipv1.ListPermissionsResponse{Permissions: []*membershipv1.Permission{
		{PermissionId: "p1", Code: "record.read"},
	}}, nil
}

// CheckPermission allows everything for the screen e2e calls.
// Inputs: ctx (ignored) and request. Output: allowed=true.
func (f *fakeMemberships) CheckPermission(_ context.Context, _ *membershipv1.CheckPermissionRequest) (*membershipv1.CheckPermissionResponse, error) {
	return &membershipv1.CheckPermissionResponse{Allowed: true, Permission: "org.roles.manage"}, nil
}

// CheckPermissions allows everything requested for the screen e2e calls.
// Inputs: ctx (ignored) and request. Output: per-code true results.
func (f *fakeMemberships) CheckPermissions(_ context.Context, in *membershipv1.CheckPermissionsRequest) (*membershipv1.CheckPermissionsResponse, error) {
	results := map[string]bool{}
	for _, code := range in.GetPermissions() {
		results[code] = true
	}
	return &membershipv1.CheckPermissionsResponse{Allowed: true, Results: results}, nil
}

// GetEffectivePermissions returns one code for the screen e2e calls.
// Inputs: ctx (ignored) and request. Output: record.read.
func (f *fakeMemberships) GetEffectivePermissions(_ context.Context, _ *membershipv1.GetEffectivePermissionsRequest) (*membershipv1.EffectivePermissions, error) {
	return &membershipv1.EffectivePermissions{Permissions: []string{"record.read"}}, nil
}

// fakeIdentities is an in-memory identity.v1.IdentityServiceServer.
// Input: GetOrCreateRequest. Output: the fixed profile user id.
type fakeIdentities struct {
	identityv1.UnimplementedIdentityServiceServer
}

// GetOrCreate returns the fixed user id for any identity.
// Inputs: ctx (ignored) and request. Output: fixed user.
func (f *fakeIdentities) GetOrCreate(_ context.Context, _ *identityv1.GetOrCreateRequest) (*identityv1.User, error) {
	return &identityv1.User{Id: profileID}, nil
}

// CreateOrganization returns a fixed organization for the workflow e2e.
// Inputs: ctx (ignored) and request. Output: fixed org.
func (f *fakeMemberships) CreateOrganization(_ context.Context, _ *membershipv1.CreateOrganizationRequest) (*membershipv1.Organization, error) {
	return &membershipv1.Organization{OrganizationId: orgID, Slug: "acme", Status: "active"}, nil
}

// UpsertUser echoes an upserted profile for the workflow e2e.
// Inputs: ctx (ignored) and request. Output: profile from the request.
func (f *fakeUsers) UpsertUser(_ context.Context, in *userv1.UpsertUserRequest) (*userv1.User, error) {
	return &userv1.User{InternalId: in.GetInternalId(), Name: in.GetName(), AvatarUrl: in.GetAvatarUrl()}, nil
}

// SeedDefaultEntities returns one seeded entity for the workflow e2e.
// Inputs: ctx (ignored) and request. Output: one entity.
func (f *fakeEntities) SeedDefaultEntities(_ context.Context, _ *entityv1.SeedDefaultEntitiesRequest) (*entityv1.SeedDefaultEntitiesResponse, error) {
	return &entityv1.SeedDefaultEntitiesResponse{Entities: []*entityv1.EntityDefinition{
		{Id: "55555555-5555-5555-5555-555555555555", Name: "account"},
	}}, nil
}

// fakeRecords is an in-memory record.v1.RecordServiceServer for integration tests.
type fakeRecords struct {
	recordv1.UnimplementedRecordServiceServer
}

// ListRecords returns one canned record.
func (f *fakeRecords) ListRecords(_ context.Context, _ *recordv1.ListRecordsRequest) (*recordv1.ListRecordsResponse, error) {
	return &recordv1.ListRecordsResponse{
		Records: []*recordv1.Record{{Id: "rec-1", OrganizationId: orgID}},
		TotalCount: 1,
	}, nil
}

// CreateRecord echoes a created record.
func (f *fakeRecords) CreateRecord(_ context.Context, in *recordv1.CreateRecordRequest) (*recordv1.CreateRecordResponse, error) {
	return &recordv1.CreateRecordResponse{Record: &recordv1.Record{
		Id:                 "rec-1",
		OrganizationId:     in.GetOrganizationId(),
		EntityDefinitionId: in.GetEntityDefinitionId(),
		Data:               in.GetData(),
	}}, nil
}

// GetRecord returns the canned record.
func (f *fakeRecords) GetRecord(_ context.Context, in *recordv1.GetRecordRequest) (*recordv1.GetRecordResponse, error) {
	return &recordv1.GetRecordResponse{Record: &recordv1.Record{
		Id:                 in.GetRecordId(),
		OrganizationId:     in.GetOrganizationId(),
		EntityDefinitionId: "ent-1",
	}}, nil
}

// UpdateRecord echoes an updated record.
func (f *fakeRecords) UpdateRecord(_ context.Context, in *recordv1.UpdateRecordRequest) (*recordv1.UpdateRecordResponse, error) {
	return &recordv1.UpdateRecordResponse{Record: &recordv1.Record{
		Id:                 in.GetRecordId(),
		OrganizationId:     in.GetOrganizationId(),
		EntityDefinitionId: "ent-1",
		Data:               in.GetData(),
	}}, nil
}

// DeleteRecord returns empty success.
func (f *fakeRecords) DeleteRecord(_ context.Context, _ *recordv1.DeleteRecordRequest) (*emptypb.Empty, error) {
	return &emptypb.Empty{}, nil
}

// ListFilterableFields returns one canned field.
func (f *fakeRecords) ListFilterableFields(_ context.Context, _ *recordv1.ListFilterableFieldsRequest) (*recordv1.ListFilterableFieldsResponse, error) {
	return &recordv1.ListFilterableFieldsResponse{Fields: []*recordv1.FilterableField{
		{Name: "name", FieldType: "text", Operators: []string{"eq"}},
	}}, nil
}
