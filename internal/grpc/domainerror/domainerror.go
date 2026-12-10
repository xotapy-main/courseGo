// Package domainerror maps domain errors to gRPC status codes.
package domainerror

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/xotapy-main/courseGo/internal/domain/trip"
)

// ToStatus converts a domain error into a gRPC status error.
// Unknown errors are reported as INTERNAL without leaking internal details.
func ToStatus(err error) error {
	if err == nil {
		return nil
	}

	var validation *trip.ValidationError
	if errors.As(err, &validation) {
		return status.Error(codes.InvalidArgument, validation.Error())
	}

	switch {
	case errors.Is(err, trip.ErrTripNotFound):
		return status.Error(codes.NotFound, trip.ErrTripNotFound.Error())
	case errors.Is(err, trip.ErrTripCompleted):
		return status.Error(codes.FailedPrecondition, trip.ErrTripCompleted.Error())
	case errors.Is(err, trip.ErrDriverBusy):
		return status.Error(codes.AlreadyExists, trip.ErrDriverBusy.Error())
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "request cancelled")
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "request deadline exceeded")
	default:
		return status.Error(codes.Internal, "internal error")
	}
}
