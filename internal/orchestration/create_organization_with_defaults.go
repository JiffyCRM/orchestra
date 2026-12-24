package orchestration

import (
	"context"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	entityv1 "github.com/JiffyCRM/orchestra/api/entity/v1"
	membershipv1 "github.com/JiffyCRM/orchestra/api/membership/v1"
	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	"github.com/JiffyCRM/orchestra/internal/auth"
)

// CreateOrganizationWithDefaults is the create-org workflow: create the
// organization (membership.CreateOrganization — validation, slug rules,
// Owner bootstrap, and its audit append all stay in membership), then
// seed the platform default entities into it with the caller recorded as
// creator. Sequential legs. If seeding fails, the RPC fails with the
// seed leg's code and the organization exists without defaults — the
// accepted partial state (no cross-database rollback exists; retrying
// the same slug then returns AlreadyExists from the create leg).
// Inputs: ctx carrying x-user-id, name, slug. Output: the organization
// and seeded entity count. Errors: Unauthenticated, otherwise the
// failing leg's downstream code unchanged.
func (s *Service) CreateOrganizationWithDefaults(ctx context.Context, req *orchestrav1.CreateOrganizationWithDefaultsRequest) (*orchestrav1.CreateOrganizationWithDefaultsResponse, error) {
	const movement = "CreateOrganizationWithDefaults"

	callerID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		s.logRejected(ctx, movement, "missing_caller")
		return nil, status.Error(codes.Unauthenticated, "x-user-id metadata is required")
	}
	if strings.TrimSpace(req.GetSlug()) == "" {
		s.logRejected(ctx, movement, "invalid_slug")
		return nil, status.Error(codes.InvalidArgument, "slug is required")
	}

	callCtx, cancel := context.WithTimeout(auth.OutgoingContext(ctx), s.DownstreamTimeout)
	defer cancel()

	s.logMovementStart(ctx, movement, "membership.CreateOrganization", "slug", strings.TrimSpace(req.GetSlug()))
	start := time.Now()
	org, err := s.Memberships.CreateOrganization(callCtx, &membershipv1.CreateOrganizationRequest{
		Name: req.GetName(),
		Slug: req.GetSlug(),
	})
	if err != nil {
		s.logMovementFailure(ctx, movement, "membership.CreateOrganization", start, err)
		return nil, err
	}
	if org == nil || org.GetOrganizationId() == "" {
		err := status.Error(codes.Internal, "membership service returned no organization")
		s.logMovementFailure(ctx, movement, "membership.CreateOrganization", start, err)
		return nil, err
	}
	s.logMovementSuccess(ctx, movement, "membership.CreateOrganization", start, "organization_id", org.GetOrganizationId())

	s.logMovementStart(ctx, movement, "entity.SeedDefaultEntities", "organization_id", org.GetOrganizationId())
	start = time.Now()
	seeded, err := s.Entities.SeedDefaultEntities(callCtx, &entityv1.SeedDefaultEntitiesRequest{
		OrganizationId: org.GetOrganizationId(),
		CreatedBy:      callerID.String(),
	})
	if err != nil {
		s.logMovementFailure(ctx, movement, "entity.SeedDefaultEntities", start, err)
		return nil, err
	}
	if seeded == nil {
		err := status.Error(codes.Internal, "entity service returned no seeded entities")
		s.logMovementFailure(ctx, movement, "entity.SeedDefaultEntities", start, err)
		return nil, err
	}
	s.logMovementSuccess(ctx, movement, "entity.SeedDefaultEntities", start, "result_count", len(seeded.GetEntities()))

	return &orchestrav1.CreateOrganizationWithDefaultsResponse{
		Organization:      MapOrganization(org),
		SeededEntityCount: int32(len(seeded.GetEntities())),
	}, nil
}
