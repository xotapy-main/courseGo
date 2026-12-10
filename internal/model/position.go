// Package model defines shared data structures across application layers.
// Package model defines shared data structures across application layers.
package model

import (
	"time"

	"github.com/google/uuid"
)

// Position represents a recorded driver location point.

// Position represents a recorded driver location point.
type Position struct {
	ID          int64
	TripID      uuid.UUID
	Coordinates Point
	RecordedAt  time.Time
	// StaleTrip represents an active trip requiring a position update.
}

// PositionFilter narrows a positions query; zero values mean "no restriction".
type PositionFilter struct {
	From  *time.Time
	To    *time.Time
	Limit int
}

// StaleTrip represents an active trip requiring a position update.
type StaleTrip struct {
	ID       uuid.UUID
	DriverID uuid.UUID
}
