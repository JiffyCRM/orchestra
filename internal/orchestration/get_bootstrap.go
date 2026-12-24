package orchestration

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	membershipv1 "github.com/JiffyCRM/orchestra/api/membership/v1"
	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	userv1 "github.com/JiffyCRM/orchestra/api/user/v1"
	"github.com/JiffyCRM/orchestra/internal/auth"
)

// GetBootstrap fans out the independent bootstrap reads concurrently:
// the target profile (user.GetUser), the caller's organizations
// (membership.ListMyOrganizations), and — when organization_id is set —
// the caller's effective permissions there
// (membership.GetEffectivePermissions). Legs are independent given the
// inputs, so they run via runIndependent (WaitGroup); each leg logs its
// own movement start/completion/failure.
//
// Inputs: ctx carrying x-user-id, internal_id (valid non-nil UUID, need
// not equal the caller), and optional organization_id (valid non-nil
// UUID when set). Output: profile (absent when the user has none yet —
// downstream NotFound is a defined state here, not an error),
// organizations, and permissions. Errors: Unauthenticated,
// InvalidArgument, otherwise the first failing leg's downstream code.
func (s *Service) GetBootstrap(ctx context.Context, req *orchestrav1.GetBootstrapRequest) (*orchestrav1.GetBootstrapResponse, error) {
	const movement = "GetBootstrap"

	if _, ok := auth.UserIDFromContext(ctx); !ok {
		s.logRejected(ctx, movement, "missing_caller")
		return nil, status.Error(codes.Unauthenticated, "x-user-id metadata is required")
	}
	target := strings.TrimSpace(req.GetInternalId())
	parsed, err := uuid.Parse(target)
	if err != nil || parsed == uuid.Nil {
		s.logRejected(ctx, movement, "invalid_internal_id")
		return nil, status.Error(codes.InvalidArgument, "internal_id must be a valid UUID")
	}
	orgID := strings.TrimSpace(req.GetOrganizationId())
	if orgID != "" {
		parsedOrg, err := uuid.Parse(orgID)
		if err != nil || parsedOrg == uuid.Nil {
			s.logRejected(ctx, movement, "invalid_organization_id")
			return nil, status.Error(codes.InvalidArgument, "organization_id must be a valid UUID")
		}
	}

	callCtx, cancel := context.WithTimeout(auth.OutgoingContext(ctx), s.DownstreamTimeout)
	defer cancel()

	var profile *orchestrav1.UserProfile
	var organizations []*orchestrav1.Organization
	var permissions []string

	legs := []movementCall{
		{
			name: "user.GetUser",
			run: func(ctx context.Context) error {
				s.logMovementStart(ctx, movement, "user.GetUser", "target_id", target)
				start := time.Now()
				user, err := s.Users.GetUser(ctx, &userv1.GetUserRequest{InternalId: target})
				if err != nil {
					if status.Code(err) == codes.NotFound {
						s.logMovementSuccess(ctx, movement, "user.GetUser", start, "result", "absent")
						return nil
					}
					s.logMovementFailure(ctx, movement, "user.GetUser", start, err)
					return err
				}
				if user == nil {
					err := status.Error(codes.Internal, "user service returned no profile")
					s.logMovementFailure(ctx, movement, "user.GetUser", start, err)
					return err
				}
				profile = MapUserProfile(user)
				s.logMovementSuccess(ctx, movement, "user.GetUser", start)
				return nil
			},
		},
		{
			name: "membership.ListMyOrganizations",
			run: func(ctx context.Context) error {
				s.logMovementStart(ctx, movement, "membership.ListMyOrganizations")
				start := time.Now()
				resp, err := s.Memberships.ListMyOrganizations(ctx, &membershipv1.ListMyOrganizationsRequest{})
				if err != nil {
					s.logMovementFailure(ctx, movement, "membership.ListMyOrganizations", start, err)
					return err
				}
				if resp == nil {
					err := status.Error(codes.Internal, "membership service returned no response")
					s.logMovementFailure(ctx, movement, "membership.ListMyOrganizations", start, err)
					return err
				}
				organizations = MapOrganizations(resp.GetOrganizations())
				s.logMovementSuccess(ctx, movement, "membership.ListMyOrganizations", start, "result_count", len(organizations))
				return nil
			},
		},
	}

	if orgID != "" {
		legs = append(legs, movementCall{
			name: "membership.GetEffectivePermissions",
			run: func(ctx context.Context) error {
				s.logMovementStart(ctx, movement, "membership.GetEffectivePermissions", "organization_id", orgID)
				start := time.Now()
				resp, err := s.Memberships.GetEffectivePermissions(ctx, &membershipv1.GetEffectivePermissionsRequest{OrganizationId: orgID})
				if err != nil {
					s.logMovementFailure(ctx, movement, "membership.GetEffectivePermissions", start, err)
					return err
				}
				if resp == nil {
					err := status.Error(codes.Internal, "membership service returned no permissions response")
					s.logMovementFailure(ctx, movement, "membership.GetEffectivePermissions", start, err)
					return err
				}
				permissions = resp.GetPermissions()
				s.logMovementSuccess(ctx, movement, "membership.GetEffectivePermissions", start, "result_count", len(permissions))
				return nil
			},
		})
	}

	if err := runIndependent(callCtx, legs...); err != nil {
		return nil, err
	}

	return &orchestrav1.GetBootstrapResponse{
		Profile:       profile,
		Organizations: organizations,
		Permissions:   permissions,
	}, nil
}
