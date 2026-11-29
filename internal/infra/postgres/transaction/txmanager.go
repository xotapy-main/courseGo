// Package transaction provides transaction functionality.
package transaction

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type contextKey struct{}

var txKey = contextKey{}

// DBExecutor abstracts pgxpool and pgx.Tx query execution.
// DBExecutor abstracts pgxpool and pgx.Tx query execution.
type DBExecutor interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// TxManager manages database transactions via context.

// TxManager manages database transactions via context.
type TxManager struct {
	pool *pgxpool.Pool
}

// New creates a new TxManager.
func New(pool *pgxpool.Pool) *TxManager {
	return &TxManager{pool: pool}
	// Do executes fn within a database transaction.
}

// Do executes fn within a database transaction.
func (m *TxManager) Do(ctx context.Context, fn func(ctx context.Context) error) (err error) {
	if tx := ctx.Value(txKey); tx != nil {
		return fn(ctx)
	}

	tx, err := m.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}

	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback(ctx)
			panic(p)
		} else if err != nil {
			_ = tx.Rollback(ctx)
		} else {
			if commitErr := tx.Commit(ctx); commitErr != nil {
				err = fmt.Errorf("commit tx: %w", commitErr)
			}
		}
	}()

	// GetExecutor returns the active transaction from ctx or falls back to pool.
	return fn(context.WithValue(ctx, txKey, tx))
}

// GetExecutor returns the active transaction from ctx or falls back to pool.
func GetExecutor(ctx context.Context, pool *pgxpool.Pool) DBExecutor {
	if tx, ok := ctx.Value(txKey).(pgx.Tx); ok {
		return tx
	}
	return pool
}
