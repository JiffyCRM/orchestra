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

// DeleteRole is a thin pass-through: gate on organization membership,
// then delete the role via the membership service. The membership service
// enforces org.roles.manage and that the role sits below the caller's
// highest role; @everyone and Owner cannot be deleted.
// Inputs: ctx carrying x-user-id, organization_id, role_id. Output:
// empty success.
// Errors: Unauthenticated, InvalidArgument, NotFound, otherwise the
// downstream code unchanged.
func (s *Service) DeleteRole(ctx context.Context, req *orchestrav1.DeleteRoleRequest) (*emptypb.Empty, error) {
	const movement = "DeleteRole"

	if _, ok := auth.UserIDFromContext(ctx); !ok {
		s.logRejected(ctx, movement, "missing_caller")
		return nil, status.Error(codes.Unauthenticated, "x-user-id metadata is required")
	}
	orgID, err := s.validateOrgID(ctx, movement, req.GetOrganizationId())
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.GetRoleId()) == "" {
		s.logRejected(ctx, movement, "invalid_role_id")
		return nil, status.Error(codes.InvalidArgument, "role_id is required")
	}

	callCtx, cancel := context.WithTimeout(auth.OutgoingContext(ctx), s.DownstreamTimeout)
	defer cancel()

	if err := s.requireOrgMembership(callCtx, movement, orgID); err != nil {
		return nil, err
	}

	s.logMovementStart(ctx, movement, "membership.DeleteRole", "organization_id", orgID, "role_id", req.GetRoleId())
	start := time.Now()
	if _, err := s.Memberships.DeleteRole(callCtx, &membershipv1.DeleteRoleRequest{
		OrganizationId: orgID,
		RoleId:         req.GetRoleId(),
		IsAgentic:      req.GetIsAgentic(),
	}); err != nil {
		s.logMovementFailure(ctx, movement, "membership.DeleteRole", start, err)
		return nil, err
	}
	s.logMovementSuccess(ctx, movement, "membership.DeleteRole", start)

	return &emptypb.Empty{}, nil
}
