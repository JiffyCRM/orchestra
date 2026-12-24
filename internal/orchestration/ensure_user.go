package orchestration

import (
	"context"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	identityv1 "github.com/JiffyCRM/orchestra/api/identity/v1"
	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	userv1 "github.com/JiffyCRM/orchestra/api/user/v1"
	"github.com/JiffyCRM/orchestra/internal/auth"
)

// EnsureUser is the sign-in workflow: resolve-or-create the identity
// (identity-link.GetOrCreate, no caller metadata — there is no session
// yet), then, when a display name was supplied, create the profile from
// the OAuth identity only if none exists yet. Existing profiles are
// never overwritten (a bare UpsertUser on every sign-in would clobber
// user edits). Profile legs are best-effort: identity-without-profile is
// an accepted partial state, and GetUser failures fail open exactly like
// the UI onboarding gate. Sequential legs (each needs the previous
// output); the resolved id is synthesized as downstream x-user-id.
// Inputs: provider identity triple plus optional name/avatar_url.
// Output: user_id, profile_created, profile_existed. Errors:
// InvalidArgument (empty identity fields); otherwise the identity leg's
// downstream code unchanged.
func (s *Service) EnsureUser(ctx context.Context, req *orchestrav1.EnsureUserRequest) (*orchestrav1.EnsureUserResponse, error) {
	const movement = "EnsureUser"

	provider := strings.TrimSpace(req.GetProvider())
	subject := strings.TrimSpace(req.GetProviderSubject())
	email := strings.TrimSpace(req.GetEmail())
	if provider == "" || subject == "" || email == "" {
		s.logRejected(ctx, movement, "invalid_identity")
		return nil, status.Error(codes.InvalidArgument, "provider, provider_subject, and email are required")
	}

	callCtx, cancel := context.WithTimeout(ctx, s.DownstreamTimeout)
	defer cancel()

	s.logMovementStart(ctx, movement, "identitylink.GetOrCreate")
	start := time.Now()
	identityUser, err := s.Identities.GetOrCreate(callCtx, &identityv1.GetOrCreateRequest{
		Provider:        provider,
		ProviderSubject: subject,
		Email:           email,
	})
	if err != nil {
		s.logMovementFailure(ctx, movement, "identitylink.GetOrCreate", start, err)
		return nil, err
	}
	if identityUser == nil || identityUser.GetId() == "" {
		err := status.Error(codes.Internal, "identity-link returned no user")
		s.logMovementFailure(ctx, movement, "identitylink.GetOrCreate", start, err)
		return nil, err
	}
	s.logMovementSuccess(ctx, movement, "identitylink.GetOrCreate", start)
	userID := identityUser.GetId()

	resp := &orchestrav1.EnsureUserResponse{UserId: userID}
	name := strings.TrimSpace(req.GetName())
	if name == "" {
		return resp, nil
	}

	// Profile legs act as the resolved user (synthesized caller).
	profileCtx := auth.WithSynthesizedCaller(callCtx, userID)

	s.logMovementStart(ctx, movement, "user.GetUser", "target_id", userID)
	start = time.Now()
	if _, err := s.Users.GetUser(profileCtx, &userv1.GetUserRequest{InternalId: userID}); err == nil {
		s.logMovementSuccess(ctx, movement, "user.GetUser", start, "result", "exists")
		resp.ProfileExisted = true
		return resp, nil
	} else if status.Code(err) != codes.NotFound {
		// Fail open like the UI gate: sign-in proceeds, profile untouched.
		s.logMovementFailure(ctx, movement, "user.GetUser", start, err)
		return resp, nil
	}
	s.logMovementSuccess(ctx, movement, "user.GetUser", start, "result", "absent")

	s.logMovementStart(ctx, movement, "user.UpsertUser", "target_id", userID)
	start = time.Now()
	if _, err := s.Users.UpsertUser(profileCtx, &userv1.UpsertUserRequest{
		InternalId: userID,
		Name:       name,
		AvatarUrl:  req.GetAvatarUrl(),
	}); err != nil {
		s.logMovementFailure(ctx, movement, "user.UpsertUser", start, err)
		return resp, nil // identity without profile: accepted partial state
	}
	s.logMovementSuccess(ctx, movement, "user.UpsertUser", start)
	resp.ProfileCreated = true
	return resp, nil
}
