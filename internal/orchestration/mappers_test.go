package orchestration

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	membershipv1 "github.com/JiffyCRM/orchestra/api/membership/v1"
	userv1 "github.com/JiffyCRM/orchestra/api/user/v1"
)

// TestMapUserProfile verifies field-by-field mapping and nil handling.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestMapUserProfile(t *testing.T) {
	assert.Nil(t, MapUserProfile(nil))

	profile := MapUserProfile(&userv1.User{
		InternalId: TargetID,
		Name:       "Ada",
		AvatarUrl:  "https://example.invalid/a.png",
	})
	require.NotNil(t, profile)
	assert.Equal(t, TargetID, profile.GetInternalId())
	assert.Equal(t, "Ada", profile.GetName())
	assert.Equal(t, "https://example.invalid/a.png", profile.GetAvatarUrl())
}

// TestMapOrganizations verifies mapping preserves order, drops nil
// entries, and returns an empty (non-nil) slice for nil input.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestMapOrganizations(t *testing.T) {
	assert.Empty(t, MapOrganizations(nil))
	assert.Empty(t, MapOrganizations([]*membershipv1.Organization{nil}))

	mapped := MapOrganizations([]*membershipv1.Organization{
		{OrganizationId: "a", Slug: "a"},
		nil,
		{OrganizationId: "b", Slug: "b"},
	})
	require.Len(t, mapped, 2)
	assert.Equal(t, "a", mapped[0].GetOrganizationId())
	assert.Equal(t, "b", mapped[1].GetOrganizationId())
}
