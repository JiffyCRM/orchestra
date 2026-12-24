package orchestration

import (
	"context"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	entityv1 "github.com/JiffyCRM/orchestra/api/entity/v1"
	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	"github.com/JiffyCRM/orchestra/internal/auth"
)

// UpdateEntity is a thin pass-through: gate on organization membership,
// then update the entity via the entity service. The entity service
// enforces org.definition.update and locks default entity descriptions.
// Inputs: ctx carrying x-user-id, organization_id, id, optional
// display_name/description. Output: the updated entity.
// Errors: Unauthenticated, InvalidArgument, NotFound, otherwise the
// downstream code unchanged.
func (s *Service) UpdateEntity(ctx context.Context, req *orchestrav1.UpdateEntityRequest) (*orchestrav1.UpdateEntityResponse, error) {
	const movement = "UpdateEntity"

	if _, ok := auth.UserIDFromContext(ctx); !ok {
		s.logRejected(ctx, movement, "missing_caller")
		return nil, status.Error(codes.Unauthenticated, "x-user-id metadata is required")
	}
	orgID, err := s.validateOrgID(ctx, movement, req.GetOrganizationId())
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.GetId()) == "" {
		s.logRejected(ctx, movement, "invalid_id")
		return nil, status.Error(codes.InvalidArgument, "id is required")
	}

	callCtx, cancel := context.WithTimeout(auth.OutgoingContext(ctx), s.DownstreamTimeout)
	defer cancel()

	if err := s.requireOrgMembership(callCtx, movement, orgID); err != nil {
		return nil, err
	}

	s.logMovementStart(ctx, movement, "entity.UpdateEntity", "organization_id", orgID, "id", req.GetId())
	start := time.Now()
	entity, err := s.Entities.UpdateEntity(callCtx, &entityv1.UpdateEntityRequest{
		OrganizationId: orgID,
		Id:             req.GetId(),
		DisplayName:    optionalString(req.GetDisplayName()),
		Description:    optionalString(req.GetDescription()),
		IsAgentic:      req.GetIsAgentic(),
	})
	if err != nil {
		s.logMovementFailure(ctx, movement, "entity.UpdateEntity", start, err)
		return nil, err
	}
	if entity == nil {
		err := status.Error(codes.Internal, "entity service returned no entity")
		s.logMovementFailure(ctx, movement, "entity.UpdateEntity", start, err)
		return nil, err
	}
	s.logMovementSuccess(ctx, movement, "entity.UpdateEntity", start)

	return &orchestrav1.UpdateEntityResponse{Entity: MapEntityDefinition(entity.GetEntity())}, nil
}

// optionalString returns the proto optional string value or nil when empty.
// Input: the string value. Output: nil when empty, a pointer otherwise.
func optionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
