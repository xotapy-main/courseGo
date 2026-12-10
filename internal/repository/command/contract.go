//go:generate go tool mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}_test
package command

import (
	"context"

	"github.com/google/uuid"
)

// Record is a row of the processed_commands inbox table.
type Record struct {
	CommandID uuid.UUID
	TripID    uuid.UUID
}

// Repository stores identifiers of already processed commands (inbox pattern).
type Repository interface {
	// TryInsert inserts the record in the current transaction and reports
	// whether the row was actually inserted. False means a redelivery.
	TryInsert(ctx context.Context, rec Record) (bool, error)
	// Exists checks committed state; used to classify driver-busy conflicts.
	Exists(ctx context.Context, commandID uuid.UUID) (bool, error)
}
