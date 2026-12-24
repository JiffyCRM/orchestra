// Package orchestration implements OrchestraService: one file per
// movement (downstream-bound workflow step). This package only composes
// movements — handlers live in their own files under movements/,
// mapping in mappers.go, movement logging in movement_log.go, and
// downstream ports in downstream.go. Unlike a domain service it owns no
// storage, validation rules, permissions, or audit.
package orchestration

import (
	"context"
	"log/slog"
	"time"

	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
)

// Service implements orchestrav1.OrchestraServiceServer as thin
// pass-through movements: validate the caller context, forward x-user-id
// unchanged, call exactly one downstream service, and map the result.
type Service struct {
	orchestrav1.UnimplementedOrchestraServiceServer

	Users             userReader
	Memberships       membershipReader
	Entities          entityReader
	Records           recordReader
	Identities        identityReader
	Logger            *slog.Logger
	DownstreamTimeout time.Duration
}

// New creates a Service.
// Inputs: downstream clients (user, membership, entity, record, identity-link), a logger, and the
// per-call downstream timeout (<=0 selects the 4s default matching the
// UI's 5s deadline). Output: the ready Service.
func New(users userReader, memberships membershipReader, entities entityReader, records recordReader, identities identityReader, logger *slog.Logger, downstreamTimeout time.Duration) *Service {
	if downstreamTimeout <= 0 {
		downstreamTimeout = 4 * time.Second
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		Users:             users,
		Memberships:       memberships,
		Entities:          entities,
		Records:           records,
		Identities:        identities,
		Logger:            logger,
		DownstreamTimeout: downstreamTimeout,
	}
}

// LogMovementStart emits the trace record written before a downstream call.
// Inputs: ctx, the Orchestra movement and downstream names, and extra
// key/value attrs (e.g. target_id). Output: none.
func (s *Service) LogMovementStart(ctx context.Context, movement, downstream string, extra ...any) {
	s.logMovementStart(ctx, movement, downstream, extra...)
}

// LogMovementFailure emits the warn/error record for a failed downstream
// call; the level comes from loglevel.ForCode so caller-caused codes are
// warn and operational codes are error. Legs cancelled because a sibling
// failed (ctx done + Canceled) log at trace instead.
// Inputs: ctx, movement/downstream names, the call start time, and the
// downstream error. Output: none.
func (s *Service) LogMovementFailure(ctx context.Context, movement, downstream string, start time.Time, err error) {
	s.logMovementFailure(ctx, movement, downstream, start, err)
}

// LogRejected emits the debug record for a request rejected before any
// downstream movement (missing caller or invalid input).
// Inputs: ctx, the movement name, and a short reason token. Output: none.
func (s *Service) LogRejected(ctx context.Context, movement, reason string) {
	s.logRejected(ctx, movement, reason)
}

// ValidateOrgID parses an organization_id argument shared by the
// org-scoped screen movements.
// Inputs: ctx, movement name (for rejection logging), raw org id.
// Output: the trimmed org id, or an InvalidArgument error (logged debug).
func (s *Service) ValidateOrgID(ctx context.Context, movement, raw string) (string, error) {
	return s.validateOrgID(ctx, movement, raw)
}

// RequireOrgMembership is the UI's org gate, moved inside Orchestra: the
// caller must have an active membership in orgID. It runs sequentially
// before any fan-out (dependent step), preserving the UI's 404 semantics:
// a non-member org is indistinguishable from a missing one (NotFound).
// Inputs: ctx (callCtx already carries caller metadata + timeout),
// movement name, and the validated org id. Output: nil when a member,
// NotFound when not, or the downstream error unchanged.
func (s *Service) RequireOrgMembership(ctx context.Context, movement, orgID string) error {
	return s.requireOrgMembership(ctx, movement, orgID)
}

// RequireCaller logs and returns Unauthenticated when ctx has no caller
// (the auth interceptor normally enforces this first).
// Inputs: ctx and movement name. Output: true when a caller is present.
func (s *Service) RequireCaller(ctx context.Context, movement string) bool {
	return s.requireCaller(ctx, movement)
}
