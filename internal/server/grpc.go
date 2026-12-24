package server

import (
	"log/slog"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	orchestrav1 "github.com/JiffyCRM/orchestra/api/orchestra/v1"
	"github.com/JiffyCRM/orchestra/internal/auth"
)

// NewGRPCServer builds the Orchestra gRPC server with recovery, system
// (local) request logging, and x-user-id auth interceptors, plus the
// standard health service and reflection.
// Inputs: the OrchestraService implementation and the process logger.
// Output: the gRPC server and the health server whose status the health
// loop maintains.
func NewGRPCServer(orchestraService orchestrav1.OrchestraServiceServer, logger *slog.Logger) (*grpc.Server, *health.Server) {
	healthServer := health.NewServer()
	healthServer.SetServingStatus("", healthpb.HealthCheckResponse_NOT_SERVING)

	grpcServer := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			recoveryInterceptor(logger),
			loggingInterceptor(logger),
			auth.UnaryServerInterceptor(),
		),
	)

	orchestrav1.RegisterOrchestraServiceServer(grpcServer, orchestraService)
	healthpb.RegisterHealthServer(grpcServer, healthServer)
	reflection.Register(grpcServer)

	return grpcServer, healthServer
}
