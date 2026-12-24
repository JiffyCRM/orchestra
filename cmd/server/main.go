package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/JiffyCRM/orchestra/internal/clients"
	"github.com/JiffyCRM/orchestra/internal/config"
	"github.com/JiffyCRM/orchestra/internal/loglevel"
	"github.com/JiffyCRM/orchestra/internal/orchestration"
	"github.com/JiffyCRM/orchestra/internal/server"
	"github.com/JiffyCRM/orchestra/internal/version"
)

// main is the process entry point; it prints the version for --version and
// otherwise runs the server, exiting nonzero on failure.
// Inputs: os.Args. Output: none (process exit code only).
func main() {
	if len(os.Args) == 2 && (os.Args[1] == "--version" || os.Args[1] == "-version") {
		fmt.Println(version.Version)
		return
	}

	if err := run(); err != nil {
		slog.Error("orchestra server failed", "error", err)
		os.Exit(1)
	}
}

// run loads config, dials warm downstream channels, and serves gRPC until
// SIGINT/SIGTERM, then drains in-flight calls.
// Inputs: environment via config.Load. Output: nil on clean shutdown, an
// error describing startup or serving failure otherwise.
func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	// Every system log line from this process carries service=orchestra so
	// output stays attributable when all services' logs are interleaved
	// (e.g. `make up-backend` / `make logs` in overview).
	logger := loglevel.NewLogger(os.Stdout, cfg.LogLevel).With("service", "orchestra")
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	downstreams, err := clients.Dial(cfg.UserAddr, cfg.MembershipAddr, cfg.EntityAddr, cfg.IdentityLinkAddr, cfg.RecordAddr)
	if err != nil {
		return fmt.Errorf("create downstream clients: %w", err)
	}
	defer downstreams.Close()

	orchestraService := orchestration.New(downstreams.User, downstreams.Membership, downstreams.Entity, downstreams.Record, downstreams.Identity, logger, cfg.DownstreamTimeout)
	grpcServer, healthServer := server.NewGRPCServer(orchestraService, logger)

	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.GRPCPort))
	if err != nil {
		return fmt.Errorf("listen on gRPC port %d: %w", cfg.GRPCPort, err)
	}

	healthCtx, cancelHealth := context.WithCancel(ctx)
	defer cancelHealth()
	go server.RunHealthLoop(healthCtx, healthServer, downstreams.HealthCheckers(), logger, 5*time.Second)

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- grpcServer.Serve(listener)
	}()

	logger.Info("orchestra gRPC server started",
		"port", cfg.GRPCPort,
		"user_addr", cfg.UserAddr,
		"membership_addr", cfg.MembershipAddr,
		"entity_addr", cfg.EntityAddr,
		"identity_link_addr", cfg.IdentityLinkAddr,
		"record_addr", cfg.RecordAddr,
		"downstream_timeout", cfg.DownstreamTimeout.String(),
		"version", version.Version,
	)

	select {
	case err := <-serveErr:
		if err != nil {
			return fmt.Errorf("serve gRPC: %w", err)
		}
		return nil
	case <-ctx.Done():
		logger.Info("shutting down orchestra server")
	}

	cancelHealth()

	stopped := make(chan struct{})
	go func() {
		grpcServer.GracefulStop()
		close(stopped)
	}()

	select {
	case <-stopped:
	case <-time.After(10 * time.Second):
		logger.Warn("graceful stop timed out after 10s; forcing server stop")
		grpcServer.Stop()
	}

	return nil
}
