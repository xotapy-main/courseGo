package container

import (
	"context"

	grpcwatch "github.com/xotapy-main/courseGo/internal/grpc/position/watch"
	"github.com/xotapy-main/courseGo/internal/model"
	ucposcreate "github.com/xotapy-main/courseGo/internal/usecase/position/create"
)

type positionUsecase interface {
	Execute(ctx context.Context, req ucposcreate.Request) (*model.Position, error)
}

// positionWithNotify pushes the saved coordinate to stream subscribers.
type positionWithNotify struct {
	uc  positionUsecase
	hub *grpcwatch.Hub
}

func (d *positionWithNotify) Execute(ctx context.Context, req ucposcreate.Request) (*model.Position, error) {
	pos, err := d.uc.Execute(ctx, req)
	if err != nil {
		return nil, err
	}
	d.hub.Notify(req.TripID, pos)
	return pos, nil
}
