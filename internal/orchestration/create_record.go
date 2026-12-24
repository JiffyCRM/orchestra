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

// CreateRecord is a thin pass-through: gate on organization membership,
// then create the record via the record service. The record service owns
// validation, field-type checking, and audit. `is_agentic` is forwarded
// unchanged from the caller so agent-driven writes audit correctly.
// Inputs: ctx carrying x-user-id, organization_id, entity_definition_id,
// data, and is_agentic. Output: the created record.
// Errors: Unauthenticated, InvalidArgument, NotFound (org not the caller's),
// otherwise the downstream code unchanged.
func (s *Service) CreateRecord(ctx context.Context, req *orchestrav1.CreateRecordRequest) (*orchestrav1.CreateRecordResponse, error) {
	const movement = "CreateRecord"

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
	if req.GetData() == nil {
		s.logRejected(ctx, movement, "missing_data")
		return nil, status.Error(codes.InvalidArgument, "data is required")
	}

	callCtx, cancel := context.WithTimeout(auth.OutgoingContext(ctx), s.DownstreamTimeout)
	defer cancel()

	if err := s.requireOrgMembership(callCtx, movement, orgID); err != nil {
		return nil, err
	}

	s.logMovementStart(ctx, movement, "record.CreateRecord", "organization_id", orgID, "entity_definition_id", req.GetEntityDefinitionId())
	start := time.Now()
	resp, err := s.Records.CreateRecord(callCtx, &recordv1.CreateRecordRequest{
		OrganizationId:     orgID,
		EntityDefinitionId: req.GetEntityDefinitionId(),
		Data:               req.GetData(),
		IsAgentic:          req.GetIsAgentic(),
	})
	if err != nil {
		s.logMovementFailure(ctx, movement, "record.CreateRecord", start, err)
		return nil, err
	}
	if resp == nil || resp.GetRecord() == nil {
		err := status.Error(codes.Internal, "record service returned no record")
		s.logMovementFailure(ctx, movement, "record.CreateRecord", start, err)
		return nil, err
	}
	s.logMovementSuccess(ctx, movement, "record.CreateRecord", start)

	return &orchestrav1.CreateRecordResponse{Record: MapRecord(resp.GetRecord())}, nil
}
