package orchestration

import (
	"context"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	membershipv1 "github.com/JiffyCRM/orchestra/api/membership/v1"
	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	"github.com/JiffyCRM/orchestra/internal/auth"
)

// AcceptInvitation is a thin pass-through: accept an invitation via the
// membership service. No organization gate is needed here since the
// invitation token identifies the target organization.
// Inputs: ctx carrying x-user-id, token, optional email. Output: the
// member that was created.
// Errors: Unauthenticated, InvalidArgument, NotFound, otherwise the
// downstream code unchanged.
func (s *Service) AcceptInvitation(ctx context.Context, req *orchestrav1.AcceptInvitationRequest) (*orchestrav1.AcceptInvitationResponse, error) {
	const movement = "AcceptInvitation"

	if _, ok := auth.UserIDFromContext(ctx); !ok {
		s.logRejected(ctx, movement, "missing_caller")
		return nil, status.Error(codes.Unauthenticated, "x-user-id metadata is required")
	}
	if strings.TrimSpace(req.GetToken()) == "" {
		s.logRejected(ctx, movement, "invalid_token")
		return nil, status.Error(codes.InvalidArgument, "token is required")
	}

	callCtx, cancel := context.WithTimeout(auth.OutgoingContext(ctx), s.DownstreamTimeout)
	defer cancel()

	s.logMovementStart(ctx, movement, "membership.AcceptInvitation")
	start := time.Now()
	member, err := s.Memberships.AcceptInvitation(callCtx, &membershipv1.AcceptInvitationRequest{
		Token:  req.GetToken(),
		Email:  req.GetEmail(),
	})
	if err != nil {
		s.logMovementFailure(ctx, movement, "membership.AcceptInvitation", start, err)
		return nil, err
	}
	if member == nil {
		err := status.Error(codes.Internal, "membership service returned no member")
		s.logMovementFailure(ctx, movement, "membership.AcceptInvitation", start, err)
		return nil, err
	}
	s.logMovementSuccess(ctx, movement, "membership.AcceptInvitation", start)

	return &orchestrav1.AcceptInvitationResponse{Member: MapMember(member, nil)}, nil
}
