// Package list implements the ListPositions gRPC method.
package list

import (
	"context"

	domaintrip "github.com/xotapy-main/courseGo/internal/domain/trip"
	tripv1 "github.com/xotapy-main/courseGo/internal/generated/trip/v1"
	"github.com/xotapy-main/courseGo/internal/grpc/convert"
	"github.com/xotapy-main/courseGo/internal/grpc/domainerror"
	ucposlist "github.com/xotapy-main/courseGo/internal/usecase/position/list"
)

// Handler serves the ListPositions method.
type Handler struct {
	uc usecase
}

// New creates a ListPositions handler over the shared usecase.
func New(uc usecase) *Handler {
	return &Handler{uc: uc}
}

// Handle returns recorded positions of a trip.
func (h *Handler) Handle(ctx context.Context, req *tripv1.ListPositionsRequest) (*tripv1.ListPositionsResponse, error) {
	tripID, err := convert.ParseUUID("trip_id", req.GetTripId())
	if err != nil {
		return nil, domainerror.ToStatus(err)
	}
	if ts := req.GetFrom(); ts != nil && ts.CheckValid() != nil {
		return nil, domainerror.ToStatus(domaintrip.NewValidationError("from", "must be a valid timestamp"))
	}
	if ts := req.GetTo(); ts != nil && ts.CheckValid() != nil {
		return nil, domainerror.ToStatus(domaintrip.NewValidationError("to", "must be a valid timestamp"))
	}

	positions, err := h.uc.ExecuteWithFilter(ctx, ucposlist.Request{
		TripID: tripID,
		From:   convert.TimePtrFromProto(req.GetFrom()),
		To:     convert.TimePtrFromProto(req.GetTo()),
		Limit:  int(req.GetLimit()),
	})
	if err != nil {
		return nil, domainerror.ToStatus(err)
	}
	return &tripv1.ListPositionsResponse{Positions: convert.PositionsToProto(positions)}, nil
}
