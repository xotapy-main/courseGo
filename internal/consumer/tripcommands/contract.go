//go:generate go tool mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}_test
package tripcommands

import (
	"context"

	"github.com/google/uuid"

	kafkainfra "github.com/xotapy-main/courseGo/internal/infra/kafka"
	"github.com/xotapy-main/courseGo/internal/model"
	"github.com/xotapy-main/courseGo/internal/repository/command"
	uccreate "github.com/xotapy-main/courseGo/internal/usecase/trip/create"
)

type (
	createUsecase interface {
		Execute(ctx context.Context, req uccreate.Request) (*model.Trip, error)
	}
	inboxRepository interface {
		TryInsert(ctx context.Context, rec command.Record) (bool, error)
		Exists(ctx context.Context, commandID uuid.UUID) (bool, error)
	}
	txManager interface {
		Do(ctx context.Context, fn func(ctx context.Context) error) error
	}
	dlqPublisher interface {
		Publish(ctx context.Context, dead kafkainfra.DeadMessage) error
	}
)
