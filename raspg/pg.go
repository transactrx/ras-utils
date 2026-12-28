// Package raspg provides PostgreSQL connection pool setup via pgxpool.
//
// Dependency rule: stdlib plus github.com/jackc/pgx/v5 only. Do not import other ras-utils packages here.
package raspg

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DBConfig holds configuration for PostgreSQL database connections.
type DBConfig struct {
	Host                  string
	ReadOnlyHost          string
	Port                  string
	DatabaseName          string
	User                  string
	Password              string
	MaxConnections        int
	MinConnections        int
	MaxConnectionLifetime time.Duration
	MaxConnectionIdleTime time.Duration
	ConnectionTimeout     time.Duration
}

// InitDbPool creates and returns a PostgreSQL connection pool using the provided configuration.
// It verifies connectivity by pinging the database before returning.
func InitDbPool(ctx context.Context, cfg *DBConfig) (*pgxpool.Pool, error) {
	return initPool(ctx, cfg, cfg.Host, "")
}

// InitReadOnlyDbPool creates a connection pool to the read-only replica specified in [DBConfig.ReadOnlyHost].
// It returns an error if ReadOnlyHost is not configured.
func InitReadOnlyDbPool(ctx context.Context, cfg *DBConfig) (*pgxpool.Pool, error) {
	if cfg.ReadOnlyHost == "" {
		return nil, fmt.Errorf("ReadOnlyHost is not configured")
	}
	return initPool(ctx, cfg, cfg.ReadOnlyHost, "read-only ")
}

// initPool builds, creates, and pings a pool against host. label ("" or "read-only ")
// prefixes error and log wording so both public entry points keep their original messages.
func initPool(ctx context.Context, cfg *DBConfig, host, label string) (*pgxpool.Pool, error) {
	poolConfig, err := pgxpool.ParseConfig(connString(host, cfg))
	if err != nil {
		return nil, fmt.Errorf("unable to parse connection string: %w", err)
	}

	poolConfig.MaxConns = int32(cfg.MaxConnections)
	poolConfig.MinConns = int32(cfg.MinConnections)
	poolConfig.MaxConnLifetime = cfg.MaxConnectionLifetime
	poolConfig.MaxConnIdleTime = cfg.MaxConnectionIdleTime
	poolConfig.HealthCheckPeriod = cfg.ConnectionTimeout

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("unable to create %sconnection pool: %w", label, err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("unable to ping %sdatabase: %w", label, err)
	}

	slog.Info(label+"database connection pool established", "host", host, "database", cfg.DatabaseName)

	return pool, nil
}

// connString builds a keyword/value DSN for host. Every value is single-quoted with
// backslash and quote escaped, so passwords containing spaces, quotes, or backslashes
// parse correctly. The DSN contains the password: never log it.
func connString(host string, cfg *DBConfig) string {
	q := func(v string) string {
		return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(v) + "'"
	}
	return fmt.Sprintf("host=%s port=%s dbname=%s user=%s password=%s sslmode=disable",
		q(host), q(cfg.Port), q(cfg.DatabaseName), q(cfg.User), q(cfg.Password))
}
