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

// ListFields is a thin pass-through: gate on organization membership,
// then list field definitions for one entity via the entity service.
// Inputs: ctx carrying x-user-id, organization_id, entity_id. Output:
// the fields.
// Errors: Unauthenticated, InvalidArgument, NotFound, otherwise the
// downstream code unchanged.
func (s *Service) ListFields(ctx context.Context, req *orchestrav1.ListFieldsRequest) (*orchestrav1.ListFieldsResponse, error) {
	const movement = "ListFields"

	if _, ok := auth.UserIDFromContext(ctx); !ok {
		s.logRejected(ctx, movement, "missing_caller")
		return nil, status.Error(codes.Unauthenticated, "x-user-id metadata is required")
	}
	orgID, err := s.validateOrgID(ctx, movement, req.GetOrganizationId())
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.GetEntityId()) == "" {
		s.logRejected(ctx, movement, "invalid_entity_id")
		return nil, status.Error(codes.InvalidArgument, "entity_id is required")
	}

	callCtx, cancel := context.WithTimeout(auth.OutgoingContext(ctx), s.DownstreamTimeout)
	defer cancel()

	if err := s.requireOrgMembership(callCtx, movement, orgID); err != nil {
		return nil, err
	}

	s.logMovementStart(ctx, movement, "entity.ListFields", "organization_id", orgID, "entity_id", req.GetEntityId())
	start := time.Now()
	resp, err := s.Entities.ListFields(callCtx, &entityv1.ListFieldsRequest{OrganizationId: orgID, EntityId: req.GetEntityId()})
	if err != nil {
		s.logMovementFailure(ctx, movement, "entity.ListFields", start, err)
		return nil, err
	}
	if resp == nil {
		err := status.Error(codes.Internal, "entity service returned no response")
		s.logMovementFailure(ctx, movement, "entity.ListFields", start, err)
		return nil, err
	}
	s.logMovementSuccess(ctx, movement, "entity.ListFields", start, "result_count", len(resp.GetFields()))

	return &orchestrav1.ListFieldsResponse{Fields: mapFieldDefinitions(resp.GetFields())}, nil
}

// mapFieldDefinitions converts multiple field definitions, dropping nils.
// Input: downstream fields. Output: mapped fields in order.
func mapFieldDefinitions(fields []*entityv1.FieldDefinition) []*orchestrav1.FieldDefinition {
	mapped := make([]*orchestrav1.FieldDefinition, 0, len(fields))
	for _, f := range fields {
		if mappedField := MapFieldDefinition(f); mappedField != nil {
			mapped = append(mapped, mappedField)
		}
	}
	return mapped
}
