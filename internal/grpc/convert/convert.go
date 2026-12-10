// Package convert translates between protobuf messages and domain models.
package convert

import (
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/xotapy-main/courseGo/internal/domain/trip"
	tripv1 "github.com/xotapy-main/courseGo/internal/generated/trip/v1"
	"github.com/xotapy-main/courseGo/internal/model"
)

// TimeToProto converts an optional time to a protobuf Timestamp; nil stays nil.
func TimeToProto(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(*t)
}

// TimePtrFromProto converts a protobuf Timestamp to an optional time; nil stays nil.
func TimePtrFromProto(ts *timestamppb.Timestamp) *time.Time {
	if ts == nil {
		return nil
	}
	t := ts.AsTime()
	return &t
}

// TimeFromProto converts a protobuf Timestamp to a time value; nil yields the zero time.
func TimeFromProto(ts *timestamppb.Timestamp) time.Time {
	if ts == nil {
		return time.Time{}
	}
	return ts.AsTime()
}

// StatusToProto maps a domain status to the protobuf enum.
func StatusToProto(s model.Status) tripv1.TripStatus {
	switch s {
	case model.StatusActive:
		return tripv1.TripStatus_TRIP_STATUS_ACTIVE
	case model.StatusCompleted:
		return tripv1.TripStatus_TRIP_STATUS_COMPLETED
	default:
		return tripv1.TripStatus_TRIP_STATUS_UNSPECIFIED
	}
}

// StatusFromProto maps the protobuf enum back to a domain status.
func StatusFromProto(s tripv1.TripStatus) model.Status {
	switch s {
	case tripv1.TripStatus_TRIP_STATUS_ACTIVE:
		return model.StatusActive
	case tripv1.TripStatus_TRIP_STATUS_COMPLETED:
		return model.StatusCompleted
	default:
		return ""
	}
}

// PointToProto converts domain coordinates to a protobuf message.
func PointToProto(p model.Point) *tripv1.Coordinates {
	return &tripv1.Coordinates{Latitude: p.Latitude, Longitude: p.Longitude}
}

// PointFromProto converts protobuf coordinates to a domain point; nil yields the zero point.
func PointFromProto(c *tripv1.Coordinates) model.Point {
	if c == nil {
		return model.Point{}
	}
	return model.Point{Latitude: c.Latitude, Longitude: c.Longitude}
}

// TripToProto converts a domain trip to a protobuf message.
func TripToProto(t *model.Trip) *tripv1.Trip {
	if t == nil {
		return nil
	}
	return &tripv1.Trip{
		Id:             t.ID.String(),
		UserId:         t.UserID.String(),
		DriverId:       t.DriverID.String(),
		StartPoint:     PointToProto(t.StartPoint),
		EndPoint:       PointToProto(t.EndPoint),
		Price:          t.Price,
		Status:         StatusToProto(t.Status),
		StartedAt:      timestamppb.New(t.StartedAt),
		FinishedAt:     TimeToProto(t.FinishedAt),
		LastPositionAt: TimeToProto(t.LastPositionAt),
	}
}

// TripFromProto converts a protobuf message back to a domain trip.
func TripFromProto(m *tripv1.Trip) (*model.Trip, error) {
	if m == nil {
		return nil, nil
	}
	id, err := parseUUID("id", m.Id)
	if err != nil {
		return nil, err
	}
	userID, err := parseUUID("user_id", m.UserId)
	if err != nil {
		return nil, err
	}
	driverID, err := parseUUID("driver_id", m.DriverId)
	if err != nil {
		return nil, err
	}
	return &model.Trip{
		ID:             id,
		UserID:         userID,
		DriverID:       driverID,
		StartPoint:     PointFromProto(m.StartPoint),
		EndPoint:       PointFromProto(m.EndPoint),
		Price:          m.Price,
		Status:         StatusFromProto(m.Status),
		StartedAt:      TimeFromProto(m.StartedAt),
		FinishedAt:     TimePtrFromProto(m.FinishedAt),
		LastPositionAt: TimePtrFromProto(m.LastPositionAt),
	}, nil
}

// ParseUUID parses a required UUID field and reports a domain validation error.
func ParseUUID(field, value string) (uuid.UUID, error) {
	return parseUUID(field, value)
}

func parseUUID(field, value string) (uuid.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return uuid.Nil, trip.NewValidationError(field, "must be a valid UUID")
	}
	return id, nil
}
