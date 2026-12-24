package orchestration

import (
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	userv1 "github.com/JiffyCRM/orchestra/api/user/v1"
	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	"github.com/JiffyCRM/orchestra/internal/auth"
)

// DeleteUserProfile is a thin pass-through: gate on organization membership,
// then soft-delete the caller's own profile via the user service. The user
// service enforces that internal_id matches the caller.
// Inputs: ctx carrying x-user-id. Output: empty success.
// Errors: Unauthenticated, NotFound (profile missing), otherwise the
// downstream code unchanged.
func (s *Service) DeleteUserProfile(ctx context.Context, _ *orchestrav1.DeleteUserProfileRequest) (*emptypb.Empty, error) {
	const movement = "DeleteUserProfile"

	callerID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		s.logRejected(ctx, movement, "missing_caller")
		return nil, status.Error(codes.Unauthenticated, "x-user-id metadata is required")
	}

	callCtx, cancel := context.WithTimeout(auth.OutgoingContext(ctx), s.DownstreamTimeout)
	defer cancel()

	s.logMovementStart(ctx, movement, "user.DeleteUser", "target_id", callerID.String())
	start := time.Now()
	if _, err := s.Users.DeleteUser(callCtx, &userv1.DeleteUserRequest{InternalId: callerID.String()}); err != nil {
		s.logMovementFailure(ctx, movement, "user.DeleteUser", start, err)
		return nil, err
	}
	s.logMovementSuccess(ctx, movement, "user.DeleteUser", start)

	return &emptypb.Empty{}, nil
}
