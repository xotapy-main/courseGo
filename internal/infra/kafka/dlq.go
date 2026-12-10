package kafka

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// DLQReason classifies why a command was routed to the dead letter queue.
type DLQReason string

// Reasons reported in the dlq.reason header.
const (
	DLQReasonInvalidJSON DLQReason = "invalid_json"
	DLQReasonValidation  DLQReason = "validation_failed"
	DLQReasonDomain      DLQReason = "domain_error"
	DLQReasonInternal    DLQReason = "internal_error"
)

// DeadMessage is a Kafka message the consumer failed to process.
type DeadMessage struct {
	Reason     DLQReason
	Err        error
	Original   kafka.Message
	OccurredAt time.Time
}

// DLQPublisher writes failed commands to the dead letter queue.
type DLQPublisher struct {
	writer *kafka.Writer
	logger *slog.Logger
	tracer trace.Tracer
	now    func() time.Time
}

// NewDLQPublisher creates a reusable writer for the DLQ topic.
func NewDLQPublisher(brokers []string, topic string, writeTimeout time.Duration, logger *slog.Logger) *DLQPublisher {
	return &DLQPublisher{
		writer: &kafka.Writer{
			Addr:                   kafka.TCP(brokers...),
			Topic:                  topic,
			Balancer:               &kafka.LeastBytes{},
			RequiredAcks:           kafka.RequireAll,
			MaxAttempts:            1,
			WriteTimeout:           writeTimeout,
			AllowAutoTopicCreation: true,
		},
		logger: logger,
		tracer: otel.Tracer("trip-service"),
		now:    func() time.Time { return time.Now().UTC() },
	}
}

// Publish writes the failed message to the DLQ with the six mandatory headers.
func (p *DLQPublisher) Publish(ctx context.Context, dead DeadMessage) error {
	if dead.OccurredAt.IsZero() {
		dead.OccurredAt = p.now()
	}
	original := dead.Original

	ctx, span := p.tracer.Start(ctx, "publish_dlq",
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(
			attribute.String("messaging.system", "kafka"),
			attribute.String("messaging.destination.name", p.writer.Topic),
			attribute.String("messaging.operation", "publish"),
			attribute.String("dlq.reason", string(dead.Reason)),
		),
	)
	defer span.End()

	carrier := headerCarrier{
		{Key: "dlq.reason", Value: []byte(string(dead.Reason))},
		{Key: "dlq.error", Value: []byte(errorMessage(dead.Err))},
		{Key: "dlq.original_topic", Value: []byte(original.Topic)},
		{Key: "dlq.original_partition", Value: []byte(strconv.Itoa(original.Partition))},
		{Key: "dlq.original_offset", Value: []byte(strconv.FormatInt(original.Offset, 10))},
		{Key: "dlq.occurred_at", Value: []byte(dead.OccurredAt.Format(time.RFC3339Nano))},
	}
	// Keep the original headers (content-type, traceparent) unless overridden.
	for _, h := range original.Headers {
		if h.Key == "" || carrier.Get(h.Key) != "" {
			continue
		}
		carrier = append(carrier, h)
	}
	otel.GetTextMapPropagator().Inject(ctx, &carrier)

	if err := p.writer.WriteMessages(ctx, kafka.Message{
		Key:     original.Key,
		Value:   original.Value,
		Headers: carrier,
	}); err != nil {
		p.logger.ErrorContext(ctx, "dlq publish failed",
			slog.String("error", err.Error()),
			slog.String("reason", string(dead.Reason)),
			slog.String("topic", p.writer.Topic),
		)
		return fmt.Errorf("publish to dlq: %w", err)
	}

	// README п. 5.5: отправка в DLQ логируется уровнем Error, ровно один раз.
	p.logger.ErrorContext(ctx, "command sent to dlq",
		slog.String("reason", string(dead.Reason)),
		slog.String("error", errorMessage(dead.Err)),
		slog.String("original_topic", original.Topic),
		slog.Int("original_partition", original.Partition),
		slog.Int64("original_offset", original.Offset),
	)
	return nil
}

// Close flushes and closes the DLQ writer.
func (p *DLQPublisher) Close() error {
	return p.writer.Close()
}

func errorMessage(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
