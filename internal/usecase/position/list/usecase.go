// Package list retrieves recorded positions of a trip.
package list

import (
	"context"
	"time"

	"github.com/google/uuid"

	domaintrip "github.com/xotapy-main/courseGo/internal/domain/trip"
	"github.com/xotapy-main/courseGo/internal/model"
)

// Request describes a positions query.
type Request struct {
	TripID uuid.UUID
	From   *time.Time
	To     *time.Time
	Limit  int
}

// Usecase retrieves recorded positions for a trip.
type Usecase struct {
	repo positionRepository
}

// New creates a new position list Usecase.
func New(repo positionRepository) *Usecase {
	return &Usecase{repo: repo}
}

// Execute returns the list of positions for the given trip.
func (u *Usecase) Execute(ctx context.Context, tripID uuid.UUID) ([]model.Position, error) {
	return u.repo.ListPositions(ctx, tripID)
}

// ExecuteWithFilter returns positions matching the query filter.
func (u *Usecase) ExecuteWithFilter(ctx context.Context, req Request) ([]model.Position, error) {
	if req.Limit < 0 {
		return nil, domaintrip.NewValidationError("limit", "must not be negative")
	}
	if req.From != nil && req.To != nil && req.From.After(*req.To) {
		return nil, domaintrip.NewValidationError("from", "must not be after to")
	}
	return u.repo.ListPositionsFiltered(ctx, req.TripID, model.PositionFilter{
		From:  req.From,
		To:    req.To,
		Limit: req.Limit,
	})
}
