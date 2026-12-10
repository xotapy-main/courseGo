package convert

import (
	"google.golang.org/protobuf/types/known/timestamppb"

	tripv1 "github.com/xotapy-main/courseGo/internal/generated/trip/v1"
	"github.com/xotapy-main/courseGo/internal/model"
)

// PositionToProto converts a domain position to a protobuf message.
func PositionToProto(p *model.Position) *tripv1.Position {
	if p == nil {
		return nil
	}
	return &tripv1.Position{
		Id:          p.ID,
		TripId:      p.TripID.String(),
		Coordinates: PointToProto(p.Coordinates),
		RecordedAt:  timestamppb.New(p.RecordedAt),
	}
}

// PositionFromProto converts a protobuf position back to a domain position.
func PositionFromProto(m *tripv1.Position) (*model.Position, error) {
	if m == nil {
		return nil, nil
	}
	tripID, err := parseUUID("trip_id", m.TripId)
	if err != nil {
		return nil, err
	}
	return &model.Position{
		ID:          m.Id,
		TripID:      tripID,
		Coordinates: PointFromProto(m.Coordinates),
		RecordedAt:  TimeFromProto(m.RecordedAt),
	}, nil
}

// PositionsToProto converts a slice of positions, preserving order.
func PositionsToProto(list []model.Position) []*tripv1.Position {
	out := make([]*tripv1.Position, 0, len(list))
	for i := range list {
		out = append(out, PositionToProto(&list[i]))
	}
	return out
}
