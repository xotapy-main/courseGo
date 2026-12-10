package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	otelcodes "go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/xotapy-main/courseGo/internal/model"
)

// EventTypeTripCompleted is the only event type this service publishes.
const EventTypeTripCompleted = "trip.completed"

// TripCompletedEvent is the JSON payload of trip.events.v1.
type TripCompletedEvent struct {
	EventID    string    `json:"event_id"`
	EventType  string    `json:"event_type"`
	TripID     string    `json:"trip_id"`
	UserID     string    `json:"user_id"`
	DriverID   string    `json:"driver_id"`
	Price      int64     `json:"price"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	OccurredAt time.Time `json:"occurred_at"`
}

// ProducerMetrics holds the instruments used by the producer.
type ProducerMetrics struct {
	Published       metric.Int64Counter
	PublishDuration metric.Float64Histogram
}
type eventWriter interface {
	WriteMessages(ctx context.Context, msgs ...kafka.Message) error
}

// Producer publishes domain events to a single topic.
type Producer struct {
	writer  eventWriter
	topic   string
	logger  *slog.Logger
	tracer  trace.Tracer
	metrics ProducerMetrics
	now     func() time.Time
}

// NewProducer creates a reusable writer. Retries are disabled on purpose:
// a failed publish is lost and counted, durability is added by the outbox later.
func NewProducer(brokers []string, topic string, writeTimeout time.Duration, logger *slog.Logger, m ProducerMetrics) *Producer {
	return &Producer{
		writer: &kafka.Writer{
			Addr:                   kafka.TCP(brokers...),
			Topic:                  topic,
			Balancer:               &kafka.Hash{},
			RequiredAcks:           kafka.RequireAll,
			MaxAttempts:            1,
			WriteTimeout:           writeTimeout,
			AllowAutoTopicCreation: true,
		},
		topic:   topic,
		logger:  logger,
		tracer:  otel.Tracer("trip-service"),
		metrics: m,
		now:     time.Now,
	}
}

// PublishTripCompleted publishes the completion event keyed by trip_id.
func (p *Producer) PublishTripCompleted(ctx context.Context, tr *model.Trip) error {
	if tr == nil {
		return errors.New("publish trip completed: nil trip")
	}
	if tr.FinishedAt == nil {
		return fmt.Errorf("publish trip completed: trip %s has no finished_at", tr.ID)
	}

	event := TripCompletedEvent{
		EventID:    uuid.NewString(),
		EventType:  EventTypeTripCompleted,
		TripID:     tr.ID.String(),
		UserID:     tr.UserID.String(),
		DriverID:   tr.DriverID.String(),
		Price:      tr.Price,
		StartedAt:  tr.StartedAt.UTC(),
		FinishedAt: tr.FinishedAt.UTC(),
		OccurredAt: p.now(),
	}

	var span trace.Span
	if p.tracer != nil {
		_, span = p.tracer.Start(ctx, "publish",
			trace.WithSpanKind(trace.SpanKindProducer),
			trace.WithAttributes(
				attribute.String("messaging.system", "kafka"),
				attribute.String("messaging.destination.name", p.topic),
				attribute.String("messaging.operation", "publish"),
				attribute.String("messaging.kafka.message.key", event.TripID),
				attribute.String("messaging.message.id", event.EventID),
			),
		)
		defer span.End()
	}

	body, err := json.Marshal(event)
	if err != nil {
		p.observe(ctx, "error", 0)
		span.RecordError(err)
		span.SetStatus(otelcodes.Error, "marshal failed")
		p.logger.ErrorContext(ctx, "marshal trip completed event",
			slog.String("error", err.Error()),
			slog.String("trip_id", event.TripID),
		)
		return fmt.Errorf("marshal trip completed event: %w", err)
	}

	carrier := headerCarrier{
		{Key: "event_type", Value: []byte(event.EventType)},
		{Key: "event_id", Value: []byte(event.EventID)},
		{Key: "content-type", Value: []byte("application/json")},
	}
	otel.GetTextMapPropagator().Inject(ctx, &carrier)

	start := time.Now()
	err = p.writer.WriteMessages(ctx, kafka.Message{
		Key:     []byte(event.TripID),
		Value:   body,
		Headers: carrier,
	})
	elapsed := time.Since(start)

	if err != nil {
		p.observe(ctx, "error", elapsed)
		span.RecordError(err)
		span.SetStatus(otelcodes.Error, "publish failed")
		p.logger.ErrorContext(ctx, "publish trip completed event",
			slog.String("error", err.Error()),
			slog.String("topic", p.topic),
			slog.String("trip_id", event.TripID),
			slog.String("event_id", event.EventID),
		)
		return fmt.Errorf("publish trip completed: %w", err)
	}

	p.observe(ctx, "ok", elapsed)
	p.logger.DebugContext(ctx, "trip completed event published",
		slog.String("topic", p.topic),
		slog.String("trip_id", event.TripID),
		slog.String("event_id", event.EventID),
	)
	return nil
}

// Close flushes and closes the writer.
func (p *Producer) Close() error {
	if c, ok := p.writer.(interface{ Close() error }); ok {
		return c.Close()
	}
	return nil
}

func (p *Producer) observe(ctx context.Context, result string, d time.Duration) {
	if p.metrics.Published != nil {
		p.metrics.Published.Add(ctx, 1, metric.WithAttributes(
			attribute.String("event_type", EventTypeTripCompleted),
			attribute.String("result", result),
		))
	}
	if p.metrics.PublishDuration != nil {
		p.metrics.PublishDuration.Record(ctx, d.Seconds(), metric.WithAttributes(
			attribute.String("messaging.destination.name", p.topic),
		))
	}
}
