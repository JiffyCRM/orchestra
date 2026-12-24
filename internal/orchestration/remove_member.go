package orchestration

import (
	"context"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	membershipv1 "github.com/JiffyCRM/orchestra/api/membership/v1"
	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	"github.com/JiffyCRM/orchestra/internal/auth"
)

// RemoveMember is a thin pass-through: gate on organization membership,
// then remove a member from the organization via the membership service.
// The membership service enforces org.members.manage and role hierarchy
// (actor must be strictly above the target, making self-kick impossible).
// Inputs: ctx carrying x-user-id, organization_id, internal_id. Output:
// empty success.
// Errors: Unauthenticated, InvalidArgument, NotFound, otherwise the
// downstream code unchanged.
func (s *Service) RemoveMember(ctx context.Context, req *orchestrav1.RemoveMemberRequest) (*emptypb.Empty, error) {
	const movement = "RemoveMember"

	if _, ok := auth.UserIDFromContext(ctx); !ok {
		s.logRejected(ctx, movement, "missing_caller")
		return nil, status.Error(codes.Unauthenticated, "x-user-id metadata is required")
	}
	orgID, err := s.validateOrgID(ctx, movement, req.GetOrganizationId())
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.GetInternalId()) == "" {
		s.logRejected(ctx, movement, "invalid_internal_id")
		return nil, status.Error(codes.InvalidArgument, "internal_id is required")
	}

	callCtx, cancel := context.WithTimeout(auth.OutgoingContext(ctx), s.DownstreamTimeout)
	defer cancel()

	if err := s.requireOrgMembership(callCtx, movement, orgID); err != nil {
		return nil, err
	}

	s.logMovementStart(ctx, movement, "membership.RemoveMember", "organization_id", orgID, "internal_id", req.GetInternalId())
	start := time.Now()
	if _, err := s.Memberships.RemoveMember(callCtx, &membershipv1.RemoveMemberRequest{
		OrganizationId: orgID,
		InternalId:     req.GetInternalId(),
		IsAgentic:      req.GetIsAgentic(),
	}); err != nil {
		s.logMovementFailure(ctx, movement, "membership.RemoveMember", start, err)
		return nil, err
	}
	s.logMovementSuccess(ctx, movement, "membership.RemoveMember", start)

	return &emptypb.Empty{}, nil
}
