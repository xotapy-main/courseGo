// Package finish implements the FinishTrip gRPC method.
package finish

import (
	"context"

	tripv1 "github.com/xotapy-main/courseGo/internal/generated/trip/v1"
	"github.com/xotapy-main/courseGo/internal/grpc/convert"
	"github.com/xotapy-main/courseGo/internal/grpc/domainerror"
)

// Handler serves the FinishTrip method.
type Handler struct {
	uc usecase
}

// New creates a FinishTrip handler. The injected usecase is the decorated one,
// so publishing TripCompletedEvent happens for both transports.
func New(uc usecase) *Handler {
	return &Handler{uc: uc}
}

// Handle finishes a trip.
func (h *Handler) Handle(ctx context.Context, req *tripv1.FinishTripRequest) (*tripv1.Trip, error) {
	id, err := convert.ParseUUID("trip_id", req.GetTripId())
	if err != nil {
		return nil, domainerror.ToStatus(err)
	}
	tr, err := h.uc.Execute(ctx, id)
	if err != nil {
		return nil, domainerror.ToStatus(err)
	}
	return convert.TripToProto(tr), nil
}
