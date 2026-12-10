package convert

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	tripv1 "github.com/xotapy-main/courseGo/internal/generated/trip/v1"
	"github.com/xotapy-main/courseGo/internal/model"
)

func TestTimeToProto_NilStaysNil(t *testing.T) {
	assert.Nil(t, TimeToProto(nil))
	assert.Nil(t, TimePtrFromProto(nil))
	assert.True(t, TimeFromProto(nil).IsZero())
}

func TestTripRoundTrip(t *testing.T) {
	started := time.Date(2026, 8, 24, 12, 0, 0, 0, time.UTC)
	finished := started.Add(18 * time.Minute)
	src := &model.Trip{
		ID: uuid.New(), UserID: uuid.New(), DriverID: uuid.New(),
		StartPoint: model.Point{Latitude: 59.9398, Longitude: 30.3146},
		EndPoint:   model.Point{Latitude: 59.9290, Longitude: 30.3626},
		Price:      1450, Status: model.StatusCompleted,
		StartedAt: started, FinishedAt: &finished,
	}
	back, err := TripFromProto(TripToProto(src))
	require.NoError(t, err)
	assert.Equal(t, src.ID, back.ID)
	assert.Equal(t, src.Price, back.Price)
	assert.Equal(t, model.StatusCompleted, back.Status)
	require.NotNil(t, back.FinishedAt)
	assert.True(t, src.FinishedAt.Equal(*back.FinishedAt))
}

func TestTripActiveHasNoFinishedAt(t *testing.T) {
	m := TripToProto(&model.Trip{ID: uuid.New(), Status: model.StatusActive, StartedAt: time.Now()})
	assert.Nil(t, m.FinishedAt)
	assert.Nil(t, m.LastPositionAt)
}

func TestStatusUnknownIsUnspecified(t *testing.T) {
	assert.Equal(t, tripv1.TripStatus_TRIP_STATUS_UNSPECIFIED, StatusToProto("garbage"))
	assert.Equal(t, model.Status(""), StatusFromProto(tripv1.TripStatus_TRIP_STATUS_UNSPECIFIED))
}

func TestParseUUIDInvalid(t *testing.T) {
	_, err := ParseUUID("trip_id", "not-a-uuid")
	require.Error(t, err)
}

func TestPositionToProtoNilTimeBecomesZero(t *testing.T) {
	m, err := PositionFromProto(&tripv1.Position{TripId: uuid.NewString()})
	require.NoError(t, err)
	assert.True(t, m.RecordedAt.IsZero())
}
