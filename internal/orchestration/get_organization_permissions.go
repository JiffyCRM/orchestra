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

// GetOrganizationPermissions serves the permissions screen in one RPC:
// org gate (sequential), then ListPermissions + GetEffectivePermissions
// concurrently. Effective permissions are best-effort (has=false on
// failure), matching the UI BFF; membership enforces org.roles.read on
// ListPermissions itself.
// Inputs: ctx carrying x-user-id and organization_id. Output: catalogue,
// caller effective codes, and whether the effective lookup succeeded.
// Errors: Unauthenticated, InvalidArgument, NotFound (org not the
// caller's), or the ListPermissions downstream code.
func (s *Service) GetOrganizationPermissions(ctx context.Context, req *orchestrav1.GetOrganizationPermissionsRequest) (*orchestrav1.GetOrganizationPermissionsResponse, error) {
	const movement = "GetOrganizationPermissions"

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

	var catalogue []*membershipv1.Permission
	var effective []string
	hasEffective := false

	legs := []movementCall{
		{
			name: "membership.ListPermissions",
			run: func(ctx context.Context) error {
				s.logMovementStart(ctx, movement, "membership.ListPermissions", "organization_id", orgID)
				start := time.Now()
				resp, err := s.Memberships.ListPermissions(ctx, &membershipv1.ListPermissionsRequest{OrganizationId: orgID})
				if err != nil {
					s.logMovementFailure(ctx, movement, "membership.ListPermissions", start, err)
					return err
				}
				if resp == nil {
					err := status.Error(codes.Internal, "membership service returned no response")
					s.logMovementFailure(ctx, movement, "membership.ListPermissions", start, err)
					return err
				}
				catalogue = resp.GetPermissions()
				s.logMovementSuccess(ctx, movement, "membership.ListPermissions", start, "result_count", len(catalogue))
				return nil
			},
		},
		{
			name: "membership.GetEffectivePermissions",
			run: func(ctx context.Context) error {
				s.logMovementStart(ctx, movement, "membership.GetEffectivePermissions", "organization_id", orgID)
				start := time.Now()
				resp, err := s.Memberships.GetEffectivePermissions(ctx, &membershipv1.GetEffectivePermissionsRequest{OrganizationId: orgID})
				if err != nil {
					s.logMovementFailure(ctx, movement, "membership.GetEffectivePermissions", start, err)
					return nil // best-effort (UI parity): has=false
				}
				if resp == nil { // before any fan-out (dependent step), preserving the UI's 404 semantics:
					// a non-member org is indistinguishable from a missing one (NotFound).

					err := status.Error(codes.Internal, "membership service returned no response")
					s.logMovementFailure(ctx, movement, "membership.GetEffectivePermissions", start, err)
					return nil
				}
				effective = resp.GetPermissions()
				hasEffective = true
				s.logMovementSuccess(ctx, movement, "membership.GetEffectivePermissions", start, "result_count", len(effective))
				return nil
			},
		},
	}
	if err := runIndependent(callCtx, legs...); err != nil {
		return nil, err
	}

	return &orchestrav1.GetOrganizationPermissionsResponse{
		Permissions:             MapPermissions(catalogue),
		EffectivePermissions:    effective,
		HasEffectivePermissions: hasEffective,
	}, nil
}
