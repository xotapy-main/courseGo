// Package trip contains domain models, invariants, and errors for trips.
// Package trip contains domain models, invariants, and errors for trips.
package trip

import (
	"errors"
	"fmt"
)

// ErrTripNotFound is returned when a trip does not exist.
var (
	// ErrTripNotFound is returned when a trip does not exist.
	ErrTripNotFound  = errors.New("trip not found")
	ErrTripCompleted = errors.New("trip already completed")
	ErrDriverBusy    = errors.New("driver already has an active trip")

// ValidationError represents a domain input validation error.
)

// ValidationError represents a domain input validation error.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	// NewValidationError creates a new ValidationError.
	return fmt.Sprintf("validation failed on field '%s': %s", e.Field, e.Message)
}

// NewValidationError creates a new ValidationError.
func NewValidationError(field, message string) error {
	return &ValidationError{Field: field, Message: message}
}
