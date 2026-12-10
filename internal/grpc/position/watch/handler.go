package watch

import (
	tripv1 "github.com/xotapy-main/courseGo/internal/generated/trip/v1"
	"github.com/xotapy-main/courseGo/internal/grpc/convert"
	"github.com/xotapy-main/courseGo/internal/grpc/domainerror"
)

// Handler serves WatchTripPositions.
type Handler struct {
	repo tripRepository
	hub  *Hub
}

// NewHandler creates a WatchTripPositions handler.
func NewHandler(repo tripRepository, hub *Hub) *Handler {
	return &Handler{repo: repo, hub: hub}
}

// Handle streams positions until finish, client disconnect or shutdown.
// No goroutine per subscriber: the stream goroutine is the only one,
// so goleak stays clean when a client drops.
func (h *Handler) Handle(req *tripv1.WatchTripPositionsRequest, stream tripv1.TripService_WatchTripPositionsServer) error {
	tripID, err := convert.ParseUUID("trip_id", req.GetTripId())
	if err != nil {
		return domainerror.ToStatus(err)
	}
	if _, err := h.repo.GetByID(stream.Context(), tripID); err != nil {
		return domainerror.ToStatus(err)
	}

	subID, ch := h.hub.Subscribe(tripID)
	defer h.hub.Unsubscribe(tripID, subID)
	finishCh := h.hub.TripClosed(tripID)

	for {
		select {
		case pos, ok := <-ch:
			if !ok {
				return nil
			}
			if err := stream.Send(convert.PositionToProto(pos)); err != nil {
				return err
			}
		case <-finishCh:
			return nil
		case <-stream.Context().Done():
			return stream.Context().Err()
		}
	}
}
