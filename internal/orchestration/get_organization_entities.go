package orchestration

import (
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	entityv1 "github.com/JiffyCRM/orchestra/api/entity/v1"
	membershipv1 "github.com/JiffyCRM/orchestra/api/membership/v1"
	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	"github.com/JiffyCRM/orchestra/internal/auth"
)

// Capability codes for the entities screen (same codes the UI checks).
const (
	permEntityDelete = "entity.definition.delete"
	permEntityUpdate = "entity.definition.update"
	permRecordCreate = "record.create"
)

// GetOrganizationEntities serves the entities screen in one RPC: org
// gate (sequential), then GetOrganizationEntitiesJson + one batched
// CheckPermissions concurrently. Capabilities are best-effort (false on
// failure), matching the UI BFF; the entity service enforces its own
// permissions per operation regardless. The JSON schema document is
// passed through untouched — the UI still sanitizes it (createdBy
// stripping) before exposing it to the browser. Structured entities map
// created_by out entirely (see mappers.go).
// Inputs: ctx carrying x-user-id and organization_id. Output: entities
// with fields, JSON document, and capability flags. Errors:
// Unauthenticated, InvalidArgument, NotFound (org not the caller's), or
// the entity downstream code.
func (s *Service) GetOrganizationEntities(ctx context.Context, req *orchestrav1.GetOrganizationEntitiesRequest) (*orchestrav1.GetOrganizationEntitiesResponse, error) {
	const movement = "GetOrganizationEntities"

	if !s.requireCaller(ctx, movement) {
		return nil, status.Error(codes.Unauthenticated, "x-user-id metadata is required")
	}
	orgID, err := s.validateOrgID(ctx, movement, req.GetOrganizationId())
	if err != nil {
		return nil, err
	}

	callCtx, cancel := context.WithTimeout(auth.OutgoingContext(ctx), s.DownstreamTimeout)
	defer cancel()

	if err := s.requireOrgMembership(callCtx, movement, orgID); err != nil {
		return nil, err
	}

	var schema *entityv1.GetOrganizationEntitiesJsonResponse
	var canDelete, canUpdate, canCreate bool

	legs := []movementCall{
		{
			name: "entity.GetOrganizationEntitiesJson",
			run: func(ctx context.Context) error {
				s.logMovementStart(ctx, movement, "entity.GetOrganizationEntitiesJson", "organization_id", orgID)
				start := time.Now()
				resp, err := s.Entities.GetOrganizationEntitiesJson(ctx, &entityv1.GetOrganizationEntitiesJsonRequest{OrganizationId: orgID})
				if err != nil {
					s.logMovementFailure(ctx, movement, "entity.GetOrganizationEntitiesJson", start, err)
					return err
				}
				if resp == nil {
					err := status.Error(codes.Internal, "entity service returned no response")
					s.logMovementFailure(ctx, movement, "entity.GetOrganizationEntitiesJson", start, err)
					return err
				}
				schema = resp
				s.logMovementSuccess(ctx, movement, "entity.GetOrganizationEntitiesJson", start, "result_count", len(resp.GetEntities()))
				return nil
			},
		},
		{
			name: "membership.CheckPermissions",
			run: func(ctx context.Context) error {
				s.logMovementStart(ctx, movement, "membership.CheckPermissions", "organization_id", orgID)
				start := time.Now()
				resp, err := s.Memberships.CheckPermissions(ctx, &membershipv1.CheckPermissionsRequest{
					OrganizationId: orgID,
					Permissions:    []string{permEntityDelete, permEntityUpdate, permRecordCreate},
				})
				if err != nil {
					s.logMovementFailure(ctx, movement, "membership.CheckPermissions", start, err)
					return nil // best-effort flags (UI parity)
				}
				if resp == nil {
					err := status.Error(codes.Internal, "membership service returned no response")
					s.logMovementFailure(ctx, movement, "membership.CheckPermissions", start, err)
					return nil
				}
				results := resp.GetResults()
				canDelete = results[permEntityDelete]
				canUpdate = results[permEntityUpdate]
				canCreate = results[permRecordCreate]
				s.logMovementSuccess(ctx, movement, "membership.CheckPermissions", start)
				return nil
			},
		},
	}
	if err := runIndependent(callCtx, legs...); err != nil {
		return nil, err
	}

	return &orchestrav1.GetOrganizationEntitiesResponse{
		Entities:          MapEntitiesWithFields(schema.GetEntities()),
		Json:              schema.GetJson(),
		CanDeleteEntities: canDelete,
		CanUpdateEntities: canUpdate,
		CanCreateRecords:  canCreate,
	}, nil
}
