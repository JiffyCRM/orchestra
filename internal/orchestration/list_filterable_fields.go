package orchestration

import (
	"context"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	recordv1 "github.com/JiffyCRM/orchestra/api/record/v1"
	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	"github.com/JiffyCRM/orchestra/internal/auth"
)

// ListFilterableFields is a thin pass-through: gate on organization
// membership, then fetch the filterable field metadata via the record
// service.
// Inputs: ctx carrying x-user-id, organization_id, entity_definition_id.
// Output: the filterable fields.
// Errors: Unauthenticated, InvalidArgument, NotFound, otherwise the
// downstream code unchanged.
func (s *Service) ListFilterableFields(ctx context.Context, req *orchestrav1.ListFilterableFieldsRequest) (*orchestrav1.ListFilterableFieldsResponse, error) {
	const movement = "ListFilterableFields"

	if _, ok := auth.UserIDFromContext(ctx); !ok {
		s.logRejected(ctx, movement, "missing_caller")
		return nil, status.Error(codes.Unauthenticated, "x-user-id metadata is required")
	}
	orgID, err := s.validateOrgID(ctx, movement, req.GetOrganizationId())
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.GetEntityDefinitionId()) == "" {
		s.logRejected(ctx, movement, "invalid_entity_definition_id")
		return nil, status.Error(codes.InvalidArgument, "entity_definition_id is required")
	}

	callCtx, cancel := context.WithTimeout(auth.OutgoingContext(ctx), s.DownstreamTimeout)
	defer cancel()

	if err := s.requireOrgMembership(callCtx, movement, orgID); err != nil {
		return nil, err
	}

	s.logMovementStart(ctx, movement, "record.ListFilterableFields", "organization_id", orgID, "entity_definition_id", req.GetEntityDefinitionId())
	start := time.Now()
	resp, err := s.Records.ListFilterableFields(callCtx, &recordv1.ListFilterableFieldsRequest{
		OrganizationId:     orgID,
		EntityDefinitionId: req.GetEntityDefinitionId(),
	})
	if err != nil {
		s.logMovementFailure(ctx, movement, "record.ListFilterableFields", start, err)
		return nil, err
	}
	if resp == nil {
		err := status.Error(codes.Internal, "record service returned no response")
		s.logMovementFailure(ctx, movement, "record.ListFilterableFields", start, err)
		return nil, err
	}
	s.logMovementSuccess(ctx, movement, "record.ListFilterableFields", start, "result_count", len(resp.GetFields()))

	mapped := make([]*orchestrav1.FilterableField, 0, len(resp.GetFields()))
	for _, f := range resp.GetFields() {
		if mappedField := MapFilterableField(f); mappedField != nil {
			mapped = append(mapped, mappedField)
		}
	}

	return &orchestrav1.ListFilterableFieldsResponse{Fields: mapped}, nil
}
