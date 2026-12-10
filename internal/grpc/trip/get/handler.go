// Package get implements the GetTrip gRPC method.
package get

import (
	"context"

	tripv1 "github.com/xotapy-main/courseGo/internal/generated/trip/v1"
	"github.com/xotapy-main/courseGo/internal/grpc/convert"
	"github.com/xotapy-main/courseGo/internal/grpc/domainerror"
)

// Handler serves the GetTrip method.
type Handler struct {
	uc usecase
}

// New creates a GetTrip handler over the shared usecase.
func New(uc usecase) *Handler {
	return &Handler{uc: uc}
}

// Handle returns a trip by its identifier.
func (h *Handler) Handle(ctx context.Context, req *tripv1.GetTripRequest) (*tripv1.Trip, error) {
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
