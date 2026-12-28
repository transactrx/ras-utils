# raspg

PostgreSQL connection pool setup (pgxpool), with read/write and read-only pool separation.

**Dependencies:** `github.com/jackc/pgx/v5`.

## Installation

```go
import "github.com/transactrx/ras-utils/raspg"
```

## Usage

```go
cfg := &raspg.DBConfig{
    Host:                  "localhost",
    ReadOnlyHost:          "readonly.localhost",
    Port:                  "5432",
    DatabaseName:          "mydb",
    User:                  "user",
    Password:              "pass",
    MaxConnections:        10,
    MinConnections:        2,
    MaxConnectionLifetime: time.Hour,
    MaxConnectionIdleTime: 30 * time.Minute,
    ConnectionTimeout:     5 * time.Second,
}

pool, err := raspg.InitDbPool(ctx, cfg)
readOnlyPool, err := raspg.InitReadOnlyDbPool(ctx, cfg)
```

## API Reference

- `DBConfig` - PostgreSQL connection configuration
- `InitDbPool(ctx context.Context, cfg *DBConfig) (*pgxpool.Pool, error)`
- `InitReadOnlyDbPool(ctx context.Context, cfg *DBConfig) (*pgxpool.Pool, error)`
