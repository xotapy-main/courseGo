package watch_test

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"

	"github.com/xotapy-main/courseGo/internal/grpc/position/watch"
	"github.com/xotapy-main/courseGo/internal/model"
)

func TestMain(m *testing.M) { goleak.VerifyTestMain(m) }

func pos() *model.Position {
	return &model.Position{ID: 1, TripID: uuid.New(), RecordedAt: time.Now()}
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}

func TestHub_MultipleSubscribersAllReceive(t *testing.T) {
	hub := watch.NewHub(discardLogger())
	tripID := uuid.New()
	_, a := hub.Subscribe(tripID)
	_, b := hub.Subscribe(tripID)
	p := pos()
	hub.Notify(tripID, p)

	select {
	case got := <-a:
		assert.Equal(t, p, got)
	case <-time.After(time.Second):
		t.Fatal("subscriber a did not receive position")
	}

	select {
	case got := <-b:
		assert.Equal(t, p, got)
	case <-time.After(time.Second):
		t.Fatal("subscriber b did not receive position")
	}
}

func TestHub_FinishClosesAllStreams(t *testing.T) {
	hub := watch.NewHub(discardLogger())
	tripID := uuid.New()
	_, ch := hub.Subscribe(tripID)
	closed := hub.TripClosed(tripID)
	hub.CloseTrip(tripID)

	select {
	case _, ok := <-ch:
		assert.False(t, ok, "subscriber channel must close")
	case <-time.After(time.Second):
		t.Fatal("channel not closed on finish")
	}

	select {
	case <-closed:
	default:
		t.Fatal("TripClosed must be closed after finish")
	}
}

func TestHub_SlowSubscriberDroppedOthersKeepWorking(t *testing.T) {
	hub := watch.NewHub(discardLogger())
	tripID := uuid.New()
	hub.Subscribe(tripID) // медленный — не читаем
	_, fast := hub.Subscribe(tripID)

	for i := 0; i < 40; i++ { // буфер 32 → переполнится
		hub.Notify(tripID, pos())
	}

	// Проверяем, что fast продолжает получать
	require.Eventually(t, func() bool {
		select {
		case <-fast:
			return true
		default:
			return false
		}
	}, time.Second, 10*time.Millisecond, "fast subscriber must keep receiving")
}
