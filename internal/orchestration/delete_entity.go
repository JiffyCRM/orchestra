package orchestration

import (
	"context"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	entityv1 "github.com/JiffyCRM/orchestra/api/entity/v1"
	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	"github.com/JiffyCRM/orchestra/internal/auth"
)

// DeleteEntity is a thin pass-through: gate on organization membership,
// then delete the entity via the entity service. The entity service
// enforces org.definition.delete and cascades the entity's fields.
// Inputs: ctx carrying x-user-id, organization_id, id. Output: empty
// success.
// Errors: Unauthenticated, InvalidArgument, NotFound, otherwise the
// downstream code unchanged.
func (s *Service) DeleteEntity(ctx context.Context, req *orchestrav1.DeleteEntityRequest) (*emptypb.Empty, error) {
	const movement = "DeleteEntity"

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

	s.logMovementStart(ctx, movement, "entity.DeleteEntity", "organization_id", orgID, "id", req.GetId())
	start := time.Now()
	if _, err := s.Entities.DeleteEntity(callCtx, &entityv1.DeleteEntityRequest{
		OrganizationId: orgID,
		Id:             req.GetId(),
		IsAgentic:      req.GetIsAgentic(),
	}); err != nil {
		s.logMovementFailure(ctx, movement, "entity.DeleteEntity", start, err)
		return nil, err
	}
	s.logMovementSuccess(ctx, movement, "entity.DeleteEntity", start)

	return &emptypb.Empty{}, nil
}
