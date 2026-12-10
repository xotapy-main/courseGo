// Package create implements the AddPosition gRPC method.
package create

import (
	"context"

	domaintrip "github.com/xotapy-main/courseGo/internal/domain/trip"
	tripv1 "github.com/xotapy-main/courseGo/internal/generated/trip/v1"
	"github.com/xotapy-main/courseGo/internal/grpc/convert"
	"github.com/xotapy-main/courseGo/internal/grpc/domainerror"
	ucposcreate "github.com/xotapy-main/courseGo/internal/usecase/position/create"
)

// Handler serves the AddPosition method.
type Handler struct {
	uc usecase
}

// New creates an AddPosition handler over the shared usecase.
func New(uc usecase) *Handler {
	return &Handler{uc: uc}
}

// Handle records a position. A missing recorded_at becomes the zero time and is
// rejected by the domain validator, so validation is not duplicated here.
func (h *Handler) Handle(ctx context.Context, req *tripv1.AddPositionRequest) (*tripv1.Position, error) {
	tripID, err := convert.ParseUUID("trip_id", req.GetTripId())
	if err != nil {
		return nil, domainerror.ToStatus(err)
	}
	if ts := req.GetRecordedAt(); ts != nil && ts.CheckValid() != nil {
		return nil, domainerror.ToStatus(
			domaintrip.NewValidationError("recorded_at", "must be a valid timestamp"),
		)
	}

	pos, err := h.uc.Execute(ctx, ucposcreate.Request{
		TripID:      tripID,
		Coordinates: convert.PointFromProto(req.GetCoordinates()),
		RecordedAt:  convert.TimeFromProto(req.GetRecordedAt()),
	})
	if err != nil {
		return nil, domainerror.ToStatus(err)
	}
	return convert.PositionToProto(pos), nil
}
