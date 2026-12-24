package auth

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/grpc/metadata"
)

// MetadataKey is the gRPC metadata key carrying the caller identity.
const MetadataKey = "x-user-id"

type userIDKey struct{}

// UserIDFromContext returns the authenticated internal user ID.
// Input: a context that passed UnaryServerInterceptor. Output: the caller
// UUID and whether a valid non-nil ID was present.
func UserIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	userID, ok := ctx.Value(userIDKey{}).(uuid.UUID)
	if !ok || userID == uuid.Nil {
		return uuid.Nil, false
	}
	return userID, true
}

// WithSynthesizedCaller returns ctx carrying userID as the outgoing
// x-user-id, for workflow legs that act on a just-resolved identity
// (EnsureUser's profile legs, where no session caller exists).
// Input: ctx and the identity UUID string. Output: context with outgoing
// x-user-id metadata set to that ID.
func WithSynthesizedCaller(ctx context.Context, userID string) context.Context {
	return metadata.AppendToOutgoingContext(ctx, MetadataKey, userID)
}

// OutgoingContext returns ctx carrying the caller identity for downstream
// calls, forwarded unchanged from the inbound request.
// Input: the inbound handler context. Output: a context whose outgoing
// metadata contains the same x-user-id the caller presented.
func OutgoingContext(ctx context.Context) context.Context {
	userID, ok := UserIDFromContext(ctx)
	if !ok {
		return ctx
	}
	return metadata.AppendToOutgoingContext(ctx, MetadataKey, userID.String())
}
