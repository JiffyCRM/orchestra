package orchestration

import (
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	membershipv1 "github.com/JiffyCRM/orchestra/api/membership/v1"
	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	"github.com/JiffyCRM/orchestra/internal/auth"
)

// ReorderRoles is a thin pass-through: gate on organization membership,
// then persist the new role hierarchy order via the membership service.
// The membership service enforces org.roles.manage and that roleIds
// contains every role below the caller's highest role (excluding
// @everyone), lowest first.
// Inputs: ctx carrying x-user-id, organization_id, role_ids. Output:
// the reordered roles.
// Errors: Unauthenticated, InvalidArgument, NotFound, otherwise the
// downstream code unchanged.
func (s *Service) ReorderRoles(ctx context.Context, req *orchestrav1.ReorderRolesRequest) (*orchestrav1.ReorderRolesResponse, error) {
	const movement = "ReorderRoles"

	if _, ok := auth.UserIDFromContext(ctx); !ok {
		s.logRejected(ctx, movement, "missing_caller")
		return nil, status.Error(codes.Unauthenticated, "x-user-id metadata is required")
	}
	orgID, err := s.validateOrgID(ctx, movement, req.GetOrganizationId())
	if err != nil {
		return nil, err
	}
	if len(req.GetRoleIds()) == 0 {
		s.logRejected(ctx, movement, "invalid_role_ids")
		return nil, status.Error(codes.InvalidArgument, "role_ids is required")
	}

	callCtx, cancel := context.WithTimeout(auth.OutgoingContext(ctx), s.DownstreamTimeout)
	defer cancel()

	if err := s.requireOrgMembership(callCtx, movement, orgID); err != nil {
		return nil, err
	}

	s.logMovementStart(ctx, movement, "membership.ReorderRoles", "organization_id", orgID)
	start := time.Now()
	resp, err := s.Memberships.ReorderRoles(callCtx, &membershipv1.ReorderRolesRequest{
		OrganizationId: orgID,
		RoleIds:        req.GetRoleIds(),
		IsAgentic:      req.GetIsAgentic(),
	})
	if err != nil {
		s.logMovementFailure(ctx, movement, "membership.ReorderRoles", start, err)
		return nil, err
	}
	if resp == nil {
		err := status.Error(codes.Internal, "membership service returned no roles")
		s.logMovementFailure(ctx, movement, "membership.ReorderRoles", start, err)
		return nil, err
	}
	s.logMovementSuccess(ctx, movement, "membership.ReorderRoles", start)

	return &orchestrav1.ReorderRolesResponse{Roles: MapRoles(resp.GetRoles())}, nil
}
