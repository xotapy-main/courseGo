// Package watch provides a subscription hub for trip position updates.
package watch

import (
	"context"

	"github.com/google/uuid"

	"github.com/xotapy-main/courseGo/internal/model"
)

type tripRepository interface {
	GetByID(ctx context.Context, id uuid.UUID) (*model.Trip, error)
}
