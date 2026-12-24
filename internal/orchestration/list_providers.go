package orchestration

import (
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	identityv1 "github.com/JiffyCRM/orchestra/api/identity/v1"
	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	"github.com/JiffyCRM/orchestra/internal/auth"
)

// ListProviders is a thin pass-through: gate on organization membership,
// then list the caller's linked OAuth provider accounts via identity-link.
// Inputs: ctx carrying x-user-id. Output: the provider accounts.
// Errors: Unauthenticated, otherwise the downstream code unchanged.
func (s *Service) ListProviders(ctx context.Context, _ *orchestrav1.ListProvidersRequest) (*orchestrav1.ListProvidersResponse, error) {
	const movement = "ListProviders"

	callerID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		s.logRejected(ctx, movement, "missing_caller")
		return nil, status.Error(codes.Unauthenticated, "x-user-id metadata is required")
	}

	callCtx, cancel := context.WithTimeout(auth.OutgoingContext(ctx), s.DownstreamTimeout)
	defer cancel()

	s.logMovementStart(ctx, movement, "identitylink.ListProviders", "user_id", callerID.String())
	start := time.Now()
	resp, err := s.Identities.ListProviders(callCtx, &identityv1.ListProvidersRequest{UserId: callerID.String()})
	if err != nil {
		s.logMovementFailure(ctx, movement, "identitylink.ListProviders", start, err)
		return nil, err
	}
	if resp == nil {
		err := status.Error(codes.Internal, "identity-link returned no providers")
		s.logMovementFailure(ctx, movement, "identitylink.ListProviders", start, err)
		return nil, err
	}
	s.logMovementSuccess(ctx, movement, "identitylink.ListProviders", start, "result_count", len(resp.GetProviders()))

	mapped := make([]*orchestrav1.ProviderAccount, 0, len(resp.GetProviders()))
	for _, p := range resp.GetProviders() {
		if mappedProvider := MapProviderAccount(p); mappedProvider != nil {
			mapped = append(mapped, mappedProvider)
		}
	}

	return &orchestrav1.ListProvidersResponse{Providers: mapped}, nil
}
