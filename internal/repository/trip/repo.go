package trip

import (
	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RepositoryImpl implements Repository using PostgreSQL.
// RepositoryImpl implements Repository using PostgreSQL.
type RepositoryImpl struct {
	pool *pgxpool.Pool
	sb   sq.StatementBuilderType
}

// New creates a new PostgreSQL trip repository.
func New(pool *pgxpool.Pool) *RepositoryImpl {
	return &RepositoryImpl{
		pool: pool,
		sb:   sq.StatementBuilder.PlaceholderFormat(sq.Dollar),
	}
}
