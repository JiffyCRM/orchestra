package orchestration

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	userv1 "github.com/JiffyCRM/orchestra/api/user/v1"
)

// trackingUserReader records peak concurrent GetUser calls.
type trackingUserReader struct {
	inFlight  int32
	maxFlight int32
	calls     int32
	failID    string
}

// GetUser tracks concurrency, sleeps briefly, and returns a profile
// named after the id (or NotFound for failID).
// Inputs: ctx and request. Output: canned profile or error.
func (f *trackingUserReader) GetUser(_ context.Context, in *userv1.GetUserRequest, _ ...grpc.CallOption) (*userv1.User, error) {
	atomic.AddInt32(&f.calls, 1)
	current := atomic.AddInt32(&f.inFlight, 1)
	for {
		peak := atomic.LoadInt32(&f.maxFlight)
		if current <= peak || atomic.CompareAndSwapInt32(&f.maxFlight, peak, current) {
			break
		}
	}
	defer atomic.AddInt32(&f.inFlight, -1)
	time.Sleep(5 * time.Millisecond)
	if in.GetInternalId() == f.failID {
		return nil, status.Error(codes.NotFound, "no profile")
	}
	return &userv1.User{InternalId: in.GetInternalId(), Name: "user-" + in.GetInternalId()}, nil
}

// TestResolveProfilesBoundedAndDeduped verifies batched resolution runs
// in parallel but never more than maxConcurrentProfileLookups at once,
// dedupes ids, and omits failures.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestResolveProfilesBoundedAndDeduped(t *testing.T) {
	ids := make([]string, 0, 24)
	for i := range 20 {
		ids = append(ids, fmt.Sprintf("id-%02d", i))
	}
	ids = append(ids, ids[0], ids[1], "") // duplicates + empty dropped
	tracker := &trackingUserReader{failID: "id-03"}
	svc := New(tracker, &FakeMembershipReader{}, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	resolved := svc.resolveProfiles(context.Background(), "TestResolveProfiles", ids)

	assert.Equal(t, int32(20), atomic.LoadInt32(&tracker.calls), "one call per unique non-empty id")
	assert.LessOrEqual(t, atomic.LoadInt32(&tracker.maxFlight), int32(maxConcurrentProfileLookups))
	assert.GreaterOrEqual(t, atomic.LoadInt32(&tracker.maxFlight), int32(2), "must actually parallelize")
	require.Len(t, resolved, 19, "failed id omitted, rest resolved")
	assert.NotContains(t, resolved, "id-03")
	assert.Equal(t, "user-id-00", resolved["id-00"].GetName())
}

// UpsertUser is unused by resolveProfiles tests; satisfies userReader.
func (f *trackingUserReader) UpsertUser(_ context.Context, _ *userv1.UpsertUserRequest, _ ...grpc.CallOption) (*userv1.User, error) {
	return nil, status.Error(codes.Unimplemented, "unused")
}

// DeleteUser is unused by resolveProfiles tests; satisfies userReader.
func (f *trackingUserReader) DeleteUser(_ context.Context, _ *userv1.DeleteUserRequest, _ ...grpc.CallOption) (*emptypb.Empty, error) {
	return &emptypb.Empty{}, nil
}
