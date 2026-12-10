// Package grpcserver configures the gRPC server for trip-service.
package grpcserver

import (
	"context"
	"log/slog"
	"net"
	"time"

	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	tripv1 "github.com/xotapy-main/courseGo/internal/generated/trip/v1"
	"github.com/xotapy-main/courseGo/internal/grpc/interceptor"
	grpcposcreate "github.com/xotapy-main/courseGo/internal/grpc/position/create"
	grpcposlist "github.com/xotapy-main/courseGo/internal/grpc/position/list"
	grpcwatch "github.com/xotapy-main/courseGo/internal/grpc/position/watch"
	grpccreate "github.com/xotapy-main/courseGo/internal/grpc/trip/create"
	grpcfinish "github.com/xotapy-main/courseGo/internal/grpc/trip/finish"
	grpcget "github.com/xotapy-main/courseGo/internal/grpc/trip/get"
)

// Handlers is the set of gRPC method implementations.
type Handlers struct {
	CreateTrip         *grpccreate.Handler
	GetTrip            *grpcget.Handler
	FinishTrip         *grpcfinish.Handler
	AddPosition        *grpcposcreate.Handler
	ListPositions      *grpcposlist.Handler
	WatchTripPositions *grpcwatch.Handler
}

// Config carries everything needed to build the server.
type Config struct {
	Addr           string
	Logger         *slog.Logger
	Tracer         trace.Tracer
	ServerDuration metric.Float64Histogram
	Handlers       Handlers
}

// Server wraps grpc.Server with graceful shutdown.
type Server struct {
	inner  *grpc.Server
	addr   string
	logger *slog.Logger
	health *health.Server
}

// New creates a configured gRPC server with interceptor chain, health and reflection.
func New(cfg Config) *Server {
	srv := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			interceptor.UnaryRecover(cfg.Logger),
			interceptor.UnaryTracing(cfg.Tracer),
			interceptor.UnaryLogging(cfg.Logger),
			interceptor.UnaryMetrics(cfg.ServerDuration),
		),
		grpc.ChainStreamInterceptor(
			interceptor.StreamRecover(cfg.Logger),
			interceptor.StreamTracing(cfg.Tracer),
			interceptor.StreamLogging(cfg.Logger),
			interceptor.StreamMetrics(cfg.ServerDuration),
		),
	)

	tripv1.RegisterTripServiceServer(srv, &tripServiceAdapter{h: cfg.Handlers})

	hsrv := health.NewServer()
	hsrv.SetServingStatus("tripgo.trip.v1.TripService", healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(srv, hsrv)
	reflection.Register(srv)

	return &Server{inner: srv, addr: cfg.Addr, logger: cfg.Logger, health: hsrv}
}

// Serve binds the listener and blocks until stopped.
func (s *Server) Serve() error {
	lis, err := net.Listen("tcp", s.addr)
	if err != nil {
		return err
	}
	s.logger.Info("starting gRPC server", slog.String("addr", s.addr))
	return s.inner.Serve(lis)
}

// GracefulStopWithTimeout stops accepting new calls and waits for in-flight
// ones; after timeout it forces Stop, because a live stream would block
// GracefulStop forever.
func (s *Server) GracefulStopWithTimeout(timeout time.Duration) {
	s.health.SetServingStatus("tripgo.trip.v1.TripService", healthpb.HealthCheckResponse_NOT_SERVING)

	done := make(chan struct{})
	go func() {
		s.inner.GracefulStop()
		close(done)
	}()

	select {
	case <-done:
		s.logger.Info("gRPC server stopped gracefully")
	case <-time.After(timeout):
		s.logger.Warn("gRPC graceful stop timed out, forcing stop", slog.Duration("timeout", timeout))
		s.inner.Stop()
	}
}

type tripServiceAdapter struct {
	tripv1.UnimplementedTripServiceServer
	h Handlers
}

func (a *tripServiceAdapter) CreateTrip(ctx context.Context, req *tripv1.CreateTripRequest) (*tripv1.Trip, error) {
	return a.h.CreateTrip.Handle(ctx, req)
}

func (a *tripServiceAdapter) GetTrip(ctx context.Context, req *tripv1.GetTripRequest) (*tripv1.Trip, error) {
	return a.h.GetTrip.Handle(ctx, req)
}

func (a *tripServiceAdapter) FinishTrip(ctx context.Context, req *tripv1.FinishTripRequest) (*tripv1.Trip, error) {
	return a.h.FinishTrip.Handle(ctx, req)
}

func (a *tripServiceAdapter) AddPosition(ctx context.Context, req *tripv1.AddPositionRequest) (*tripv1.Position, error) {
	return a.h.AddPosition.Handle(ctx, req)
}

func (a *tripServiceAdapter) ListPositions(ctx context.Context, req *tripv1.ListPositionsRequest) (*tripv1.ListPositionsResponse, error) {
	return a.h.ListPositions.Handle(ctx, req)
}

func (a *tripServiceAdapter) WatchTripPositions(req *tripv1.WatchTripPositionsRequest, stream tripv1.TripService_WatchTripPositionsServer) error {
	return a.h.WatchTripPositions.Handle(req, stream)
}
