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

// CreateEntity is a thin pass-through: gate on organization membership,
// then create the entity via the entity service. The entity service owns
// validation (name uniqueness, reserved field type names, etc.) and audit.
// Inputs: ctx carrying x-user-id, organization_id, name, display_name,
// description. Output: the created entity.
// Errors: Unauthenticated, InvalidArgument, NotFound, otherwise the
// downstream code unchanged.
func (s *Service) CreateEntity(ctx context.Context, req *orchestrav1.CreateEntityRequest) (*orchestrav1.CreateEntityResponse, error) {
	const movement = "CreateEntity"

	if _, ok := auth.UserIDFromContext(ctx); !ok {
		s.logRejected(ctx, movement, "missing_caller")
		return nil, status.Error(codes.Unauthenticated, "x-user-id metadata is required")
	}
	orgID, err := s.validateOrgID(ctx, movement, req.GetOrganizationId())
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.GetName()) == "" {
		s.logRejected(ctx, movement, "invalid_name")
		return nil, status.Error(codes.InvalidArgument, "name is required")
	}

	callCtx, cancel := context.WithTimeout(auth.OutgoingContext(ctx), s.DownstreamTimeout)
	defer cancel()

	if err := s.requireOrgMembership(callCtx, movement, orgID); err != nil {
		return nil, err
	}

	s.logMovementStart(ctx, movement, "entity.CreateEntity", "organization_id", orgID, "name", req.GetName())
	start := time.Now()
	entity, err := s.Entities.CreateEntity(callCtx, &entityv1.CreateEntityRequest{
		OrganizationId: orgID,
		Name:           req.GetName(),
		DisplayName:    req.GetDisplayName(),
		Description:    req.GetDescription(),
		IsAgentic:      req.GetIsAgentic(),
	})
	if err != nil {
		s.logMovementFailure(ctx, movement, "entity.CreateEntity", start, err)
		return nil, err
	}
	if entity == nil {
		err := status.Error(codes.Internal, "entity service returned no entity")
		s.logMovementFailure(ctx, movement, "entity.CreateEntity", start, err)
		return nil, err
	}
	s.logMovementSuccess(ctx, movement, "entity.CreateEntity", start)

	return &orchestrav1.CreateEntityResponse{Entity: MapEntityDefinition(entity.GetEntity())}, nil
}
