package tripcommands

import (
	"errors"
	"fmt"
	"time"
)

// CreateTripCommand is the JSON payload of trip.commands.v1.
// Unknown fields are ignored on purpose: producers may add fields later.
type CreateTripCommand struct {
	CommandID  string     `json:"command_id"`
	UserID     string     `json:"user_id"`
	DriverID   string     `json:"driver_id"`
	StartPoint coordinate `json:"start_point"`
	EndPoint   coordinate `json:"end_point"`
	Price      int64      `json:"price"`
	IssuedAt   string     `json:"issued_at"`
}

type coordinate struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// validate performs structural checks; business rules live in the domain.
func (c CreateTripCommand) validate() error {
	if c.CommandID == "" {
		return errors.New("command_id is required")
	}
	if c.UserID == "" {
		return errors.New("user_id is required")
	}
	if c.DriverID == "" {
		return errors.New("driver_id is required")
	}
	if c.IssuedAt != "" {
		if _, err := time.Parse(time.RFC3339, c.IssuedAt); err != nil {
			return fmt.Errorf("issued_at must be RFC 3339: %w", err)
		}
	}
	return nil
}
