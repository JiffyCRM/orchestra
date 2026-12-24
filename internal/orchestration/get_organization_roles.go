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

// GetOrganizationRoles serves the roles screen in one RPC: org gate
// (sequential), then ListRoles + CheckPermission(org.roles.manage)
// concurrently. The capability check is best-effort (false on failure),
// matching the UI BFF; membership enforces org.roles.read on ListRoles.
// Inputs: ctx carrying x-user-id and organization_id. Output: roles by
// position and the manage flag. Errors: Unauthenticated,
// InvalidArgument, NotFound (org not the caller's), or the ListRoles
// downstream code.
func (s *Service) GetOrganizationRoles(ctx context.Context, req *orchestrav1.GetOrganizationRolesRequest) (*orchestrav1.GetOrganizationRolesResponse, error) {
	const movement = "GetOrganizationRoles"

	if !s.requireCaller(ctx, movement) {
		return nil, status.Error(codes.Unauthenticated, "x-user-id metadata is required")
	}
	orgID, err := s.validateOrgID(ctx, movement, req.GetOrganizationId())
	if err != nil {
		return nil, err
	}

	callCtx, cancel := context.WithTimeout(auth.OutgoingContext(ctx), s.DownstreamTimeout)
	defer cancel()

	if err := s.requireOrgMembership(callCtx, movement, orgID); err != nil {
		return nil, err
	}

	var roles []*membershipv1.Role
	var canManage bool

	legs := []movementCall{
		{
			name: "membership.ListRoles",
			run: func(ctx context.Context) error {
				s.logMovementStart(ctx, movement, "membership.ListRoles", "organization_id", orgID)
				start := time.Now()
				resp, err := s.Memberships.ListRoles(ctx, &membershipv1.ListRolesRequest{OrganizationId: orgID})
				if err != nil {
					s.logMovementFailure(ctx, movement, "membership.ListRoles", start, err)
					return err
				}
				if resp == nil {
					err := status.Error(codes.Internal, "membership service returned no response")
					s.logMovementFailure(ctx, movement, "membership.ListRoles", start, err)
					return err
				}
				roles = resp.GetRoles()
				s.logMovementSuccess(ctx, movement, "membership.ListRoles", start, "result_count", len(roles))
				return nil
			},
		},
		{
			name: "membership.CheckPermission",
			run: func(ctx context.Context) error {
				s.logMovementStart(ctx, movement, "membership.CheckPermission", "organization_id", orgID)
				start := time.Now()
				resp, err := s.Memberships.CheckPermission(ctx, &membershipv1.CheckPermissionRequest{
					OrganizationId: orgID,
					Permission:     "org.roles.manage",
				})
				if err != nil {
					s.logMovementFailure(ctx, movement, "membership.CheckPermission", start, err)
					return nil // best-effort flag (UI parity)
				}
				if resp == nil {
					err := status.Error(codes.Internal, "membership service returned no response")
					s.logMovementFailure(ctx, movement, "membership.CheckPermission", start, err)
					return nil
				}
				canManage = resp.GetAllowed()
				s.logMovementSuccess(ctx, movement, "membership.CheckPermission", start)
				return nil
			},
		},
	}
	if err := runIndependent(callCtx, legs...); err != nil {
		return nil, err
	}

	return &orchestrav1.GetOrganizationRolesResponse{
		Roles:          MapRoles(roles),
		CanManageRoles: canManage,
	}, nil
}
