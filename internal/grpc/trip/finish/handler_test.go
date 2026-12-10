package finish_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/xotapy-main/courseGo/internal/domain/trip"
	tripv1 "github.com/xotapy-main/courseGo/internal/generated/trip/v1"
	"github.com/xotapy-main/courseGo/internal/grpc/trip/finish"
	"github.com/xotapy-main/courseGo/internal/model"
)

func finishedTrip(id uuid.UUID) *model.Trip {
	now := time.Now().UTC()
	return &model.Trip{
		ID: id, UserID: uuid.New(), DriverID: uuid.New(),
		Status: model.StatusCompleted, StartedAt: now, Price: 100, FinishedAt: &now,
	}
}

func TestHandle_OK(t *testing.T) {
	ctrl := gomock.NewController(t)
	uc := NewMockusecase(ctrl)
	id := uuid.New()
	uc.EXPECT().Execute(gomock.Any(), id).Return(finishedTrip(id), nil)

	h := finish.New(uc)
	resp, err := h.Handle(context.Background(), &tripv1.FinishTripRequest{TripId: id.String()})
	require.NoError(t, err)
	assert.Equal(t, id.String(), resp.GetId())
}

func TestHandle_ErrorCodes(t *testing.T) {
	cases := []struct {
		name string
		err  error
		code codes.Code
	}{
		{"not found", trip.ErrTripNotFound, codes.NotFound},
		{"completed", trip.ErrTripCompleted, codes.FailedPrecondition},
		{"internal", errors.New("db down"), codes.Internal},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			uc := NewMockusecase(ctrl)
			uc.EXPECT().Execute(gomock.Any(), gomock.Any()).Return(nil, c.err)
			_, err := finish.New(uc).Handle(context.Background(), &tripv1.FinishTripRequest{TripId: uuid.NewString()})
			assert.Equal(t, c.code, status.Code(err))
		})
	}
}

func TestHandle_BadUUID_NoUsecaseCall(t *testing.T) {
	ctrl := gomock.NewController(t)
	uc := NewMockusecase(ctrl) // EXPECT не ставим: вызова быть не должно
	_, err := finish.New(uc).Handle(context.Background(), &tripv1.FinishTripRequest{TripId: "bad"})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}
