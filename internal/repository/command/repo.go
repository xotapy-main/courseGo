// Package command persists identifiers of processed Kafka commands.
package command

import (
	"context"
	"errors"
	"fmt"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/xotapy-main/courseGo/internal/infra/postgres/transaction"
)

// RepositoryImpl implements Repository using PostgreSQL.
type RepositoryImpl struct {
	pool *pgxpool.Pool
	sb   sq.StatementBuilderType
}

// New creates a new command repository.
func New(pool *pgxpool.Pool) *RepositoryImpl {
	return &RepositoryImpl{
		pool: pool,
		sb:   sq.StatementBuilder.PlaceholderFormat(sq.Dollar),
	}
}

// TryInsert inserts a command_id together with the trip it produced.
func (r *RepositoryImpl) TryInsert(ctx context.Context, rec Record) (bool, error) {
	query, args, err := r.sb.
		Insert("processed_commands").
		Columns("command_id", "trip_id").
		Values(rec.CommandID, rec.TripID).
		Suffix("ON CONFLICT (command_id) DO NOTHING").
		ToSql()
	if err != nil {
		return false, fmt.Errorf("build insert processed command: %w", err)
	}

	tag, err := transaction.GetExecutor(ctx, r.pool).Exec(ctx, query, args...)
	if err != nil {
		return false, fmt.Errorf("insert processed command: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// Exists reports whether the command_id is present in committed state.
func (r *RepositoryImpl) Exists(ctx context.Context, commandID uuid.UUID) (bool, error) {
	query, args, err := r.sb.
		Select("1").
		From("processed_commands").
		Where(sq.Eq{"command_id": commandID}).
		Limit(1).
		ToSql()
	if err != nil {
		return false, fmt.Errorf("build select processed command: %w", err)
	}

	row := transaction.GetExecutor(ctx, r.pool).QueryRow(ctx, query, args...)
	var one int
	if err := row.Scan(&one); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("select processed command: %w", err)
	}
	return true, nil
}
