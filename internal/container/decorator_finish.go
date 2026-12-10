package container

import (
	"context"
	"time"

	"github.com/google/uuid"

	grpcwatch "github.com/xotapy-main/courseGo/internal/grpc/position/watch"
	"github.com/xotapy-main/courseGo/internal/model"
)

type finishUsecase interface {
	Execute(ctx context.Context, id uuid.UUID) (*model.Trip, error)
}

type tripEventPublisher interface {
	PublishTripCompleted(ctx context.Context, tr *model.Trip) error
}

// finishWithEvents publishes TripCompletedEvent and closes the watch hub
// after a successful finish. Neither failure rolls the finished trip back.
type finishWithEvents struct {
	uc      finishUsecase
	pub     tripEventPublisher
	hub     *grpcwatch.Hub
	timeout time.Duration
}

func (d *finishWithEvents) Execute(ctx context.Context, id uuid.UUID) (*model.Trip, error) {
	tr, err := d.uc.Execute(ctx, id)
	if err != nil {
		return nil, err
	}

	pubCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), d.timeout)
	defer cancel()
	// The producer logs Error and counts the metric itself.
	_ = d.pub.PublishTripCompleted(pubCtx, tr)

	d.hub.CloseTrip(id)
	return tr, nil
}
