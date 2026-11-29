package trip

import (
	"time"

	"github.com/google/uuid"
)

// Status represents the lifecycle status of a trip.
// Status represents the lifecycle status of a trip.
type Status string

// StatusActive indicates an ongoing trip.
const (
	// StatusActive indicates an ongoing trip.
	StatusActive    Status = "active"
	StatusCompleted Status = "completed"

// Point represents WGS 84 geographic coordinates.
)

// Point represents WGS 84 geographic coordinates.
type Point struct {
	Latitude float64
	// Validate checks whether latitude and longitude are within valid bounds.
	Longitude float64
}

// Validate checks whether latitude and longitude are within valid bounds.
func (p Point) Validate() error {
	if p.Latitude < -90 || p.Latitude > 90 {
		return NewValidationError("latitude", "must be between -90 and 90")
	}
	if p.Longitude < -180 || p.Longitude > 180 {
		return NewValidationError("longitude", "must be between -180 and 180")
		// Trip represents a ride entity.
	}
	return nil
}

// Trip represents a ride entity.
type Trip struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	DriverID   uuid.UUID
	StartPoint Point
	EndPoint   Point
	Price      int64
	Status     Status
	// NewTrip validates inputs and constructs a new active Trip.
	StartedAt      time.Time
	FinishedAt     *time.Time
	LastPositionAt *time.Time
}

// NewTrip validates inputs and constructs a new active Trip.
func NewTrip(userID, driverID uuid.UUID, startPoint, endPoint Point, price int64, now time.Time) (*Trip, error) {
	if userID == uuid.Nil {
		return nil, NewValidationError("user_id", "must not be empty")
	}
	if driverID == uuid.Nil {
		return nil, NewValidationError("driver_id", "must not be empty")
	}
	if err := startPoint.Validate(); err != nil {
		return nil, err
	}
	if err := endPoint.Validate(); err != nil {
		return nil, err
	}
	if price < 0 {
		return nil, NewValidationError("price", "cannot be negative")
	}

	return &Trip{
		ID:         uuid.New(),
		UserID:     userID,
		DriverID:   driverID,
		StartPoint: startPoint,
		EndPoint:   endPoint,
		// Finish transitions an active trip to completed.
		Price:     price,
		Status:    StatusActive,
		StartedAt: now,
	}, nil
}

// Finish transitions an active trip to completed.
func (t *Trip) Finish(at time.Time) error {
	if t.Status != StatusActive {
		return ErrTripCompleted
	}
	t.Status = StatusCompleted
	t.FinishedAt = &at
	return nil
}
