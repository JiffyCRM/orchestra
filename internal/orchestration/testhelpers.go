package orchestration

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/structpb"

	entityv1 "github.com/JiffyCRM/orchestra/api/entity/v1"
	identityv1 "github.com/JiffyCRM/orchestra/api/identity/v1"
	membershipv1 "github.com/JiffyCRM/orchestra/api/membership/v1"
	recordv1 "github.com/JiffyCRM/orchestra/api/record/v1"
	userv1 "github.com/JiffyCRM/orchestra/api/user/v1"
	"github.com/JiffyCRM/orchestra/internal/auth"
)

// TestLogger returns a discard logger so expected failures stay quiet.
// Input: none. Output: a logger that drops every record.
func TestLogger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

// FakeUserReader records calls and returns a canned response/error.
type FakeUserReader struct {
	mu                sync.Mutex
	User              *userv1.User
	UpsertUserResp    *userv1.User
	UpsertErr         error
	UpsertCalls       int
	GotUpsertID       string
	GotUpsertName     string
	GotUpsertCallerID string
	Err               error
	Block             bool
	Calls             int
	GotTarget         string
	GotCallerID       string
	DeleteUserErr     error
	DeleteUserCalls   int
	GotDeleteUserID   string
}

// GetUser records the target and the forwarded x-user-id metadata.
// Inputs: downstream ctx and request. Output: the canned user or error.
func (f *FakeUserReader) GetUser(ctx context.Context, in *userv1.GetUserRequest, _ ...grpc.CallOption) (*userv1.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Calls++
	f.GotTarget = in.GetInternalId()
	if md, ok := metadata.FromOutgoingContext(ctx); ok {
		if values := md.Get(auth.MetadataKey); len(values) == 1 {
			f.GotCallerID = values[0]
		}
	}
	if f.Block {
		<-ctx.Done()
		return nil, status.FromContextError(ctx.Err()).Err()
	}
	return f.User, f.Err
}

// UpsertUser records the synthesized caller metadata and request.
// Inputs: downstream ctx and request. Output: canned upserted user or error.
func (f *FakeUserReader) UpsertUser(ctx context.Context, in *userv1.UpsertUserRequest, _ ...grpc.CallOption) (*userv1.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.UpsertCalls++
	f.GotUpsertID = in.GetInternalId()
	f.GotUpsertName = in.GetName()
	if md, ok := metadata.FromOutgoingContext(ctx); ok {
		if values := md.Get(auth.MetadataKey); len(values) == 1 {
			f.GotUpsertCallerID = values[0]
		}
	}
	return f.UpsertUserResp, f.UpsertErr
}

// DeleteUser records the synthesized caller metadata and request.
// Inputs: downstream ctx and request. Output: empty or error.
func (f *FakeUserReader) DeleteUser(ctx context.Context, in *userv1.DeleteUserRequest, _ ...grpc.CallOption) (*emptypb.Empty, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.DeleteUserCalls++
	f.GotDeleteUserID = in.GetInternalId()
	if md, ok := metadata.FromOutgoingContext(ctx); ok {
		if values := md.Get(auth.MetadataKey); len(values) == 1 {
			f.GotUpsertCallerID = values[0]
		}
	}
	if f.DeleteUserErr != nil {
		return nil, f.DeleteUserErr
	}
	return &emptypb.Empty{}, nil
}

// FakeMembershipReader records calls and returns canned responses/errors.
type FakeMembershipReader struct {
	Resp              *membershipv1.ListOrganizationsResponse
	Err               error
	Block             bool
	Calls             int
	GotCallerID       string

	PermsResp        *membershipv1.EffectivePermissions
	PermsErr         error
	PermsCalls       int
	GotPermsOrgID    string
	GotPermsCallerID string

	MembersResp    *membershipv1.ListMembersResponse
	MembersErr     error
	MembersCalls   int
	RolesResp      *membershipv1.ListRolesResponse
	RolesErr       error
	RolesCalls     int
	CatalogueResp  *membershipv1.ListPermissionsResponse
	CatalogueErr   error
	CatalogueCalls int
	CheckResp      *membershipv1.CheckPermissionResponse
	CheckErr       error
	CheckCalls     int
	ChecksResp     *membershipv1.CheckPermissionsResponse
	CreateResp     *membershipv1.Organization
	CreateErr      error
	CreateCalls    int
	GotCreateName  string
	GotCreateSlug  string
	ChecksErr      error
	ChecksCalls    int
	GotChecks      []string

	// Role mutations
	CreateRoleResp     *membershipv1.Role
	CreateRoleErr      error
	CreateRoleCalls    int
	GotCreateRoleOrgID string
	GotCreateRoleName  string

	UpdateRoleResp     *membershipv1.Role
	UpdateRoleErr      error
	UpdateRoleCalls    int
	GotUpdateRoleOrgID string
	GotUpdateRoleID    string

	DeleteRoleErr      error
	DeleteRoleCalls    int
	GotDeleteRoleOrgID string
	GotDeleteRoleID    string

	ReorderRolesResp     *membershipv1.ListRolesResponse
	ReorderRolesErr      error
	ReorderRolesCalls    int
	GotReorderRolesOrgID string

	AssignRoleResp     *membershipv1.Member
	AssignRoleErr      error
	AssignRoleCalls    int
	GotAssignRoleOrgID   string
	GotAssignRoleInternalID string

	RemoveRoleResp     *membershipv1.Member
	RemoveRoleErr      error
	RemoveRoleCalls    int
	GotRemoveRoleOrgID   string
	GotRemoveRoleInternalID string

	RemoveMemberErr      error
	RemoveMemberCalls    int
	GotRemoveMemberOrgID string
	GotRemoveMemberInternalID string

	// Invitations
	CreateInvitationResp     *membershipv1.CreateInvitationResponse
	CreateInvitationErr      error
	CreateInvitationCalls    int
	GotCreateInvitationOrgID string
	GotCreateInvitationEmail string

	AcceptInvitationResp     *membershipv1.Member
	AcceptInvitationErr      error
	AcceptInvitationCalls    int
	GotAcceptInvitationToken string
}

// ListMyOrganizations records the forwarded x-user-id metadata.
// Inputs: downstream ctx and request. Output: the canned response or error.
func (f *FakeMembershipReader) ListMyOrganizations(ctx context.Context, _ *membershipv1.ListMyOrganizationsRequest, _ ...grpc.CallOption) (*membershipv1.ListOrganizationsResponse, error) {
	f.Calls++
	if md, ok := metadata.FromOutgoingContext(ctx); ok {
		if values := md.Get(auth.MetadataKey); len(values) == 1 {
			f.GotCallerID = values[0]
		}
	}
	if f.Block {
		<-ctx.Done()
		return nil, status.FromContextError(ctx.Err()).Err()
	}
	return f.Resp, f.Err
}

// GetEffectivePermissions records the org and forwarded x-user-id metadata.
// Inputs: downstream ctx and request. Output: canned permissions or error.
func (f *FakeMembershipReader) GetEffectivePermissions(ctx context.Context, in *membershipv1.GetEffectivePermissionsRequest, _ ...grpc.CallOption) (*membershipv1.EffectivePermissions, error) {
	f.PermsCalls++
	f.GotPermsOrgID = in.GetOrganizationId()
	if md, ok := metadata.FromOutgoingContext(ctx); ok {
		if values := md.Get(auth.MetadataKey); len(values) == 1 {
			f.GotPermsCallerID = values[0]
		}
	}
	if f.Block {
		<-ctx.Done()
		return nil, status.FromContextError(ctx.Err()).Err()
	}
	return f.PermsResp, f.PermsErr
}

// ListMembers returns the canned members or error.
// Inputs: downstream ctx and request. Output: canned response or error.
func (f *FakeMembershipReader) ListMembers(ctx context.Context, _ *membershipv1.ListMembersRequest, _ ...grpc.CallOption) (*membershipv1.ListMembersResponse, error) {
	f.MembersCalls++
	return f.MembersResp, f.MembersErr
}

// ListRoles returns the canned roles or error.
// Inputs: downstream ctx and request. Output: canned response or error.
func (f *FakeMembershipReader) ListRoles(ctx context.Context, _ *membershipv1.ListRolesRequest, _ ...grpc.CallOption) (*membershipv1.ListRolesResponse, error) {
	f.RolesCalls++
	return f.RolesResp, f.RolesErr
}

// ListPermissions returns the canned catalogue or error.
// Inputs: downstream ctx and request. Output: canned response or error.
func (f *FakeMembershipReader) ListPermissions(ctx context.Context, _ *membershipv1.ListPermissionsRequest, _ ...grpc.CallOption) (*membershipv1.ListPermissionsResponse, error) {
	f.CatalogueCalls++
	return f.CatalogueResp, f.CatalogueErr
}

// CheckPermission returns the canned single check or error.
// Inputs: downstream ctx and request. Output: canned response or error.
func (f *FakeMembershipReader) CheckPermission(ctx context.Context, _ *membershipv1.CheckPermissionRequest, _ ...grpc.CallOption) (*membershipv1.CheckPermissionResponse, error) {
	f.CheckCalls++
	return f.CheckResp, f.CheckErr
}

// CheckPermissions records requested codes, returns canned batch or error.
// Inputs: downstream ctx and request. Output: canned response or error.
func (f *FakeMembershipReader) CheckPermissions(ctx context.Context, in *membershipv1.CheckPermissionsRequest, _ ...grpc.CallOption) (*membershipv1.CheckPermissionsResponse, error) {
	f.ChecksCalls++
	f.GotChecks = append([]string(nil), in.GetPermissions()...)
	return f.ChecksResp, f.ChecksErr
}

// CreateOrganization records the request and returns canned org or error.
// Inputs: downstream ctx and request. Output: canned organization or error.
func (f *FakeMembershipReader) CreateOrganization(ctx context.Context, in *membershipv1.CreateOrganizationRequest, _ ...grpc.CallOption) (*membershipv1.Organization, error) {
	f.CreateCalls++
	f.GotCreateName = in.GetName()
	f.GotCreateSlug = in.GetSlug()
	return f.CreateResp, f.CreateErr
}

// FakeEntityReader records calls and returns canned responses/errors.
type FakeEntityReader struct {
	SeedResp         *entityv1.SeedDefaultEntitiesResponse
	SeedErr          error
	SeedCalls        int
	GotSeedOrgID     string
	GotSeedCreatedBy string
	GotSeedCallerID  string
	Resp             *entityv1.GetOrganizationEntitiesJsonResponse
	Err              error
	Calls            int
	GotOrgID         string
	GotCallerID      string

	// Entity mutations
	CreateEntityResp     *entityv1.CreateEntityResponse
	CreateEntityErr      error
	CreateEntityCalls    int
	GotCreateEntityOrgID string
	GotCreateEntityName  string

	UpdateEntityResp     *entityv1.UpdateEntityResponse
	UpdateEntityErr      error
	UpdateEntityCalls    int
	GotUpdateEntityOrgID string
	GotUpdateEntityID    string

	DeleteEntityErr      error
	DeleteEntityCalls    int
	GotDeleteEntityOrgID string
	GotDeleteEntityID    string

	// Field mutations
	CreateFieldResp     *entityv1.CreateFieldResponse
	CreateFieldErr      error
	CreateFieldCalls    int
	GotCreateFieldOrgID string
	GotCreateFieldEntityID string
	GotCreateFieldName   string

	UpdateFieldResp     *entityv1.UpdateFieldResponse
	UpdateFieldErr      error
	UpdateFieldCalls    int
	GotUpdateFieldOrgID string
	GotUpdateFieldID    string

	DeleteFieldErr      error
	DeleteFieldCalls    int
	GotDeleteFieldOrgID string
	GotDeleteFieldID    string
}

// GetOrganizationEntitiesJson records org and caller metadata.
// Inputs: downstream ctx and request. Output: canned response or error.
func (f *FakeEntityReader) GetOrganizationEntitiesJson(ctx context.Context, in *entityv1.GetOrganizationEntitiesJsonRequest, _ ...grpc.CallOption) (*entityv1.GetOrganizationEntitiesJsonResponse, error) {
	f.Calls++
	f.GotOrgID = in.GetOrganizationId()
	if md, ok := metadata.FromOutgoingContext(ctx); ok {
		if values := md.Get(auth.MetadataKey); len(values) == 1 {
			f.GotCallerID = values[0]
		}
	}
	return f.Resp, f.Err
}

// SeedDefaultEntities records org/creator/caller and returns canned seed.
// Inputs: downstream ctx and request. Output: canned response or error.
func (f *FakeEntityReader) SeedDefaultEntities(ctx context.Context, in *entityv1.SeedDefaultEntitiesRequest, _ ...grpc.CallOption) (*entityv1.SeedDefaultEntitiesResponse, error) {
	f.SeedCalls++
	f.GotSeedOrgID = in.GetOrganizationId()
	f.GotSeedCreatedBy = in.GetCreatedBy()
	if md, ok := metadata.FromOutgoingContext(ctx); ok {
		if values := md.Get(auth.MetadataKey); len(values) == 1 {
			f.GotSeedCallerID = values[0]
		}
	}
	return f.SeedResp, f.SeedErr
}

// FakeIdentityReader records GetOrCreate calls and returns canned user.
type FakeIdentityReader struct {
	User        *identityv1.User
	Providers   []*identityv1.ProviderAccount
	Err         error
	Calls       int
	GotProvider string
	GotSubject  string
	GotEmail    string
	GotMetadata bool
}

// GetOrCreate records the request and whether caller metadata was sent.
// Inputs: downstream ctx (must carry no x-user-id) and request.
// Output: canned identity user or error.
func (f *FakeIdentityReader) GetOrCreate(ctx context.Context, in *identityv1.GetOrCreateRequest, _ ...grpc.CallOption) (*identityv1.User, error) {
	f.Calls++
	f.GotProvider = in.GetProvider()
	f.GotSubject = in.GetProviderSubject()
	f.GotEmail = in.GetEmail()
	if md, ok := metadata.FromOutgoingContext(ctx); ok {
		f.GotMetadata = len(md.Get(auth.MetadataKey)) > 0
	}
	return f.User, f.Err
}

// ListProviders records the caller user ID and returns canned providers.
// Inputs: downstream ctx and request. Output: canned provider list or error.
func (f *FakeIdentityReader) ListProviders(ctx context.Context, in *identityv1.ListProvidersRequest, _ ...grpc.CallOption) (*identityv1.ListProvidersResponse, error) {
	f.Calls++
	if md, ok := metadata.FromOutgoingContext(ctx); ok {
		f.GotMetadata = len(md.Get(auth.MetadataKey)) > 0
	}
	if f.Err != nil {
		return nil, f.Err
	}
	return &identityv1.ListProvidersResponse{Providers: f.Providers}, nil
}

// FakeRecordReader records calls and returns canned responses/errors.
type FakeRecordReader struct {
	Mu               sync.Mutex
	Record           *recordv1.Record
	Records          []*recordv1.Record
	RecordErr        error
	RecordCalls      int
	GotRecordOrgID   string
	GotRecordID      string
	GotRecordData    *structpb.Struct
	GotRecordAgentic bool
	TotalCount       int32
	ListErr          error
	ListCalls        int
	GotListOrgID     string
	GotListEntityID  string
	FilterableResp   *recordv1.ListFilterableFieldsResponse
	FilterableErr    error
	FilterableCalls  int
	GotFilterableOrg string
	GotFilterableEnt string
	CreateResp       *recordv1.CreateRecordResponse
	CreateErr        error
	CreateCalls      int
	GotCreateOrgID   string
	GotCreateEntID   string
	DeleteErr        error
	DeleteCalls      int
	GotDeleteOrgID   string
	GotDeleteRecord  string
}

// CreateRecord records the request and returns canned record or error.
// Inputs: downstream ctx and request. Output: canned record or error.
func (f *FakeRecordReader) CreateRecord(ctx context.Context, in *recordv1.CreateRecordRequest, _ ...grpc.CallOption) (*recordv1.CreateRecordResponse, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.CreateCalls++
	f.GotCreateOrgID = in.GetOrganizationId()
	f.GotCreateEntID = in.GetEntityDefinitionId()
	f.GotRecordData = in.GetData()
	f.GotRecordAgentic = in.GetIsAgentic()
	if md, ok := metadata.FromOutgoingContext(ctx); ok {
		if values := md.Get(auth.MetadataKey); len(values) == 1 {
			_ = values[0]
		}
	}
	if f.CreateErr != nil {
		return nil, f.CreateErr
	}
	return f.CreateResp, nil
}

// GetRecord records the request and returns canned record or error.
// Inputs: downstream ctx and request. Output: canned record or error.
func (f *FakeRecordReader) GetRecord(ctx context.Context, in *recordv1.GetRecordRequest, _ ...grpc.CallOption) (*recordv1.GetRecordResponse, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.RecordCalls++
	f.GotRecordOrgID = in.GetOrganizationId()
	f.GotRecordID = in.GetRecordId()
	if md, ok := metadata.FromOutgoingContext(ctx); ok {
		if values := md.Get(auth.MetadataKey); len(values) == 1 {
			_ = values[0]
		}
	}
	if f.RecordErr != nil {
		return nil, f.RecordErr
	}
	return &recordv1.GetRecordResponse{Record: f.Record}, nil
}

// UpdateRecord records the request and returns canned record or error.
// Inputs: downstream ctx and request. Output: canned record or error.
func (f *FakeRecordReader) UpdateRecord(ctx context.Context, in *recordv1.UpdateRecordRequest, _ ...grpc.CallOption) (*recordv1.UpdateRecordResponse, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.RecordErr != nil {
		return nil, f.RecordErr
	}
	return &recordv1.UpdateRecordResponse{Record: f.Record}, nil
}

// DeleteRecord records the request and returns empty or error.
// Inputs: downstream ctx and request. Output: empty or error.
func (f *FakeRecordReader) DeleteRecord(ctx context.Context, in *recordv1.DeleteRecordRequest, _ ...grpc.CallOption) (*emptypb.Empty, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.DeleteCalls++
	f.GotDeleteOrgID = in.GetOrganizationId()
	f.GotDeleteRecord = in.GetRecordId()
	if f.DeleteErr != nil {
		return nil, f.DeleteErr
	}
	return &emptypb.Empty{}, nil
}

// ListRecords records the request and returns canned records or error.
// Inputs: downstream ctx and request. Output: canned records or error.
func (f *FakeRecordReader) ListRecords(ctx context.Context, in *recordv1.ListRecordsRequest, _ ...grpc.CallOption) (*recordv1.ListRecordsResponse, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.ListCalls++
	f.GotListOrgID = in.GetOrganizationId()
	f.GotListEntityID = in.GetEntityDefinitionId()
	if f.ListErr != nil {
		return nil, f.ListErr
	}
	return &recordv1.ListRecordsResponse{Records: f.Records, TotalCount: f.TotalCount}, nil
}

// ListFilterableFields records the request and returns canned fields or error.
// Inputs: downstream ctx and request. Output: canned fields or error.
func (f *FakeRecordReader) ListFilterableFields(ctx context.Context, in *recordv1.ListFilterableFieldsRequest, _ ...grpc.CallOption) (*recordv1.ListFilterableFieldsResponse, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.FilterableCalls++
	f.GotFilterableOrg = in.GetOrganizationId()
	f.GotFilterableEnt = in.GetEntityDefinitionId()
	if f.FilterableErr != nil {
		return nil, f.FilterableErr
	}
	return f.FilterableResp, nil
}

// CallerID is the test caller UUID.
var CallerID = "11111111-1111-1111-1111-111111111111"

// TargetID is the test target UUID.
var TargetID = "22222222-2222-2222-2222-222222222222"

// BootstrapOrgID is the test bootstrap org UUID.
var BootstrapOrgID = "33333333-3333-3333-3333-333333333333"

// MethodGet is the GetUserProfile method name.
var MethodGet = "/orchestra.v1.OrchestraService/GetUserProfile"

// MethodLst is the ListMyOrganizations method name.
var MethodLst = "/orchestra.v1.OrchestraService/ListMyOrganizations"

// MethodBts is the GetBootstrap method name.
var MethodBts = "/orchestra.v1.OrchestraService/GetBootstrap"

// MethodMem is the GetOrganizationMembers method name.
var MethodMem = "/orchestra.v1.OrchestraService/GetOrganizationMembers"

// MethodRol is the GetOrganizationRoles method name.
var MethodRol = "/orchestra.v1.OrchestraService/GetOrganizationRoles"

// MethodPrm is the GetOrganizationPermissions method name.
var MethodPrm = "/orchestra.v1.OrchestraService/GetOrganizationPermissions"

// MethodEnt is the GetOrganizationEntities method name.
var MethodEnt = "/orchestra.v1.OrchestraService/GetOrganizationEntities"

// IncomingCtx builds an inbound context with x-user-id metadata.
// Input: the caller UUID string (empty omits metadata).
// Output: a context suitable for the auth interceptor.
func IncomingCtx(caller string) context.Context {
	if caller == "" {
		return context.Background()
	}
	return metadata.NewIncomingContext(context.Background(), metadata.Pairs(auth.MetadataKey, caller))
}

// RunThroughAuth runs handler under the auth interceptor, as the server does.
// Inputs: inbound ctx, full method name, and the typed handler closure.
// Output: whatever the handler returns, plus any interceptor/handler error.
func RunThroughAuth(ctx context.Context, method string, handler grpc.UnaryHandler) (any, error) {
	return auth.UnaryServerInterceptor()(ctx, nil, &grpc.UnaryServerInfo{FullMethod: method}, handler)
}

// PassthroughCodes lists every non-OK status code a movement may surface;
// each must reach the caller unchanged.
var PassthroughCodes = []codes.Code{
	codes.Canceled,
	codes.InvalidArgument,
	codes.DeadlineExceeded,
	codes.NotFound,
	codes.AlreadyExists,
	codes.PermissionDenied,
	codes.Unauthenticated,
	codes.FailedPrecondition,
	codes.Aborted,
	codes.OutOfRange,
	codes.Unimplemented,
	codes.Internal,
	codes.Unavailable,
	codes.DataLoss,
	codes.Unknown,
}

// NewBarrier creates a barrier for the given number of parties.
// Barrier releases all waiters once parties callers have arrived.
type Barrier struct {
	Parties int32
	Entered int32
	Release chan struct{}
	Once    sync.Once
}

// Input: party count. Output: the barrier.
func NewBarrier(parties int32) *Barrier {
	return &Barrier{Parties: parties, Release: make(chan struct{})}
}

// Wait blocks until all parties arrive or ctx ends.
// Inputs: ctx. Output: nil on release, ctx err otherwise (as a plain error).
func (b *Barrier) Wait(ctx context.Context) error {
	if atomic.AddInt32(&b.Entered, 1) == b.Parties {
		b.Once.Do(func() { close(b.Release) })
	}
	select {
	case <-b.Release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}



// CreateRole records the request and returns canned role or error.
func (f *FakeMembershipReader) CreateRole(ctx context.Context, in *membershipv1.CreateRoleRequest, _ ...grpc.CallOption) (*membershipv1.Role, error) {
	f.CreateRoleCalls++
	f.GotCreateRoleOrgID = in.GetOrganizationId()
	f.GotCreateRoleName = in.GetName()
	if f.CreateRoleErr != nil {
		return nil, f.CreateRoleErr
	}
	return f.CreateRoleResp, nil
}

// UpdateRole records the request and returns canned role or error.
func (f *FakeMembershipReader) UpdateRole(ctx context.Context, in *membershipv1.UpdateRoleRequest, _ ...grpc.CallOption) (*membershipv1.Role, error) {
	f.UpdateRoleCalls++
	f.GotUpdateRoleOrgID = in.GetOrganizationId()
	f.GotUpdateRoleID = in.GetRoleId()
	if f.UpdateRoleErr != nil {
		return nil, f.UpdateRoleErr
	}
	return f.UpdateRoleResp, nil
}

// DeleteRole records the request and returns empty or error.
func (f *FakeMembershipReader) DeleteRole(ctx context.Context, in *membershipv1.DeleteRoleRequest, _ ...grpc.CallOption) (*emptypb.Empty, error) {
	f.DeleteRoleCalls++
	f.GotDeleteRoleOrgID = in.GetOrganizationId()
	f.GotDeleteRoleID = in.GetRoleId()
	if f.DeleteRoleErr != nil {
		return nil, f.DeleteRoleErr
	}
	return &emptypb.Empty{}, nil
}

// ReorderRoles records the request and returns canned roles or error.
func (f *FakeMembershipReader) ReorderRoles(ctx context.Context, in *membershipv1.ReorderRolesRequest, _ ...grpc.CallOption) (*membershipv1.ListRolesResponse, error) {
	f.ReorderRolesCalls++
	f.GotReorderRolesOrgID = in.GetOrganizationId()
	if f.ReorderRolesErr != nil {
		return nil, f.ReorderRolesErr
	}
	return f.ReorderRolesResp, nil
}

// AssignRoles records the request and returns canned member or error.
func (f *FakeMembershipReader) AssignRoles(ctx context.Context, in *membershipv1.AssignRolesRequest, _ ...grpc.CallOption) (*membershipv1.Member, error) {
	f.AssignRoleCalls++
	f.GotAssignRoleOrgID = in.GetOrganizationId()
	f.GotAssignRoleInternalID = in.GetInternalId()
	if f.AssignRoleErr != nil {
		return nil, f.AssignRoleErr
	}
	return f.AssignRoleResp, nil
}

// RemoveRoles records the request and returns canned member or error.
func (f *FakeMembershipReader) RemoveRoles(ctx context.Context, in *membershipv1.RemoveRolesRequest, _ ...grpc.CallOption) (*membershipv1.Member, error) {
	f.RemoveRoleCalls++
	f.GotRemoveRoleOrgID = in.GetOrganizationId()
	f.GotRemoveRoleInternalID = in.GetInternalId()
	if f.RemoveRoleErr != nil {
		return nil, f.RemoveRoleErr
	}
	return f.RemoveRoleResp, nil
}

// RemoveMember records the request and returns empty or error.
func (f *FakeMembershipReader) RemoveMember(ctx context.Context, in *membershipv1.RemoveMemberRequest, _ ...grpc.CallOption) (*emptypb.Empty, error) {
	f.RemoveMemberCalls++
	f.GotRemoveMemberOrgID = in.GetOrganizationId()
	f.GotRemoveMemberInternalID = in.GetInternalId()
	if f.RemoveMemberErr != nil {
		return nil, f.RemoveMemberErr
	}
	return &emptypb.Empty{}, nil
}

// CreateInvitation records the request and returns canned invitation or error.
func (f *FakeMembershipReader) CreateInvitation(ctx context.Context, in *membershipv1.CreateInvitationRequest, _ ...grpc.CallOption) (*membershipv1.CreateInvitationResponse, error) {
	f.CreateInvitationCalls++
	f.GotCreateInvitationOrgID = in.GetOrganizationId()
	f.GotCreateInvitationEmail = in.GetEmail()
	if f.CreateInvitationErr != nil {
		return nil, f.CreateInvitationErr
	}
	return f.CreateInvitationResp, nil
}

// AcceptInvitation records the request and returns canned member or error.
func (f *FakeMembershipReader) AcceptInvitation(ctx context.Context, in *membershipv1.AcceptInvitationRequest, _ ...grpc.CallOption) (*membershipv1.Member, error) {
	f.AcceptInvitationCalls++
	f.GotAcceptInvitationToken = in.GetToken()
	if f.AcceptInvitationErr != nil {
		return nil, f.AcceptInvitationErr
	}
	return f.AcceptInvitationResp, nil
}

// CreateEntity records the request and returns canned entity or error.
func (f *FakeEntityReader) CreateEntity(ctx context.Context, in *entityv1.CreateEntityRequest, _ ...grpc.CallOption) (*entityv1.CreateEntityResponse, error) {
	f.CreateEntityCalls++
	f.GotCreateEntityOrgID = in.GetOrganizationId()
	f.GotCreateEntityName = in.GetName()
	if f.CreateEntityErr != nil {
		return nil, f.CreateEntityErr
	}
	return f.CreateEntityResp, nil
}

// UpdateEntity records the request and returns canned entity or error.
func (f *FakeEntityReader) UpdateEntity(ctx context.Context, in *entityv1.UpdateEntityRequest, _ ...grpc.CallOption) (*entityv1.UpdateEntityResponse, error) {
	f.UpdateEntityCalls++
	f.GotUpdateEntityOrgID = in.GetOrganizationId()
	f.GotUpdateEntityID = in.GetId()
	if f.UpdateEntityErr != nil {
		return nil, f.UpdateEntityErr
	}
	return f.UpdateEntityResp, nil
}

// DeleteEntity records the request and returns empty or error.
func (f *FakeEntityReader) DeleteEntity(ctx context.Context, in *entityv1.DeleteEntityRequest, _ ...grpc.CallOption) (*entityv1.DeleteEntityResponse, error) {
	f.DeleteEntityCalls++
	f.GotDeleteEntityOrgID = in.GetOrganizationId()
	f.GotDeleteEntityID = in.GetId()
	if f.DeleteEntityErr != nil {
		return nil, f.DeleteEntityErr
	}
	return &entityv1.DeleteEntityResponse{}, nil
}

// CreateField records the request and returns canned field or error.
func (f *FakeEntityReader) CreateField(ctx context.Context, in *entityv1.CreateFieldRequest, _ ...grpc.CallOption) (*entityv1.CreateFieldResponse, error) {
	f.CreateFieldCalls++
	f.GotCreateFieldOrgID = in.GetOrganizationId()
	f.GotCreateFieldEntityID = in.GetEntityId()
	f.GotCreateFieldName = in.GetName()
	if f.CreateFieldErr != nil {
		return nil, f.CreateFieldErr
	}
	return f.CreateFieldResp, nil
}

// UpdateField records the request and returns canned field or error.
func (f *FakeEntityReader) UpdateField(ctx context.Context, in *entityv1.UpdateFieldRequest, _ ...grpc.CallOption) (*entityv1.UpdateFieldResponse, error) {
	f.UpdateFieldCalls++
	f.GotUpdateFieldOrgID = in.GetOrganizationId()
	f.GotUpdateFieldID = in.GetId()
	if f.UpdateFieldErr != nil {
		return nil, f.UpdateFieldErr
	}
	return f.UpdateFieldResp, nil
}

// DeleteField records the request and returns empty or error.
func (f *FakeEntityReader) DeleteField(ctx context.Context, in *entityv1.DeleteFieldRequest, _ ...grpc.CallOption) (*entityv1.DeleteFieldResponse, error) {
	f.DeleteFieldCalls++
	f.GotDeleteFieldOrgID = in.GetOrganizationId()
	f.GotDeleteFieldID = in.GetId()
	if f.DeleteFieldErr != nil {
		return nil, f.DeleteFieldErr
	}
	return &entityv1.DeleteFieldResponse{}, nil
}

// ListEntities records the request and returns canned entities or error.
// ListEntities records the request and returns canned entities or error.
func (f *FakeEntityReader) ListEntities(ctx context.Context, in *entityv1.ListEntitiesRequest, _ ...grpc.CallOption) (*entityv1.ListEntitiesResponse, error) {
	return nil, nil
}

// ListFields records the request and returns canned fields or error.
func (f *FakeEntityReader) ListFields(ctx context.Context, in *entityv1.ListFieldsRequest, _ ...grpc.CallOption) (*entityv1.ListFieldsResponse, error) {
	if f.UpdateFieldErr != nil {
		return nil, f.UpdateFieldErr
	}
	return nil, nil
}
