// Package rassnowflake provides Snowflake connection pool setup with JWT key-pair auth.
//
// Dependency rule: stdlib plus github.com/snowflakedb/gosnowflake/v2 only. Do not import other ras-utils packages here.
package rassnowflake

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"time"

	sf "github.com/snowflakedb/gosnowflake/v2"
)

// SnowflakeDBConfig holds configuration parameters for connecting to Snowflake.
// PrivateKey should be a base64-encoded PKCS8 private key (PEM or DER format).
type SnowflakeDBConfig struct {
	Host                  string
	Port                  int
	Database              string
	Schema                string
	Warehouse             string
	User                  string
	PrivateKey            string
	MaxConnections        int
	MaxIdleConnections    int
	MaxConnectionLifetime time.Duration
}

// NewSnowflakePool creates a connection pool to Snowflake with sensible defaults.
// Uses JWT authentication with the provided private key. Returns error on connection failure.
// Suggested Pool settings: 10 max open, 5 max idle, 30min lifetime.
func NewSnowflakePool(ctx context.Context, config *SnowflakeDBConfig) (*sql.DB, error) {
	dsn, err := buildSnowflakeDSN(config)
	if err != nil {
		return nil, err
	}

	db, err := sql.Open("snowflake", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open db: %w", err)
	}

	// Defaults applied to locals so the caller's config is never mutated.
	maxOpen, maxIdle, maxLifetime := config.MaxConnections, config.MaxIdleConnections, config.MaxConnectionLifetime
	if maxOpen == 0 {
		maxOpen = 10
	}
	if maxIdle == 0 {
		maxIdle = 5
	}
	if maxLifetime == 0 {
		maxLifetime = 30 * time.Minute
	}

	// Tune the pool – adjust values per your workload
	db.SetMaxOpenConns(maxOpen)
	db.SetMaxIdleConns(maxIdle)
	db.SetConnMaxLifetime(maxLifetime)

	// Validate connection
	if err := db.PingContext(ctx); err != nil {
		// Log detailed connection info for debugging
		slog.Error("Snowflake connection failed", "host", config.Host, "user", config.User, "port", config.Port, "err", err)
		_ = db.Close()
		return nil, fmt.Errorf("failed to ping Snowflake (Account: %s, User: %s): %w",
			config.Host, config.User, err)
	}

	return db, nil
}

func buildSnowflakeDSN(sfConfig *SnowflakeDBConfig) (string, error) {
	envPrivateKey := sfConfig.PrivateKey

	//Get Base64 Encoded Private Key
	privateKey, err := base64.StdEncoding.DecodeString(envPrivateKey)
	if err != nil {
		return "", err
	}

	//Parse it as a Rsa Private Key
	rsaPrivateKey, err := adaptToRsaPrivateKey(privateKey)
	if err != nil {
		return "", err
	}

	//Create Connection String
	dsn, err := sf.DSN(&sf.Config{
		Account:       sfConfig.Host,
		User:          sfConfig.User,
		Port:          sfConfig.Port,
		Authenticator: sf.AuthTypeJwt,
		PrivateKey:    rsaPrivateKey,
		Database:      sfConfig.Database,  // optional
		Schema:        sfConfig.Schema,    // optional
		Warehouse:     sfConfig.Warehouse, // optional
	})
	if err != nil {
		return "", err
	}
	return dsn, nil
}

// adaptToRsaPrivateKey parses a PKCS8 private key (PEM or DER format) into an RSA private key.
func adaptToRsaPrivateKey(privateKey []byte) (*rsa.PrivateKey, error) {
	// Try to decode as PEM first
	block, _ := pem.Decode(privateKey)

	var keyBytes []byte
	if block != nil && block.Type == "PRIVATE KEY" {
		// PEM format - use the decoded bytes
		keyBytes = block.Bytes
	} else {
		// Assume DER format (raw binary after base64 decode)
		keyBytes = privateKey
	}

	//Parse the PKCS8 PrivateKey Format
	key, err := x509.ParsePKCS8PrivateKey(keyBytes)
	if err != nil {
		return nil, fmt.Errorf("failed to parse the PKCS8 private key: %w", err)
	}

	rsaPrivateKey, ok := key.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("RSA key is invalid")
	}

	return rsaPrivateKey, nil
}
