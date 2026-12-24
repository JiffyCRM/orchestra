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

// CreateRole is a thin pass-through: gate on organization membership,
// then create the role via the membership service. The membership service
// enforces org.roles.manage, role hierarchy, and permission subset rules.
// Inputs: ctx carrying x-user-id, organization_id, name, permissions.
// Output: the created role.
// Errors: Unauthenticated, InvalidArgument, NotFound, otherwise the
// downstream code unchanged.
func (s *Service) CreateRole(ctx context.Context, req *orchestrav1.CreateRoleRequest) (*orchestrav1.CreateRoleResponse, error) {
	const movement = "CreateRole"

	callerID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		s.logRejected(ctx, movement, "missing_caller")
		return nil, status.Error(codes.Unauthenticated, "x-user-id metadata is required")
	}
	orgID, err := s.validateOrgID(ctx, movement, req.GetOrganizationId())
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.GetName()) == "" {
		s.logRejected(ctx, movement, "invalid_name")
		return nil, status.Error(codes.InvalidArgument, "name is required")
	}

	callCtx, cancel := context.WithTimeout(auth.OutgoingContext(ctx), s.DownstreamTimeout)
	defer cancel()

	if err := s.requireOrgMembership(callCtx, movement, orgID); err != nil {
		return nil, err
	}

	s.logMovementStart(ctx, movement, "membership.CreateRole", "organization_id", orgID, "name", req.GetName())
	start := time.Now()
	role, err := s.Memberships.CreateRole(callCtx, &membershipv1.CreateRoleRequest{
		OrganizationId: orgID,
		Name:           req.GetName(),
		Permissions:    req.GetPermissions(),
		IsAgentic:      req.GetIsAgentic(),
	})
	if err != nil {
		s.logMovementFailure(ctx, movement, "membership.CreateRole", start, err)
		return nil, err
	}
	if role == nil {
		err := status.Error(codes.Internal, "membership service returned no role")
		s.logMovementFailure(ctx, movement, "membership.CreateRole", start, err)
		return nil, err
	}
	s.logMovementSuccess(ctx, movement, "membership.CreateRole", start)

	_ = callerID
	return &orchestrav1.CreateRoleResponse{Role: MapRole(role)}, nil
}
