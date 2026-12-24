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

// CreateInvitation is a thin pass-through: gate on organization membership,
// then create an invitation via the membership service. The membership
// service enforces org.invitations.manage and that every requested role is
// held by the caller.
// Inputs: ctx carrying x-user-id, organization_id, email, role_ids,
// optional expires_in_hours. Output: the invitation and token.
// Errors: Unauthenticated, InvalidArgument, NotFound, otherwise the
// downstream code unchanged.
func (s *Service) CreateInvitation(ctx context.Context, req *orchestrav1.CreateInvitationRequest) (*orchestrav1.CreateInvitationResponse, error) {
	const movement = "CreateInvitation"

	if _, ok := auth.UserIDFromContext(ctx); !ok {
		s.logRejected(ctx, movement, "missing_caller")
		return nil, status.Error(codes.Unauthenticated, "x-user-id metadata is required")
	}
	orgID, err := s.validateOrgID(ctx, movement, req.GetOrganizationId())
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.GetEmail()) == "" {
		s.logRejected(ctx, movement, "invalid_email")
		return nil, status.Error(codes.InvalidArgument, "email is required")
	}

	callCtx, cancel := context.WithTimeout(auth.OutgoingContext(ctx), s.DownstreamTimeout)
	defer cancel()

	if err := s.requireOrgMembership(callCtx, movement, orgID); err != nil {
		return nil, err
	}

	s.logMovementStart(ctx, movement, "membership.CreateInvitation", "organization_id", orgID, "email", req.GetEmail())
	start := time.Now()
	resp, err := s.Memberships.CreateInvitation(callCtx, &membershipv1.CreateInvitationRequest{
		OrganizationId:   orgID,
		Email:            req.GetEmail(),
		RoleIds:          req.GetRoleIds(),
		ExpiresInHours:   req.GetExpiresInHours(),
	})
	if err != nil {
		s.logMovementFailure(ctx, movement, "membership.CreateInvitation", start, err)
		return nil, err
	}
	if resp == nil {
		err := status.Error(codes.Internal, "membership service returned no invitation")
		s.logMovementFailure(ctx, movement, "membership.CreateInvitation", start, err)
		return nil, err
	}
	s.logMovementSuccess(ctx, movement, "membership.CreateInvitation", start)

	return &orchestrav1.CreateInvitationResponse{
		Invitation: MapInvitation(resp.GetInvitation()),
		Token:      resp.GetToken(),
	}, nil
}
