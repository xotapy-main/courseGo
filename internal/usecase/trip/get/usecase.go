package get

import (
	"context"

	"github.com/google/uuid"

	"github.com/xotapy-main/courseGo/internal/model"
)

// Usecase retrieves a trip by ID.
// Usecase retrieves a trip by ID.
type Usecase struct {
	tripRepo tripRepository
}

// New creates a new trip retrieval Usecase.

// New creates a new trip retrieval Usecase.
func New(tripRepo tripRepository) *Usecase {
	return &Usecase{tripRepo: tripRepo}
	// Execute fetches a trip by ID.
}

// Execute fetches a trip by ID.
func (u *Usecase) Execute(ctx context.Context, id uuid.UUID) (*model.Trip, error) {
	return u.tripRepo.GetByID(ctx, id)
}
