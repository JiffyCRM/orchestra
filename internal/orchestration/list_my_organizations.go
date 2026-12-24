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

// ListMyOrganizations forwards one membership read to the membership service.
// Inputs: ctx carrying x-user-id (enforced by the auth interceptor).
// Output: the caller's active organizations mapped into orchestra.v1 types.
// Errors: Unauthenticated (no caller), otherwise the downstream status
// code/message unchanged.
func (s *Service) ListMyOrganizations(ctx context.Context, _ *orchestrav1.ListMyOrganizationsRequest) (*orchestrav1.ListMyOrganizationsResponse, error) {
	const movement, downstream = "ListMyOrganizations", "membership.ListMyOrganizations"

	if _, ok := auth.UserIDFromContext(ctx); !ok {
		s.logRejected(ctx, movement, "missing_caller")
		return nil, status.Error(codes.Unauthenticated, "x-user-id metadata is required")
	}

	callCtx, cancel := context.WithTimeout(auth.OutgoingContext(ctx), s.DownstreamTimeout)
	defer cancel()

	s.logMovementStart(ctx, movement, downstream)
	start := time.Now()
	resp, err := s.Memberships.ListMyOrganizations(callCtx, &membershipv1.ListMyOrganizationsRequest{})
	if err != nil {
		s.logMovementFailure(ctx, movement, downstream, start, err)
		return nil, err
	}
	if resp == nil {
		err := status.Error(codes.Internal, "membership service returned no response")
		s.logMovementFailure(ctx, movement, downstream, start, err)
		return nil, err
	}
	s.logMovementSuccess(ctx, movement, downstream, start, "result_count", len(resp.GetOrganizations()))

	return &orchestrav1.ListMyOrganizationsResponse{Organizations: MapOrganizations(resp.GetOrganizations())}, nil
}
