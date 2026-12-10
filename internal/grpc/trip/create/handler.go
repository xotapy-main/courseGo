package create

import (
	"context"

	tripv1 "github.com/xotapy-main/courseGo/internal/generated/trip/v1"
	"github.com/xotapy-main/courseGo/internal/grpc/convert"
	"github.com/xotapy-main/courseGo/internal/grpc/domainerror"
	uc "github.com/xotapy-main/courseGo/internal/usecase/trip/create"
)

// Handler implements CreateTrip.
type Handler struct {
	uc usecase
}

// New creates the handler.
func New(uc usecase) *Handler { return &Handler{uc: uc} }

// Handle is the unary method body.
func (h *Handler) Handle(ctx context.Context, req *tripv1.CreateTripRequest) (*tripv1.Trip, error) {
	userID, err := convert.ParseUUID("user_id", req.GetUserId())
	if err != nil {
		return nil, domainerror.ToStatus(err)
	}
	driverID, err := convert.ParseUUID("driver_id", req.GetDriverId())
	if err != nil {
		return nil, domainerror.ToStatus(err)
	}

	trip, err := h.uc.Execute(ctx, uc.Request{
		UserID:     userID,
		DriverID:   driverID,
		StartPoint: convert.PointFromProto(req.GetStartPoint()),
		EndPoint:   convert.PointFromProto(req.GetEndPoint()),
		Price:      req.GetPrice(),
	})
	if err != nil {
		return nil, domainerror.ToStatus(err)
	}
	return convert.TripToProto(trip), nil
}
