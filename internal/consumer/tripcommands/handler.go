// Package tripcommands consumes CreateTripCommand messages from trip.commands.v1.
package tripcommands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	domaintrip "github.com/xotapy-main/courseGo/internal/domain/trip"
	kafkainfra "github.com/xotapy-main/courseGo/internal/infra/kafka"
	"github.com/xotapy-main/courseGo/internal/model"
	"github.com/xotapy-main/courseGo/internal/repository/command"
	uccreate "github.com/xotapy-main/courseGo/internal/usecase/trip/create"
)

const (
	resultOK        = "ok"
	resultDuplicate = "duplicate"
	resultDLQ       = "dlq"
)

// errDuplicate marks a redelivery detected inside the transaction.
var errDuplicate = errors.New("command already processed")

// Handler processes CreateTripCommand messages.
type Handler struct {
	uc       createUsecase
	inbox    inboxRepository
	txMgr    txManager
	dlq      dlqPublisher
	logger   *slog.Logger
	consumed metric.Int64Counter
}

// New creates a trip-commands handler.
func New(
	uc createUsecase,
	inbox inboxRepository,
	txMgr txManager,
	dlq dlqPublisher,
	logger *slog.Logger,
	consumed metric.Int64Counter,
) *Handler {
	return &Handler{uc: uc, inbox: inbox, txMgr: txMgr, dlq: dlq, logger: logger, consumed: consumed}
}

// Handle processes one message. Payload problems never return an error:
// such messages go to the DLQ so the partition keeps moving.
func (h *Handler) Handle(ctx context.Context, msg kafka.Message) error {
	// Continue the trace started by whoever published the message.
	ctx = otel.GetTextMapPropagator().Extract(ctx, readOnlyCarrier(msg.Headers))

	var cmd CreateTripCommand
	if err := json.Unmarshal(msg.Value, &cmd); err != nil {
		h.routeDLQ(ctx, msg, kafkainfra.DLQReasonInvalidJSON, err)
		return nil
	}
	if err := cmd.validate(); err != nil {
		h.routeDLQ(ctx, msg, kafkainfra.DLQReasonValidation, err)
		return nil
	}
	cmdID, err := uuid.Parse(cmd.CommandID)
	if err != nil {
		h.routeDLQ(ctx, msg, kafkainfra.DLQReasonValidation, fmt.Errorf("command_id: %w", err))
		return nil
	}
	userID, err := uuid.Parse(cmd.UserID)
	if err != nil {
		h.routeDLQ(ctx, msg, kafkainfra.DLQReasonValidation, fmt.Errorf("user_id: %w", err))
		return nil
	}
	driverID, err := uuid.Parse(cmd.DriverID)
	if err != nil {
		h.routeDLQ(ctx, msg, kafkainfra.DLQReasonValidation, fmt.Errorf("driver_id: %w", err))
		return nil
	}

	var created *model.Trip
	txErr := h.txMgr.Do(ctx, func(txCtx context.Context) error {
		tr, err := h.uc.Execute(txCtx, uccreate.Request{
			UserID:   userID,
			DriverID: driverID,
			StartPoint: domaintrip.Point{
				Latitude:  cmd.StartPoint.Latitude,
				Longitude: cmd.StartPoint.Longitude,
			},
			EndPoint: domaintrip.Point{
				Latitude:  cmd.EndPoint.Latitude,
				Longitude: cmd.EndPoint.Longitude,
			},
			Price: cmd.Price,
		})
		if err != nil {
			return err
		}
		// Same transaction as the trip insert: a crash between the two
		// would let a redelivery create a second trip.
		inserted, err := h.inbox.TryInsert(txCtx, command.Record{CommandID: cmdID, TripID: tr.ID})
		if err != nil {
			return err
		}
		if !inserted {
			return errDuplicate
		}
		created = tr
		return nil
	})

	switch {
	case txErr == nil:
		h.count(ctx, resultOK)
		h.logger.InfoContext(ctx, "trip created from command",
			slog.String("command_id", cmdID.String()),
			slog.String("trip_id", created.ID.String()),
		)

	case errors.Is(txErr, errDuplicate):
		// The rollback undid the trip insert; nothing was created twice.
		h.count(ctx, resultDuplicate)
		h.logger.DebugContext(ctx, "duplicate command ignored",
			slog.String("command_id", cmdID.String()),
		)

	case errors.Is(txErr, domaintrip.ErrDriverBusy):
		// Two meanings: a genuine conflict, or a redelivery whose first trip
		// is still active and therefore blocked the insert before the inbox.
		if exists, lookupErr := h.inbox.Exists(ctx, cmdID); lookupErr == nil && exists {
			h.count(ctx, resultDuplicate)
			h.logger.DebugContext(ctx, "duplicate command ignored (driver busy)",
				slog.String("command_id", cmdID.String()),
			)
			return nil
		}
		h.routeDLQ(ctx, msg, kafkainfra.DLQReasonDomain, txErr)

	default:
		reason := kafkainfra.DLQReasonInternal
		var ve *domaintrip.ValidationError
		if errors.As(txErr, &ve) {
			reason = kafkainfra.DLQReasonValidation
		}
		h.routeDLQ(ctx, msg, reason, txErr)
	}
	return nil
}

func (h *Handler) routeDLQ(ctx context.Context, msg kafka.Message, reason kafkainfra.DLQReason, err error) {
	h.count(ctx, resultDLQ)
	// The publisher logs the Error itself, exactly once.
	_ = h.dlq.Publish(ctx, kafkainfra.DeadMessage{Reason: reason, Err: err, Original: msg})
}

func (h *Handler) count(ctx context.Context, result string) {
	if h.consumed == nil {
		return
	}
	h.consumed.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
}

// readOnlyCarrier extracts propagation headers without allowing writes.
type readOnlyCarrier []kafka.Header

func (c readOnlyCarrier) Get(key string) string {
	for _, h := range c {
		if h.Key == key {
			return string(h.Value)
		}
	}
	return ""
}

func (c readOnlyCarrier) Set(string, string) {}

func (c readOnlyCarrier) Keys() []string {
	keys := make([]string, 0, len(c))
	for _, h := range c {
		keys = append(keys, h.Key)
	}
	return keys
}
