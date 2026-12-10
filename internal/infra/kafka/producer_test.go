package kafka

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"

	"github.com/xotapy-main/courseGo/internal/model"
)

type fakeWriter struct{ msgs []kafka.Message }

func (f *fakeWriter) WriteMessages(_ context.Context, msgs ...kafka.Message) error {
	f.msgs = append(f.msgs, msgs...)
	return nil
}

func TestPublishTripCompleted_KeyHeadersBody(t *testing.T) {
	now := time.Date(2026, 8, 24, 12, 18, 0, 0, time.UTC)
	started := now.Add(-18 * time.Minute)
	tr := &model.Trip{
		ID: uuid.New(), UserID: uuid.New(), DriverID: uuid.New(),
		Price: 1450, StartedAt: started, FinishedAt: &now,
	}

	fw := &fakeWriter{}
	p := &Producer{
		writer: fw, topic: "trip.events.v1", logger: slog.New(slog.NewJSONHandler(io.Discard, nil)),
		now: func() time.Time { return now },
	}

	require.NoError(t, p.PublishTripCompleted(context.Background(), tr))
	require.Len(t, fw.msgs, 1)
	msg := fw.msgs[0]

	assert.Equal(t, tr.ID.String(), string(msg.Key)) // ключ = trip_id
	hdr := map[string]string{}
	for _, h := range msg.Headers {
		hdr[h.Key] = string(h.Value)
	}
	assert.Equal(t, "trip.completed", hdr["event_type"])
	assert.NotEmpty(t, hdr["event_id"])
	assert.Equal(t, "application/json", hdr["content-type"])

	var ev TripCompletedEvent
	require.NoError(t, json.Unmarshal(msg.Value, &ev))
	assert.Equal(t, hdr["event_id"], ev.EventID) // event_id в заголовке и теле — один
	assert.Equal(t, int64(1450), ev.Price)
	assert.Equal(t, "trip.completed", ev.EventType)
}

func TestPublishTripCompleted_ErrorNotPanic(t *testing.T) {
	p := &Producer{
		writer: errWriter{}, topic: "t", logger: slog.New(slog.NewJSONHandler(io.Discard, nil)),
		tracer: otel.Tracer("test"),
		now:    time.Now,
	}
	now := time.Now()
	_, err := uuid.Parse("x")
	_ = err
	tr := &model.Trip{ID: uuid.New(), FinishedAt: &now}
	assert.Error(t, p.PublishTripCompleted(context.Background(), tr))
}

type errWriter struct{}

func (errWriter) WriteMessages(context.Context, ...kafka.Message) error {
	return context.DeadlineExceeded
}
