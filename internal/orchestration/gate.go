package orchestration

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	membershipv1 "github.com/JiffyCRM/orchestra/api/membership/v1"
	"github.com/JiffyCRM/orchestra/internal/auth"
)

// validateOrgID parses an organization_id argument shared by the
// org-scoped screen movements.
// Inputs: ctx, movement name (for rejection logging), raw org id.
// Output: the trimmed org id, or an InvalidArgument error (logged debug).
func (s *Service) validateOrgID(ctx context.Context, movement, raw string) (string, error) {
	orgID := strings.TrimSpace(raw)
	parsed, err := uuid.Parse(orgID)
	if err != nil || parsed == uuid.Nil {
		s.logRejected(ctx, movement, "invalid_organization_id")
		return "", status.Error(codes.InvalidArgument, "organization_id must be a valid UUID")
	}
	return orgID, nil
}

// requireCaller logs and returns Unauthenticated when ctx has no caller
// (the auth interceptor normally enforces this first).
// Inputs: ctx and movement name. Output: true when a caller is present.
func (s *Service) requireCaller(ctx context.Context, movement string) bool {
	if _, ok := auth.UserIDFromContext(ctx); ok {
		return true
	}
	s.logRejected(ctx, movement, "missing_caller")
	return false
}

// requireOrgMembership is the UI's org gate, moved inside Orchestra: the
// caller must have an active membership in orgID. It runs sequentially
// before any fan-out (dependent step), preserving the UI's 404 semantics:
// a non-member org is indistinguishable from a missing one (NotFound).
// Inputs: ctx (callCtx already carries caller metadata + timeout),
// movement name, and the validated org id. Output: nil when a member,
// NotFound when not, or the downstream error unchanged.
func (s *Service) requireOrgMembership(ctx context.Context, movement, orgID string) error {
	const downstream = "membership.ListMyOrganizations"

	s.logMovementStart(ctx, movement, downstream)
	start := time.Now()
	resp, err := s.Memberships.ListMyOrganizations(ctx, &membershipv1.ListMyOrganizationsRequest{})
	if err != nil {
		s.logMovementFailure(ctx, movement, downstream, start, err)
		return err
	}
	if resp == nil {
		err := status.Error(codes.Internal, "membership service returned no response")
		s.logMovementFailure(ctx, movement, downstream, start, err)
		return err
	}
	s.logMovementSuccess(ctx, movement, downstream, start, "result_count", len(resp.GetOrganizations()))

	for _, org := range resp.GetOrganizations() {
		if org != nil && org.GetOrganizationId() == orgID {
			return nil
		}
	}
	s.logRejected(ctx, movement, "organization_not_member")
	return status.Error(codes.NotFound, "organization not found")
}
