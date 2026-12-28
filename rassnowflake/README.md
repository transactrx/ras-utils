# rassnowflake

Snowflake connection pool with JWT (key-pair) authentication.

**Dependencies:** `github.com/snowflakedb/gosnowflake/v2`.

## Installation

```go
import "github.com/transactrx/ras-utils/rassnowflake"
```

## Usage

```go
sfCfg := &rassnowflake.SnowflakeDBConfig{
    Host:                  "account.snowflakecomputing.com",
    Port:                  443,
    Database:              "MY_DB",
    Schema:                "PUBLIC",
    Warehouse:             "MY_WAREHOUSE",
    User:                  "my_user",
    PrivateKey:            "base64-encoded-pkcs8-private-key",
    MaxConnections:        10,
    MaxIdleConnections:    5,
    MaxConnectionLifetime: 30 * time.Minute,
}

db, err := rassnowflake.NewSnowflakePool(ctx, sfCfg)
if err != nil {
    log.Fatal(err)
}
defer db.Close()

// PrivateKey must be base64-encoded PKCS8 format (PEM or DER).
// Generate with: openssl genrsa 2048 | openssl pkcs8 -topk8 -nocrypt | base64 -w0
```

## API Reference

- `SnowflakeDBConfig` - Snowflake connection configuration
- `NewSnowflakePool(ctx context.Context, cfg *SnowflakeDBConfig) (*sql.DB, error)`
