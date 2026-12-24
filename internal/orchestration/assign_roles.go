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

// AssignRoles is a thin pass-through: gate on organization membership,
// then assign roles to a member via the membership service. The membership
// service enforces org.roles.assign and role hierarchy.
// Inputs: ctx carrying x-user-id, organization_id, internal_id, role_ids.
// Output: the updated member.
// Errors: Unauthenticated, InvalidArgument, NotFound, otherwise the
// downstream code unchanged.
func (s *Service) AssignRoles(ctx context.Context, req *orchestrav1.AssignRolesRequest) (*orchestrav1.AssignRolesResponse, error) {
	const movement = "AssignRoles"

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

	s.logMovementStart(ctx, movement, "membership.AssignRoles", "organization_id", orgID, "internal_id", req.GetInternalId())
	start := time.Now()
	member, err := s.Memberships.AssignRoles(callCtx, &membershipv1.AssignRolesRequest{
		OrganizationId: orgID,
		InternalId:     req.GetInternalId(),
		RoleIds:        req.GetRoleIds(),
		IsAgentic:      req.GetIsAgentic(),
	})
	if err != nil {
		s.logMovementFailure(ctx, movement, "membership.AssignRoles", start, err)
		return nil, err
	}
	if member == nil {
		err := status.Error(codes.Internal, "membership service returned no member")
		s.logMovementFailure(ctx, movement, "membership.AssignRoles", start, err)
		return nil, err
	}
	s.logMovementSuccess(ctx, movement, "membership.AssignRoles", start)

	return &orchestrav1.AssignRolesResponse{Member: MapMember(member, nil)}, nil
}
