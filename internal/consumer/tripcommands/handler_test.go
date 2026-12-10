package tripcommands_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/xotapy-main/courseGo/internal/consumer/tripcommands"
	"github.com/xotapy-main/courseGo/internal/domain/trip"
	kafkainfra "github.com/xotapy-main/courseGo/internal/infra/kafka"
	"github.com/xotapy-main/courseGo/internal/model"
	"github.com/xotapy-main/courseGo/internal/repository/command"
)

type fakeTx struct{}

func (fakeTx) Do(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }
func discardLogger() *slog.Logger                                           { return slog.New(slog.NewJSONHandler(io.Discard, nil)) }

func validCmd(t *testing.T) ([]byte, uuid.UUID) {
	t.Helper()
	id := uuid.New()
	body, err := json.Marshal(map[string]any{
		"command_id": id.String(), "user_id": uuid.NewString(), "driver_id": uuid.NewString(),
		"start_point": map[string]float64{"latitude": 59.9, "longitude": 30.3},
		"end_point":   map[string]float64{"latitude": 59.8, "longitude": 30.4},
		"price":       1450, "issued_at": "2026-08-24T12:00:00Z",
	})
	require.NoError(t, err)
	return body, id
}

func TestHandle_Valid(t *testing.T) {
	ctrl := gomock.NewController(t)
	uc, inbox, dlq := NewMockcreateUsecase(ctrl), NewMockinboxRepository(ctrl), NewMockdlqPublisher(ctrl)
	h := tripcommands.New(uc, inbox, &fakeTx{}, dlq, discardLogger(), nil)
	body, id := validCmd(t)
	tr := &model.Trip{ID: uuid.New()}
	uc.EXPECT().Execute(gomock.Any(), gomock.Any()).Return(tr, nil)
	inbox.EXPECT().TryInsert(gomock.Any(), command.Record{CommandID: id, TripID: tr.ID}).Return(true, nil)
	require.NoError(t, h.Handle(context.Background(), kafka.Message{Value: body, Topic: "trip.commands.v1"}))
}

func TestHandle_DuplicateNoSecondTrip(t *testing.T) {
	ctrl := gomock.NewController(t)
	uc, inbox, dlq := NewMockcreateUsecase(ctrl), NewMockinboxRepository(ctrl), NewMockdlqPublisher(ctrl)
	h := tripcommands.New(uc, inbox, &fakeTx{}, dlq, discardLogger(), nil)
	body, _ := validCmd(t)
	uc.EXPECT().Execute(gomock.Any(), gomock.Any()).Return(&model.Trip{ID: uuid.New()}, nil)
	inbox.EXPECT().TryInsert(gomock.Any(), gomock.Any()).Return(false, nil) // не вставилась = повтор
	dlq.EXPECT().Publish(gomock.Any(), gomock.Any()).Times(0)
	require.NoError(t, h.Handle(context.Background(), kafka.Message{Value: body}))
}

func TestHandle_BrokenJSONGoesToDLQ(t *testing.T) {
	ctrl := gomock.NewController(t)
	uc, inbox, dlq := NewMockcreateUsecase(ctrl), NewMockinboxRepository(ctrl), NewMockdlqPublisher(ctrl)
	h := tripcommands.New(uc, inbox, &fakeTx{}, dlq, discardLogger(), nil)
	uc.EXPECT().Execute(gomock.Any(), gomock.Any()).Times(0)
	dlq.EXPECT().Publish(gomock.Any(), gomock.Cond(func(m kafkainfra.DeadMessage) bool {
		return m.Reason == kafkainfra.DLQReasonInvalidJSON
	}))
	require.NoError(t, h.Handle(context.Background(), kafka.Message{Value: []byte("{not json")}))
}

func TestHandle_DriverBusyKnownCommandIsDuplicate(t *testing.T) {
	ctrl := gomock.NewController(t)
	uc, inbox, dlq := NewMockcreateUsecase(ctrl), NewMockinboxRepository(ctrl), NewMockdlqPublisher(ctrl)
	h := tripcommands.New(uc, inbox, &fakeTx{}, dlq, discardLogger(), nil)
	body, id := validCmd(t)
	uc.EXPECT().Execute(gomock.Any(), gomock.Any()).Return(nil, trip.ErrDriverBusy)
	inbox.EXPECT().Exists(gomock.Any(), id).Return(true, nil) // это повтор, не конфликт
	dlq.EXPECT().Publish(gomock.Any(), gomock.Any()).Times(0)
	require.NoError(t, h.Handle(context.Background(), kafka.Message{Value: body}))
}
