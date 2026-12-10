package interceptor

import (
	"context"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"google.golang.org/grpc"
	"google.golang.org/grpc/status"
)

// UnaryMetrics records rpc.server.duration histogram.
func UnaryMetrics(histogram metric.Float64Histogram) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()
		resp, err := handler(ctx, req)
		code := status.Code(err)
		if histogram != nil {
			histogram.Record(ctx, time.Since(start).Seconds(), metric.WithAttributes(
				attribute.String("rpc.method", info.FullMethod),
				attribute.String("rpc.grpc.status_code", code.String()),
			))
		}
		return resp, err
	}
}

// StreamMetrics records rpc.server.duration histogram for streams.
func StreamMetrics(histogram metric.Float64Histogram) grpc.StreamServerInterceptor {
	return func(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		start := time.Now()
		err := handler(srv, ss)
		code := status.Code(err)
		if histogram != nil {
			histogram.Record(ss.Context(), time.Since(start).Seconds(), metric.WithAttributes(
				attribute.String("rpc.method", info.FullMethod),
				attribute.String("rpc.grpc.status_code", code.String()),
			))
		}
		return err
	}
}
