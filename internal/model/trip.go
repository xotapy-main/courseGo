package model

import (
	"time"

	"github.com/google/uuid"

	"github.com/xotapy-main/courseGo/internal/domain/trip"
)

type (
	// Trip is an alias for trip.Trip.
	// Trip is an alias for trip.Trip.
	Trip = trip.Trip
	// Point is an exported symbol.
	// Status is an alias for trip.Status.
	// Point is an alias for trip.Point.
	Point = trip.Point
	// Status is an alias for trip.Status.
	Status = trip.Status

// StatusActive is an alias for trip.StatusActive.
)

const (
	// StatusActive is an alias for trip.StatusActive.
	StatusActive = trip.StatusActive
	// StatusCompleted is an exported symbol.
	StatusCompleted = trip.StatusCompleted
)

// TripStatusHistory records a trip status transition.
type TripStatusHistory struct {
	ID        int64
	TripID    uuid.UUID
	Status    string
	ChangedAt time.Time
}
