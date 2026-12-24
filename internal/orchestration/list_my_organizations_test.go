package orchestration

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	membershipv1 "github.com/JiffyCRM/orchestra/api/membership/v1"
	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
)

// TestListMyOrganizationsMapsAndForwards verifies organization mapping and
// caller forwarding for the membership pass-through.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestListMyOrganizationsMapsAndForwards(t *testing.T) {
	orgA := "33333333-3333-3333-3333-333333333333"
	memberships := &FakeMembershipReader{Resp: &membershipv1.ListOrganizationsResponse{
		Organizations: []*membershipv1.Organization{{
			OrganizationId: orgA,
			Name:           "Acme",
			Slug:           "acme",
			Status:         "active",
		}},
	}}
	svc := New(&FakeUserReader{}, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	resp, err := RunThroughAuth(IncomingCtx(CallerID), MethodLst, func(ctx context.Context, _ any) (any, error) {
		return svc.ListMyOrganizations(ctx, &orchestrav1.ListMyOrganizationsRequest{})
	})
	require.NoError(t, err)
	orgs := resp.(*orchestrav1.ListMyOrganizationsResponse).GetOrganizations()
	require.Len(t, orgs, 1)
	assert.Equal(t, orgA, orgs[0].GetOrganizationId())
	assert.Equal(t, "acme", orgs[0].GetSlug())
	assert.Equal(t, CallerID, memberships.GotCallerID)
	assert.Equal(t, 1, memberships.Calls)
}

// TestListMyOrganizationsDownstreamError verifies downstream failures
// propagate with their code intact.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestListMyOrganizationsDownstreamError(t *testing.T) {
	memberships := &FakeMembershipReader{Err: status.Error(codes.Unavailable, "connection refused")}
	svc := New(&FakeUserReader{}, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	_, err := RunThroughAuth(IncomingCtx(CallerID), MethodLst, func(ctx context.Context, _ any) (any, error) {
		return svc.ListMyOrganizations(ctx, &orchestrav1.ListMyOrganizationsRequest{})
	})
	require.Error(t, err)
	assert.Equal(t, codes.Unavailable, status.Code(err))
}

// TestEveryDownstreamCodePassesThroughListMyOrganizations verifies the
// membership.ListMyOrganizations movement preserves every downstream code.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestEveryDownstreamCodePassesThroughListMyOrganizations(t *testing.T) {
	for _, code := range PassthroughCodes {
		t.Run(code.String(), func(t *testing.T) {
			memberships := &FakeMembershipReader{Err: status.Error(code, "downstream")}
			svc := New(&FakeUserReader{}, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

			_, err := RunThroughAuth(IncomingCtx(CallerID), MethodLst, func(ctx context.Context, _ any) (any, error) {
				return svc.ListMyOrganizations(ctx, &orchestrav1.ListMyOrganizationsRequest{})
			})
			require.Error(t, err)
			assert.Equal(t, code, status.Code(err))
			assert.Equal(t, 1, memberships.Calls)
		})
	}
}

// TestListMyOrganizationsSkipsNilEntries verifies nil downstream entries
// are dropped and the rest map in order.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestListMyOrganizationsSkipsNilEntries(t *testing.T) {
	orgA := "33333333-3333-3333-3333-333333333333"
	orgB := "44444444-4444-4444-4444-444444444444"
	memberships := &FakeMembershipReader{Resp: &membershipv1.ListOrganizationsResponse{
		Organizations: []*membershipv1.Organization{
			{OrganizationId: orgA, Slug: "a"},
			nil,
			{OrganizationId: orgB, Slug: "b"},
		},
	}}
	svc := New(&FakeUserReader{}, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	resp, err := RunThroughAuth(IncomingCtx(CallerID), MethodLst, func(ctx context.Context, _ any) (any, error) {
		return svc.ListMyOrganizations(ctx, &orchestrav1.ListMyOrganizationsRequest{})
	})
	require.NoError(t, err)
	orgs := resp.(*orchestrav1.ListMyOrganizationsResponse).GetOrganizations()
	require.Len(t, orgs, 2)
	assert.Equal(t, orgA, orgs[0].GetOrganizationId())
	assert.Equal(t, orgB, orgs[1].GetOrganizationId())
}

// TestListMyOrganizationsMissingCallerByService verifies a direct handler
// call without an authenticated caller context is Unauthenticated.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestListMyOrganizationsMissingCallerByService(t *testing.T) {
	memberships := &FakeMembershipReader{}
	svc := New(&FakeUserReader{}, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	_, err := svc.ListMyOrganizations(context.Background(), &orchestrav1.ListMyOrganizationsRequest{})
	require.Error(t, err)
	assert.Equal(t, codes.Unauthenticated, status.Code(err))
	assert.Equal(t, 0, memberships.Calls)
}

// TestListMyOrganizationsNilResponseInternal verifies an empty (nil, nil)
// downstream reply surfaces as Internal.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestListMyOrganizationsNilResponseInternal(t *testing.T) {
	svc := New(&FakeUserReader{}, &FakeMembershipReader{}, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), time.Second)

	_, err := RunThroughAuth(IncomingCtx(CallerID), MethodLst, func(ctx context.Context, _ any) (any, error) {
		return svc.ListMyOrganizations(ctx, &orchestrav1.ListMyOrganizationsRequest{})
	})
	require.Error(t, err)
	assert.Equal(t, codes.Internal, status.Code(err))
}

// TestListMyOrganizationsDownstreamTimeout verifies a downstream exceeding
// DOWNSTREAM_TIMEOUT surfaces DeadlineExceeded.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestListMyOrganizationsDownstreamTimeout(t *testing.T) {
	memberships := &FakeMembershipReader{Block: true}
	svc := New(&FakeUserReader{}, memberships, &FakeEntityReader{}, &FakeRecordReader{}, &FakeIdentityReader{}, TestLogger(), 20*time.Millisecond)

	_, err := RunThroughAuth(IncomingCtx(CallerID), MethodLst, func(ctx context.Context, _ any) (any, error) {
		return svc.ListMyOrganizations(ctx, &orchestrav1.ListMyOrganizationsRequest{})
	})
	require.Error(t, err)
	assert.Equal(t, codes.DeadlineExceeded, status.Code(err))
}
