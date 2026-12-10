//go:generate go tool mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}_test
package list

import (
	"context"

	"github.com/xotapy-main/courseGo/internal/model"
	ucposlist "github.com/xotapy-main/courseGo/internal/usecase/position/list"
)

type usecase interface {
	ExecuteWithFilter(ctx context.Context, req ucposlist.Request) ([]model.Position, error)
}
