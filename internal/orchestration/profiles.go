package orchestration

import (
	"context"
	"log/slog"
	"time"

	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	userv1 "github.com/JiffyCRM/orchestra/api/user/v1"
	"google.golang.org/grpc/status"
)

// maxConcurrentProfileLookups bounds batched profile resolution so a
// large member list cannot fan out unboundedly against the user service.
const maxConcurrentProfileLookups = 8

// resolveProfiles fetches profiles for the given user ids in parallel
// (bounded), deduplicating ids. Failures are best-effort exactly as the
// UI does today: a missing/unreachable profile is simply absent from the
// result (logging at debug, since it is an expected degrade, not a
// movement failure). Results are returned by id; callers map absence to
// empty name/avatar.
// Inputs: ctx (already outgoing metadata + timeout), movement name for
// logs, and ids. Output: map of id → profile for resolved ids only.
func (s *Service) resolveProfiles(ctx context.Context, movement string, ids []string) map[string]*orchestrav1.UserProfile {
	unique := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		unique = append(unique, id)
	}
	if len(unique) == 0 {
		return nil
	}

	// One result slot per goroutine: no mutex needed, reads happen after
	// the bounded runner's WaitGroup joins.
	results := make([]*orchestrav1.UserProfile, len(unique))
	calls := make([]movementCall, len(unique))
	for i, id := range unique {
		calls[i] = movementCall{
			name: "user.GetUser",
			run: func(ctx context.Context) error {
				s.logMovementStart(ctx, movement, "user.GetUser", "target_id", id)
				start := time.Now()
				user, err := s.Users.GetUser(ctx, &userv1.GetUserRequest{InternalId: id})
				if err != nil {
					s.Logger.Log(ctx, slog.LevelDebug, "orchestra profile lookup skipped",
						"movement", movement,
						"downstream", "user.GetUser",
						"target_id", id,
						"code", status.Code(err).String(),
						"duration_ms", time.Since(start).Milliseconds(),
					)
					return nil // best-effort: never fail the movement
				}
				if user != nil {
					results[i] = MapUserProfile(user)
				}
				s.logMovementSuccess(ctx, movement, "user.GetUser", start)
				return nil
			},
		}
	}
	// Best-effort by construction (legs never error); ignore the result.
	_ = runBounded(ctx, maxConcurrentProfileLookups, calls)

	resolved := make(map[string]*orchestrav1.UserProfile, len(unique))
	for i, id := range unique {
		if results[i] != nil {
			resolved[id] = results[i]
		}
	}
	return resolved
}
