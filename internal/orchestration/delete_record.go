package orchestration

import (
	"context"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	recordv1 "github.com/JiffyCRM/orchestra/api/record/v1"
	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	"github.com/JiffyCRM/orchestra/internal/auth"
)

// DeleteRecord is a thin pass-through: gate on organization membership,
// then delete the record via the record service. `is_agentic` is forwarded
// unchanged from the caller so agent-driven writes audit correctly.
// Inputs: ctx carrying x-user-id, organization_id, record_id, and
// is_agentic. Output: empty success.
// Errors: Unauthenticated, InvalidArgument, NotFound, otherwise the
// downstream code unchanged.
func (s *Service) DeleteRecord(ctx context.Context, req *orchestrav1.DeleteRecordRequest) (*emptypb.Empty, error) {
	const movement = "DeleteRecord"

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

	s.logMovementStart(ctx, movement, "record.DeleteRecord", "organization_id", orgID, "record_id", req.GetRecordId())
	start := time.Now()
	if _, err := s.Records.DeleteRecord(callCtx, &recordv1.DeleteRecordRequest{
		OrganizationId: orgID,
		RecordId:       req.GetRecordId(),
		IsAgentic:      req.GetIsAgentic(),
	}); err != nil {
		s.logMovementFailure(ctx, movement, "record.DeleteRecord", start, err)
		return nil, err
	}
	s.logMovementSuccess(ctx, movement, "record.DeleteRecord", start)

	return &emptypb.Empty{}, nil
}
