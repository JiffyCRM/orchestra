package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/JiffyCRM/orchestra/internal/loglevel"
)

// TestLoadDefaults verifies required-address enforcement and defaults.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestLoadDefaults(t *testing.T) {
	t.Setenv("GRPC_PORT", "")
	t.Setenv("LOG_LEVEL", "")
	t.Setenv("DOWNSTREAM_TIMEOUT", "")
	t.Setenv("USER_ADDR", "")
	t.Setenv("MEMBERSHIP_ADDR", "")
	t.Setenv("ENTITY_ADDR", "")
	t.Setenv("IDENTITY_LINK_ADDR", "")
	t.Setenv("RECORD_ADDR", "record:50055")

	_, err := Load()
	require.Error(t, err, "missing USER_ADDR must fail")

	t.Setenv("USER_ADDR", "user:50053")
	_, err = Load()
	require.Error(t, err, "missing MEMBERSHIP_ADDR must fail")

	t.Setenv("MEMBERSHIP_ADDR", "membership:50052")
	_, err = Load()
	require.Error(t, err, "missing ENTITY_ADDR must fail")

	t.Setenv("ENTITY_ADDR", "entity:50054")
	_, err = Load()
	require.Error(t, err, "missing IDENTITY_LINK_ADDR must fail")

	t.Setenv("IDENTITY_LINK_ADDR", "identity-link:50051")
	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, 50061, cfg.GRPCPort)
	assert.Equal(t, "user:50053", cfg.UserAddr)
	assert.Equal(t, "membership:50052", cfg.MembershipAddr)
	assert.Equal(t, "entity:50054", cfg.EntityAddr)
	assert.Equal(t, "identity-link:50051", cfg.IdentityLinkAddr)
	assert.Equal(t, "record:50055", cfg.RecordAddr)
	assert.Equal(t, 4*time.Second, cfg.DownstreamTimeout)

	t.Setenv("LOG_LEVEL", "trace")
	cfg, err = Load()
	require.NoError(t, err)
	assert.Equal(t, loglevel.Trace, cfg.LogLevel)
}

// TestLoadInvalidValues verifies malformed port/timeout values are rejected.
// Inputs: none (test). Output: none; fails on assertion mismatch.
func TestLoadInvalidValues(t *testing.T) {
	t.Setenv("USER_ADDR", "user:50053")
	t.Setenv("MEMBERSHIP_ADDR", "membership:50052")
	t.Setenv("ENTITY_ADDR", "entity:50054")
	t.Setenv("IDENTITY_LINK_ADDR", "identity-link:50051")

	t.Setenv("GRPC_PORT", "not-a-port")
	t.Setenv("DOWNSTREAM_TIMEOUT", "")
	_, err := Load()
	require.Error(t, err)

	t.Setenv("GRPC_PORT", "")
	t.Setenv("DOWNSTREAM_TIMEOUT", "-1s")
	_, err = Load()
	require.Error(t, err)
}
