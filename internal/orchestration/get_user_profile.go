package orchestration

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	userv1 "github.com/JiffyCRM/orchestra/api/user/v1"
	"github.com/JiffyCRM/orchestra/internal/auth"
)

// GetUserProfile forwards one profile read to the user service.
// Inputs: ctx carrying x-user-id (enforced by the auth interceptor) and a
// request internal_id (non-empty valid UUID; need not equal the caller, to
// match the user service and the UI's member-enrichment reads). Output: the
// profile mapped into orchestra.v1 types. Errors: Unauthenticated (no
// caller), InvalidArgument (bad internal_id), otherwise the downstream
// status code/message unchanged (e.g. NotFound, Internal).
func (s *Service) GetUserProfile(ctx context.Context, req *orchestrav1.GetUserProfileRequest) (*orchestrav1.GetUserProfileResponse, error) {
	const movement, downstream = "GetUserProfile", "user.GetUser"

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

	callCtx, cancel := context.WithTimeout(auth.OutgoingContext(ctx), s.DownstreamTimeout)
	defer cancel()

	s.logMovementStart(ctx, movement, downstream, "target_id", target)
	start := time.Now()
	user, err := s.Users.GetUser(callCtx, &userv1.GetUserRequest{InternalId: target})
	if err != nil {
		s.logMovementFailure(ctx, movement, downstream, start, err)
		return nil, err
	}
	if user == nil {
		err := status.Error(codes.Internal, "user service returned no profile")
		s.logMovementFailure(ctx, movement, downstream, start, err)
		return nil, err
	}
	s.logMovementSuccess(ctx, movement, downstream, start)

	return &orchestrav1.GetUserProfileResponse{Profile: MapUserProfile(user)}, nil
}
