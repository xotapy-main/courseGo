package list

import (
	"context"

	"github.com/google/uuid"

	"github.com/xotapy-main/courseGo/internal/model"
)

// Usecase retrieves recorded positions for a trip.
// Usecase retrieves recorded positions for a trip.
type Usecase struct {
	repo positionRepository
}

// New creates a new position list Usecase.

// New creates a new position list Usecase.
func New(repo positionRepository) *Usecase {
	return &Usecase{repo: repo}
	// Execute returns the list of positions for the given trip.
}

// Execute returns the list of positions for the given trip.
func (u *Usecase) Execute(ctx context.Context, tripID uuid.UUID) ([]model.Position, error) {
	return u.repo.ListPositions(ctx, tripID)
}
