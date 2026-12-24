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

// UpdateRole is a thin pass-through: gate on organization membership,
// then update the role via the membership service. The membership service
// enforces org.roles.manage, role hierarchy, and that the role sits below
// the caller's highest role.
// Inputs: ctx carrying x-user-id, organization_id, role_id, optional name/
// permissions. Output: the updated role.
// Errors: Unauthenticated, InvalidArgument, NotFound, otherwise the
// downstream code unchanged.
func (s *Service) UpdateRole(ctx context.Context, req *orchestrav1.UpdateRoleRequest) (*orchestrav1.UpdateRoleResponse, error) {
	const movement = "UpdateRole"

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

	s.logMovementStart(ctx, movement, "membership.UpdateRole", "organization_id", orgID, "role_id", req.GetRoleId())
	start := time.Now()
	role, err := s.Memberships.UpdateRole(callCtx, &membershipv1.UpdateRoleRequest{
		OrganizationId:       orgID,
		RoleId:               req.GetRoleId(),
		Name:                 optionalString(req.GetName()),
		Permissions:          req.GetPermissions(),
		ReplacePermissions:   req.GetReplacePermissions(),
		IsAgentic:            req.GetIsAgentic(),
	})
	if err != nil {
		s.logMovementFailure(ctx, movement, "membership.UpdateRole", start, err)
		return nil, err
	}
	if role == nil {
		err := status.Error(codes.Internal, "membership service returned no role")
		s.logMovementFailure(ctx, movement, "membership.UpdateRole", start, err)
		return nil, err
	}
	s.logMovementSuccess(ctx, movement, "membership.UpdateRole", start)

	return &orchestrav1.UpdateRoleResponse{Role: MapRole(role)}, nil
}
