package rasconfig

import (
	"context"
	"database/sql"

	"github.com/transactrx/ras-utils/rassnowflake"
)

// SnowflakeDBConfig holds configuration parameters for connecting to Snowflake.
//
// Deprecated: use rassnowflake.SnowflakeDBConfig.
type SnowflakeDBConfig = rassnowflake.SnowflakeDBConfig

// NewSnowflakePool creates a Snowflake connection pool using JWT auth.
//
// Deprecated: use rassnowflake.NewSnowflakePool.
func NewSnowflakePool(ctx context.Context, config *SnowflakeDBConfig) (*sql.DB, error) {
	return rassnowflake.NewSnowflakePool(ctx, config)
}
