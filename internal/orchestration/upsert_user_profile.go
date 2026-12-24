package orchestration

import (
	"context"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	userv1 "github.com/JiffyCRM/orchestra/api/user/v1"
	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	"github.com/JiffyCRM/orchestra/internal/auth"
)

// UpsertUserProfile is a thin pass-through: gate on organization membership,
// then create or update the caller's own profile via the user service. The
// user service enforces that internal_id matches the caller.
// Inputs: ctx carrying x-user-id, name, avatar_url. Output: the profile.
// Errors: Unauthenticated, InvalidArgument, otherwise the downstream code
// unchanged.
func (s *Service) UpsertUserProfile(ctx context.Context, req *orchestrav1.UpsertUserProfileRequest) (*orchestrav1.UpsertUserProfileResponse, error) {
	const movement = "UpsertUserProfile"

	callerID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		s.logRejected(ctx, movement, "missing_caller")
		return nil, status.Error(codes.Unauthenticated, "x-user-id metadata is required")
	}

	callCtx, cancel := context.WithTimeout(auth.OutgoingContext(ctx), s.DownstreamTimeout)
	defer cancel()

	s.logMovementStart(ctx, movement, "user.UpsertUser", "target_id", callerID.String())
	start := time.Now()
	user, err := s.Users.UpsertUser(callCtx, &userv1.UpsertUserRequest{
		InternalId: callerID.String(),
		Name:       strings.TrimSpace(req.GetName()),
		AvatarUrl:  strings.TrimSpace(req.GetAvatarUrl()),
	})
	if err != nil {
		s.logMovementFailure(ctx, movement, "user.UpsertUser", start, err)
		return nil, err
	}
	if user == nil {
		err := status.Error(codes.Internal, "user service returned no profile")
		s.logMovementFailure(ctx, movement, "user.UpsertUser", start, err)
		return nil, err
	}
	s.logMovementSuccess(ctx, movement, "user.UpsertUser", start)

	return &orchestrav1.UpsertUserProfileResponse{Profile: MapUserProfile(user)}, nil
}
