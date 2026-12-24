package auth

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const healthMethodPrefix = "/grpc.health.v1.Health/"

// ensureUserMethod is exempt like health: at sign-in there is no session
// user yet, mirroring identity-link's own GetOrCreate exemption. The
// handler synthesizes downstream caller metadata from the resolved
// identity for its profile legs; trust model is unchanged (private
// network, unauthenticated x-user-id as everywhere else).
const ensureUserMethod = "/orchestra.v1.OrchestraService/EnsureUser"

// UnaryServerInterceptor extracts and validates the x-user-id metadata key.
// The standard gRPC health service and EnsureUser are exempt so readiness
// probes and first sign-ins work without an end-user identity.
// Inputs: the standard interceptor arguments. Output: the handler result, or
// Unauthenticated when x-user-id is missing or not a valid non-nil UUID.
func UnaryServerInterceptor() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if strings.HasPrefix(info.FullMethod, healthMethodPrefix) || info.FullMethod == ensureUserMethod {
			return handler(ctx, req)
		}

		md, ok := metadata.FromIncomingContext(ctx)
		if !ok {
			return nil, status.Error(codes.Unauthenticated, "x-user-id metadata is required")
		}

		values := md.Get(MetadataKey)
		if len(values) != 1 || strings.TrimSpace(values[0]) == "" {
			return nil, status.Error(codes.Unauthenticated, "x-user-id metadata is required")
		}

		userID, err := uuid.Parse(strings.TrimSpace(values[0]))
		if err != nil || userID == uuid.Nil {
			return nil, status.Error(codes.Unauthenticated, "x-user-id metadata must be a valid UUID")
		}

		return handler(context.WithValue(ctx, userIDKey{}, userID), req)
	}
}
