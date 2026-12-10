package push

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	otelcodes "go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	pushv1 "github.com/xotapy-main/courseGo/internal/generated/push/v1"
	"github.com/xotapy-main/courseGo/internal/grpc/tracectx"
)

const pushMethod = "/tripgo.push.v1.PushService/SendPush"

// ErrRateLimited reports that the push service rejected the call due to limits.
var ErrRateLimited = errors.New("push service rate limited")

// GRPCError describes a failed push gRPC call, keeping the gRPC code for logs and metrics.
type GRPCError struct {
	Code    codes.Code
	Message string
	Base    error
}

func (e *GRPCError) Error() string {
	return fmt.Sprintf("push service returned %s: %s", e.Code, e.Message)
}

// Unwrap exposes the base error so callers can keep using errors.Is.
func (e *GRPCError) Unwrap() error { return e.Base }

// GRPCClient is the gRPC implementation of the push gateway.
type GRPCClient struct {
	conn           *grpc.ClientConn
	client         pushv1.PushServiceClient
	timeout        time.Duration
	logger         *slog.Logger
	tracer         trace.Tracer
	clientDuration metric.Float64Histogram
}

// NewGRPCClient creates the client once; the connection is reused for every call.
func NewGRPCClient(
	addr string,
	timeout time.Duration,
	logger *slog.Logger,
	clientDuration metric.Float64Histogram,
) (*GRPCClient, error) {
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("dial push grpc: %w", err)
	}
	return &GRPCClient{
		conn:           conn,
		client:         pushv1.NewPushServiceClient(conn),
		timeout:        timeout,
		logger:         logger,
		tracer:         otel.Tracer("trip-service"),
		clientDuration: clientDuration,
	}, nil
}

// RequestPosition asks the push service to request a fresh coordinate from the driver.
func (c *GRPCClient) RequestPosition(ctx context.Context, driverID, tripID uuid.UUID) error {
	requestID := uuid.NewString()

	ctx, span := c.tracer.Start(ctx, "push.request_position",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("push.request_id", requestID),
			attribute.String("trip.id", tripID.String()),
			attribute.String("driver.id", driverID.String()),
			attribute.String("rpc.system", "grpc"),
			attribute.String("rpc.method", pushMethod),
		),
	)
	defer span.End()

	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	ctx = tracectx.Inject(ctx)

	start := time.Now()
	resp, err := c.client.SendPush(ctx, &pushv1.SendPushRequest{
		RequestId:   requestID,
		RecipientId: driverID.String(),
		Kind:        pushv1.PushKind_PUSH_KIND_REQUEST_POSITION,
		Data:        map[string]string{"trip_id": tripID.String()},
	})
	code := status.Code(err)

	span.SetAttributes(attribute.String("rpc.grpc.status_code", code.String()))
	c.observe(ctx, code, time.Since(start))

	if err != nil {
		span.SetStatus(otelcodes.Error, code.String())
		span.SetAttributes(attribute.String("error.type", code.String()))
		c.logFailure(ctx, code, requestID, tripID)
		return &GRPCError{Code: code, Message: status.Convert(err).Message(), Base: baseError(code)}
	}

	span.SetAttributes(attribute.String("push.message_id", resp.GetMessageId()))
	return nil
}

// Close closes the reused connection.
func (c *GRPCClient) Close() {
	if err := c.conn.Close(); err != nil {
		c.logger.Warn("push grpc close", slog.String("error", err.Error()))
	}
}

func (c *GRPCClient) observe(ctx context.Context, code codes.Code, d time.Duration) {
	if c.clientDuration == nil {
		return
	}
	c.clientDuration.Record(ctx, d.Seconds(), metric.WithAttributes(
		attribute.String("rpc.method", pushMethod),
		attribute.String("rpc.grpc.status_code", code.String()),
	))
}

func (c *GRPCClient) logFailure(ctx context.Context, code codes.Code, requestID string, tripID uuid.UUID) {
	switch code {
	case codes.Unavailable, codes.DeadlineExceeded, codes.ResourceExhausted:
		c.logger.WarnContext(ctx, "push service call degraded",
			slog.String("grpc_code", code.String()),
			slog.String("request_id", requestID),
			slog.String("trip_id", tripID.String()),
		)
	default:
		c.logger.DebugContext(ctx, "push service call failed",
			slog.String("grpc_code", code.String()),
			slog.String("request_id", requestID),
		)
	}
}

func baseError(code codes.Code) error {
	switch code {
	case codes.DeadlineExceeded:
		return context.DeadlineExceeded
	case codes.Canceled:
		return context.Canceled
	case codes.ResourceExhausted:
		return ErrRateLimited
	case codes.Unavailable, codes.Internal, codes.Unknown, codes.DataLoss, codes.Aborted, codes.Unimplemented:
		return ErrServerStatus
	default:
		return ErrClientStatus
	}
}
