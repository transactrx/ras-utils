package rasconfig

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/transactrx/ras-utils/raspg"
)

// DBConfig holds configuration for PostgreSQL database connections.
//
// Deprecated: use raspg.DBConfig.
type DBConfig = raspg.DBConfig

// InitDbPool creates a PostgreSQL connection pool and pings it.
//
// Deprecated: use raspg.InitDbPool.
func InitDbPool(ctx context.Context, cfg *DBConfig) (*pgxpool.Pool, error) {
	return raspg.InitDbPool(ctx, cfg)
}

// InitReadOnlyDbPool creates a connection pool to cfg.ReadOnlyHost.
//
// Deprecated: use raspg.InitReadOnlyDbPool.
func InitReadOnlyDbPool(ctx context.Context, cfg *DBConfig) (*pgxpool.Pool, error) {
	return raspg.InitReadOnlyDbPool(ctx, cfg)
}
