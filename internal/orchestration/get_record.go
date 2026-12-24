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

// GetRecord is a thin pass-through: gate on organization membership,
// then fetch the record via the record service.
// Inputs: ctx carrying x-user-id, organization_id, record_id. Output:
// the record. Errors: Unauthenticated, InvalidArgument, NotFound (org
// not the caller's or record missing), otherwise the downstream code
// unchanged.
func (s *Service) GetRecord(ctx context.Context, req *orchestrav1.GetRecordRequest) (*orchestrav1.GetRecordResponse, error) {
	const movement = "GetRecord"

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

	callCtx, cancel := context.WithTimeout(auth.OutgoingContext(ctx), s.DownstreamTimeout)
	defer cancel()

	if err := s.requireOrgMembership(callCtx, movement, orgID); err != nil {
		return nil, err
	}

	s.logMovementStart(ctx, movement, "record.GetRecord", "organization_id", orgID, "record_id", req.GetRecordId())
	start := time.Now()
	resp, err := s.Records.GetRecord(callCtx, &recordv1.GetRecordRequest{
		OrganizationId: orgID,
		RecordId:       req.GetRecordId(),
	})
	if err != nil {
		s.logMovementFailure(ctx, movement, "record.GetRecord", start, err)
		return nil, err
	}
	if resp == nil || resp.GetRecord() == nil {
		err := status.Error(codes.Internal, "record service returned no record")
		s.logMovementFailure(ctx, movement, "record.GetRecord", start, err)
		return nil, err
	}
	s.logMovementSuccess(ctx, movement, "record.GetRecord", start)

	return &orchestrav1.GetRecordResponse{Record: MapRecord(resp.GetRecord())}, nil
}
