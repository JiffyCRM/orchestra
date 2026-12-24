package orchestration

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"

	entityv1 "github.com/JiffyCRM/orchestra/api/entity/v1"
	identityv1 "github.com/JiffyCRM/orchestra/api/identity/v1"
	membershipv1 "github.com/JiffyCRM/orchestra/api/membership/v1"
	recordv1 "github.com/JiffyCRM/orchestra/api/record/v1"
	userv1 "github.com/JiffyCRM/orchestra/api/user/v1"
)

// userReader is the subset of the user service Orchestra calls (read-only
// in v1). The real client is userv1.UserServiceClient.
type userReader interface {
	GetUser(ctx context.Context, in *userv1.GetUserRequest, opts ...grpc.CallOption) (*userv1.User, error)
	UpsertUser(ctx context.Context, in *userv1.UpsertUserRequest, opts ...grpc.CallOption) (*userv1.User, error)
	DeleteUser(ctx context.Context, in *userv1.DeleteUserRequest, opts ...grpc.CallOption) (*emptypb.Empty, error)
}

// membershipReader is the subset of the membership service Orchestra calls.
// The real client is membershipv1.MembershipServiceClient.
type membershipReader interface {
	ListMyOrganizations(ctx context.Context, in *membershipv1.ListMyOrganizationsRequest, opts ...grpc.CallOption) (*membershipv1.ListOrganizationsResponse, error)
	ListMembers(ctx context.Context, in *membershipv1.ListMembersRequest, opts ...grpc.CallOption) (*membershipv1.ListMembersResponse, error)
	ListRoles(ctx context.Context, in *membershipv1.ListRolesRequest, opts ...grpc.CallOption) (*membershipv1.ListRolesResponse, error)
	ListPermissions(ctx context.Context, in *membershipv1.ListPermissionsRequest, opts ...grpc.CallOption) (*membershipv1.ListPermissionsResponse, error)
	CheckPermission(ctx context.Context, in *membershipv1.CheckPermissionRequest, opts ...grpc.CallOption) (*membershipv1.CheckPermissionResponse, error)
	CheckPermissions(ctx context.Context, in *membershipv1.CheckPermissionsRequest, opts ...grpc.CallOption) (*membershipv1.CheckPermissionsResponse, error)
	GetEffectivePermissions(ctx context.Context, in *membershipv1.GetEffectivePermissionsRequest, opts ...grpc.CallOption) (*membershipv1.EffectivePermissions, error)
	CreateOrganization(ctx context.Context, in *membershipv1.CreateOrganizationRequest, opts ...grpc.CallOption) (*membershipv1.Organization, error)
	CreateRole(ctx context.Context, in *membershipv1.CreateRoleRequest, opts ...grpc.CallOption) (*membershipv1.Role, error)
	UpdateRole(ctx context.Context, in *membershipv1.UpdateRoleRequest, opts ...grpc.CallOption) (*membershipv1.Role, error)
	DeleteRole(ctx context.Context, in *membershipv1.DeleteRoleRequest, opts ...grpc.CallOption) (*emptypb.Empty, error)
	ReorderRoles(ctx context.Context, in *membershipv1.ReorderRolesRequest, opts ...grpc.CallOption) (*membershipv1.ListRolesResponse, error)
	AssignRoles(ctx context.Context, in *membershipv1.AssignRolesRequest, opts ...grpc.CallOption) (*membershipv1.Member, error)
	RemoveRoles(ctx context.Context, in *membershipv1.RemoveRolesRequest, opts ...grpc.CallOption) (*membershipv1.Member, error)
	RemoveMember(ctx context.Context, in *membershipv1.RemoveMemberRequest, opts ...grpc.CallOption) (*emptypb.Empty, error)
	CreateInvitation(ctx context.Context, in *membershipv1.CreateInvitationRequest, opts ...grpc.CallOption) (*membershipv1.CreateInvitationResponse, error)
	AcceptInvitation(ctx context.Context, in *membershipv1.AcceptInvitationRequest, opts ...grpc.CallOption) (*membershipv1.Member, error)
}

// entityReader is the subset of the entity service Orchestra calls.
// The real client is entityv1.EntityServiceClient.
type entityReader interface {
	GetOrganizationEntitiesJson(ctx context.Context, in *entityv1.GetOrganizationEntitiesJsonRequest, opts ...grpc.CallOption) (*entityv1.GetOrganizationEntitiesJsonResponse, error)
	SeedDefaultEntities(ctx context.Context, in *entityv1.SeedDefaultEntitiesRequest, opts ...grpc.CallOption) (*entityv1.SeedDefaultEntitiesResponse, error)
	CreateEntity(ctx context.Context, in *entityv1.CreateEntityRequest, opts ...grpc.CallOption) (*entityv1.CreateEntityResponse, error)
	UpdateEntity(ctx context.Context, in *entityv1.UpdateEntityRequest, opts ...grpc.CallOption) (*entityv1.UpdateEntityResponse, error)
	DeleteEntity(ctx context.Context, in *entityv1.DeleteEntityRequest, opts ...grpc.CallOption) (*entityv1.DeleteEntityResponse, error)
	CreateField(ctx context.Context, in *entityv1.CreateFieldRequest, opts ...grpc.CallOption) (*entityv1.CreateFieldResponse, error)
	UpdateField(ctx context.Context, in *entityv1.UpdateFieldRequest, opts ...grpc.CallOption) (*entityv1.UpdateFieldResponse, error)
	DeleteField(ctx context.Context, in *entityv1.DeleteFieldRequest, opts ...grpc.CallOption) (*entityv1.DeleteFieldResponse, error)
	ListEntities(ctx context.Context, in *entityv1.ListEntitiesRequest, opts ...grpc.CallOption) (*entityv1.ListEntitiesResponse, error)
	ListFields(ctx context.Context, in *entityv1.ListFieldsRequest, opts ...grpc.CallOption) (*entityv1.ListFieldsResponse, error)
}

// recordReader is the subset of the record service Orchestra calls.
// The real client is recordv1.RecordServiceClient.
type recordReader interface {
	CreateRecord(ctx context.Context, in *recordv1.CreateRecordRequest, opts ...grpc.CallOption) (*recordv1.CreateRecordResponse, error)
	GetRecord(ctx context.Context, in *recordv1.GetRecordRequest, opts ...grpc.CallOption) (*recordv1.GetRecordResponse, error)
	UpdateRecord(ctx context.Context, in *recordv1.UpdateRecordRequest, opts ...grpc.CallOption) (*recordv1.UpdateRecordResponse, error)
	DeleteRecord(ctx context.Context, in *recordv1.DeleteRecordRequest, opts ...grpc.CallOption) (*emptypb.Empty, error)
	ListRecords(ctx context.Context, in *recordv1.ListRecordsRequest, opts ...grpc.CallOption) (*recordv1.ListRecordsResponse, error)
	ListFilterableFields(ctx context.Context, in *recordv1.ListFilterableFieldsRequest, opts ...grpc.CallOption) (*recordv1.ListFilterableFieldsResponse, error)
}

// identityReader is the subset of identity-link Orchestra calls (sign-in
// entry point only). The real client is identityv1.IdentityServiceClient.
type identityReader interface {
	GetOrCreate(ctx context.Context, in *identityv1.GetOrCreateRequest, opts ...grpc.CallOption) (*identityv1.User, error)
	ListProviders(ctx context.Context, in *identityv1.ListProvidersRequest, opts ...grpc.CallOption) (*identityv1.ListProvidersResponse, error)
}
