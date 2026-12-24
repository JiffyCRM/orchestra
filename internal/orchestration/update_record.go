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

// UpdateRecord is a thin pass-through: gate on organization membership,
// then update the record via the record service. `is_agentic` is forwarded
// unchanged from the caller so agent-driven writes audit correctly.
// Inputs: ctx carrying x-user-id, organization_id, record_id, data, and
// is_agentic. Output: the updated record.
// Errors: Unauthenticated, InvalidArgument, NotFound, otherwise the
// downstream code unchanged.
func (s *Service) UpdateRecord(ctx context.Context, req *orchestrav1.UpdateRecordRequest) (*orchestrav1.UpdateRecordResponse, error) {
	const movement = "UpdateRecord"

	if _, ok := auth.UserIDFromContext(ctx); !ok {
		s.logRejected(ctx, movement, "missing_caller")
		return nil, status.Error(codes.Unauthenticated, "x-user-id metadata is required")
	}
	orgID, err := s.validateOrgID(ctx, movement, req.GetOrganizationId())
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.GetRecordId()) == "" {
		s.logRejected(ctx, movement, "invalid_record_id")
		return nil, status.Error(codes.InvalidArgument, "record_id is required")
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

	s.logMovementStart(ctx, movement, "record.UpdateRecord", "organization_id", orgID, "record_id", req.GetRecordId())
	start := time.Now()
	resp, err := s.Records.UpdateRecord(callCtx, &recordv1.UpdateRecordRequest{
		OrganizationId: orgID,
		RecordId:       req.GetRecordId(),
		Data:           req.GetData(),
		IsAgentic:      req.GetIsAgentic(),
	})
	if err != nil {
		s.logMovementFailure(ctx, movement, "record.UpdateRecord", start, err)
		return nil, err
	}
	if resp == nil || resp.GetRecord() == nil {
		err := status.Error(codes.Internal, "record service returned no record")
		s.logMovementFailure(ctx, movement, "record.UpdateRecord", start, err)
		return nil, err
	}
	s.logMovementSuccess(ctx, movement, "record.UpdateRecord", start)

	return &orchestrav1.UpdateRecordResponse{Record: MapRecord(resp.GetRecord())}, nil
}
