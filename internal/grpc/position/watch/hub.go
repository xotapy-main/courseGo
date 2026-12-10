package watch

import (
	"log/slog"
	"sync"

	"github.com/google/uuid"

	"github.com/xotapy-main/courseGo/internal/model"
)

const subscriberBuffer = 32

// Hub distributes position updates to subscribers of a specific trip.
type Hub struct {
	mu    sync.RWMutex
	subs  map[uuid.UUID]map[string]chan *model.Position
	close map[uuid.UUID]chan struct{}
	log   *slog.Logger
}

// NewHub creates an empty hub.
func NewHub(logger *slog.Logger) *Hub {
	return &Hub{
		subs:  make(map[uuid.UUID]map[string]chan *model.Position),
		close: make(map[uuid.UUID]chan struct{}),
		log:   logger,
	}
}

// Subscribe registers a subscriber for a trip and returns a channel that will
// receive position updates. The caller must call Unsubscribe when done.
func (h *Hub) Subscribe(tripID uuid.UUID) (string, <-chan *model.Position) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if _, ok := h.subs[tripID]; !ok {
		h.subs[tripID] = make(map[string]chan *model.Position)
		h.close[tripID] = make(chan struct{})
	}

	subID := uuid.NewString()
	ch := make(chan *model.Position, subscriberBuffer)
	h.subs[tripID][subID] = ch

	h.log.Debug("subscriber added",
		slog.String("trip_id", tripID.String()),
		slog.String("sub_id", subID),
		slog.Int("total", len(h.subs[tripID])),
	)
	return subID, ch
}

// Unsubscribe removes a subscriber. Safe to call multiple times.
func (h *Hub) Unsubscribe(tripID uuid.UUID, subID string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	subs, ok := h.subs[tripID]
	if !ok {
		return
	}
	ch, ok := subs[subID]
	if !ok {
		return
	}
	delete(subs, subID)
	close(ch)

	if len(subs) == 0 {
		delete(h.subs, tripID)
		if closeCh, ok := h.close[tripID]; ok {
			close(closeCh)
			delete(h.close, tripID)
		}
	}

	h.log.Debug("subscriber removed",
		slog.String("trip_id", tripID.String()),
		slog.String("sub_id", subID),
		slog.Int("remaining", len(subs)),
	)
}

// Notify sends a position update to all subscribers of a trip.
// Slow subscribers are dropped (channel closed) to prevent memory leaks.
func (h *Hub) Notify(tripID uuid.UUID, pos *model.Position) {
	h.mu.RLock()
	subs, ok := h.subs[tripID]
	h.mu.RUnlock()

	if !ok {
		return
	}

	var toRemove []string
	for subID, ch := range subs {
		select {
		case ch <- pos:
		default:
			// Buffer full: subscriber is too slow, drop it.
			toRemove = append(toRemove, subID)
		}
	}

	if len(toRemove) > 0 {
		h.mu.Lock()
		for _, subID := range toRemove {
			if ch, ok := subs[subID]; ok {
				close(ch)
				delete(subs, subID)
				h.log.Warn("slow subscriber dropped",
					slog.String("trip_id", tripID.String()),
					slog.String("sub_id", subID),
				)
			}
		}
		if len(subs) == 0 {
			delete(h.subs, tripID)
			if closeCh, ok := h.close[tripID]; ok {
				close(closeCh)
				delete(h.close, tripID)
			}
		}
		h.mu.Unlock()
	}
}

// CloseTrip closes all subscribers for a trip (called on finish).
func (h *Hub) CloseTrip(tripID uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()

	subs, ok := h.subs[tripID]
	if !ok {
		return
	}

	for subID, ch := range subs {
		close(ch)
		delete(subs, subID)
		h.log.Debug("subscriber closed (trip finished)",
			slog.String("trip_id", tripID.String()),
			slog.String("sub_id", subID),
		)
	}

	delete(h.subs, tripID)
	if closeCh, ok := h.close[tripID]; ok {
		close(closeCh)
		delete(h.close, tripID)
	}

	h.log.Info("trip hub closed", slog.String("trip_id", tripID.String()))
}

// Shutdown closes all subscribers (called on service shutdown).
func (h *Hub) Shutdown() {
	h.mu.Lock()
	defer h.mu.Unlock()

	for tripID, subs := range h.subs {
		for subID, ch := range subs {
			close(ch)
			delete(subs, subID)
		}
		delete(h.subs, tripID)
		if closeCh, ok := h.close[tripID]; ok {
			close(closeCh)
			delete(h.close, tripID)
		}
	}

	h.log.Info("hub shutdown complete")
}

// TripClosed returns a channel that is closed when the trip is finished.
func (h *Hub) TripClosed(tripID uuid.UUID) <-chan struct{} {
	h.mu.RLock()
	defer h.mu.RUnlock()

	if ch, ok := h.close[tripID]; ok {
		return ch
	}
	// Trip not tracked: return a closed channel.
	ch := make(chan struct{})
	close(ch)
	return ch
}
