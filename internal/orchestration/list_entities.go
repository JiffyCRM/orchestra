package orchestration

import (
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	entityv1 "github.com/JiffyCRM/orchestra/api/entity/v1"
	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	"github.com/JiffyCRM/orchestra/internal/auth"
)

// ListEntities is a thin pass-through: gate on organization membership,
// then list entity definitions via the entity service.
// Inputs: ctx carrying x-user-id, organization_id. Output: the entities.
// Errors: Unauthenticated, InvalidArgument, NotFound, otherwise the
// downstream code unchanged.
func (s *Service) ListEntities(ctx context.Context, req *orchestrav1.ListEntitiesRequest) (*orchestrav1.ListEntitiesResponse, error) {
	const movement = "ListEntities"

	if _, ok := auth.UserIDFromContext(ctx); !ok {
		s.logRejected(ctx, movement, "missing_caller")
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

	s.logMovementStart(ctx, movement, "entity.ListEntities", "organization_id", orgID)
	start := time.Now()
	resp, err := s.Entities.ListEntities(callCtx, &entityv1.ListEntitiesRequest{OrganizationId: orgID})
	if err != nil {
		s.logMovementFailure(ctx, movement, "entity.ListEntities", start, err)
		return nil, err
	}
	if resp == nil {
		err := status.Error(codes.Internal, "entity service returned no response")
		s.logMovementFailure(ctx, movement, "entity.ListEntities", start, err)
		return nil, err
	}
	s.logMovementSuccess(ctx, movement, "entity.ListEntities", start, "result_count", len(resp.GetEntities()))

	return &orchestrav1.ListEntitiesResponse{Entities: mapEntityDefinitions(resp.GetEntities())}, nil
}

// mapEntityDefinitions converts multiple entity definitions, dropping nils.
// Input: downstream entities. Output: mapped entities in order.
func mapEntityDefinitions(entities []*entityv1.EntityDefinition) []*orchestrav1.EntityDefinition {
	mapped := make([]*orchestrav1.EntityDefinition, 0, len(entities))
	for _, e := range entities {
		if mappedEntity := MapEntityDefinition(e); mappedEntity != nil {
			mapped = append(mapped, mappedEntity)
		}
	}
	return mapped
}
