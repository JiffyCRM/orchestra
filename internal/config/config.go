package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/JiffyCRM/orchestra/internal/loglevel"
)

const (
	defaultGRPCPort       = 50061
	defaultDownstreamWait = 4 * time.Second
)

// Config holds Orchestra runtime settings loaded from the environment.
//
// Inputs: GRPC_PORT (default 50061), LOG_LEVEL (default info; trace/debug/
// info/warn/error — see internal/loglevel), USER_ADDR, MEMBERSHIP_ADDR,
// ENTITY_ADDR, IDENTITY_LINK_ADDR, and RECORD_ADDR (required downstream gRPC addresses), and
// DOWNSTREAM_TIMEOUT (default 4s, applied per downstream call so a slow
// domain service cannot consume the UI caller's whole 5s deadline).
// Output: the validated Config; Load returns an error naming any invalid or
// missing required variable.
type Config struct {
	GRPCPort          int
	LogLevel          slog.Level
	UserAddr          string
	MembershipAddr    string
	EntityAddr        string
	IdentityLinkAddr  string
	RecordAddr        string
	DownstreamTimeout time.Duration
}

// Load reads and validates the environment into a Config.
func Load() (Config, error) {
	port := defaultGRPCPort
	if rawPort := strings.TrimSpace(os.Getenv("GRPC_PORT")); rawPort != "" {
		parsed, err := strconv.Atoi(rawPort)
		if err != nil || parsed < 1 || parsed > 65535 {
			return Config{}, fmt.Errorf("GRPC_PORT must be a valid TCP port")
		}
		port = parsed
	}

	level, err := loglevel.Parse(os.Getenv("LOG_LEVEL"))
	if err != nil {
		return Config{}, err
	}

	userAddr := strings.TrimSpace(os.Getenv("USER_ADDR"))
	if userAddr == "" {
		return Config{}, fmt.Errorf("USER_ADDR is required")
	}

	membershipAddr := strings.TrimSpace(os.Getenv("MEMBERSHIP_ADDR"))
	if membershipAddr == "" {
		return Config{}, fmt.Errorf("MEMBERSHIP_ADDR is required")
	}

	entityAddr := strings.TrimSpace(os.Getenv("ENTITY_ADDR"))
	if entityAddr == "" {
		return Config{}, fmt.Errorf("ENTITY_ADDR is required")
	}

	identityLinkAddr := strings.TrimSpace(os.Getenv("IDENTITY_LINK_ADDR"))
	if identityLinkAddr == "" {
		return Config{}, fmt.Errorf("IDENTITY_LINK_ADDR is required")
	}

	recordAddr := strings.TrimSpace(os.Getenv("RECORD_ADDR"))
	if recordAddr == "" {
		return Config{}, fmt.Errorf("RECORD_ADDR is required")
	}

	downstreamTimeout := defaultDownstreamWait
	if raw := strings.TrimSpace(os.Getenv("DOWNSTREAM_TIMEOUT")); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil || parsed <= 0 {
			return Config{}, fmt.Errorf("DOWNSTREAM_TIMEOUT must be a positive duration")
		}
		downstreamTimeout = parsed
	}

	return Config{
		GRPCPort:          port,
		LogLevel:          level,
		UserAddr:          userAddr,
		MembershipAddr:    membershipAddr,
		EntityAddr:        entityAddr,
		IdentityLinkAddr:  identityLinkAddr,
		RecordAddr:        recordAddr,
		DownstreamTimeout: downstreamTimeout,
	}, nil
}

// String returns a log-safe summary of the config (no secrets are held).
// Input: the receiver Config. Output: a formatted one-line summary.
func (c Config) String() string {
	return fmt.Sprintf(
		"Config{GRPCPort:%d, LogLevel:%s, UserAddr:%s, MembershipAddr:%s, EntityAddr:%s, IdentityLinkAddr:%s, RecordAddr:%s, DownstreamTimeout:%s}",
		c.GRPCPort, c.LogLevel, c.UserAddr, c.MembershipAddr, c.EntityAddr, c.IdentityLinkAddr, c.RecordAddr, c.DownstreamTimeout,
	)
}
