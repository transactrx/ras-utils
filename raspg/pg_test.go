package raspg

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestDBConfig(t *testing.T) {
	t.Run("struct fields are set correctly", func(t *testing.T) {
		cfg := &DBConfig{
			Host:                  "localhost",
			ReadOnlyHost:          "readonly.localhost",
			Port:                  "5432",
			DatabaseName:          "testdb",
			User:                  "testuser",
			Password:              "testpass",
			MaxConnections:        10,
			MinConnections:        2,
			MaxConnectionLifetime: time.Hour,
			MaxConnectionIdleTime: 30 * time.Minute,
			ConnectionTimeout:     5 * time.Second,
		}

		if cfg.Host != "localhost" {
			t.Errorf("expected localhost, got %s", cfg.Host)
		}
		if cfg.ReadOnlyHost != "readonly.localhost" {
			t.Errorf("expected readonly.localhost, got %s", cfg.ReadOnlyHost)
		}
		if cfg.Port != "5432" {
			t.Errorf("expected 5432, got %s", cfg.Port)
		}
		if cfg.DatabaseName != "testdb" {
			t.Errorf("expected testdb, got %s", cfg.DatabaseName)
		}
		if cfg.MaxConnections != 10 {
			t.Errorf("expected 10, got %d", cfg.MaxConnections)
		}
		if cfg.MinConnections != 2 {
			t.Errorf("expected 2, got %d", cfg.MinConnections)
		}
	})
}

func TestInitDbPool_InvalidHost(t *testing.T) {
	cfg := &DBConfig{
		Host:                  "invalid-host-that-does-not-exist",
		Port:                  "5432",
		DatabaseName:          "testdb",
		User:                  "testuser",
		Password:              "testpass",
		MaxConnections:        5,
		MinConnections:        1,
		MaxConnectionLifetime: time.Hour,
		MaxConnectionIdleTime: 30 * time.Minute,
		ConnectionTimeout:     1 * time.Second,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	pool, err := InitDbPool(ctx, cfg)
	if err == nil {
		pool.Close()
		t.Error("expected error for invalid host")
	} else if !strings.HasPrefix(err.Error(), "unable to ping database:") {
		t.Errorf("error wording changed: %v", err)
	}
}

func TestInitReadOnlyDbPool_EmptyHost(t *testing.T) {
	cfg := &DBConfig{
		Host:                  "localhost",
		ReadOnlyHost:          "",
		Port:                  "5432",
		DatabaseName:          "testdb",
		User:                  "testuser",
		Password:              "testpass",
		MaxConnections:        5,
		MinConnections:        1,
		MaxConnectionLifetime: time.Hour,
		MaxConnectionIdleTime: 30 * time.Minute,
		ConnectionTimeout:     1 * time.Second,
	}

	ctx := context.Background()

	_, err := InitReadOnlyDbPool(ctx, cfg)
	if err == nil {
		t.Error("expected error for empty ReadOnlyHost")
	}
	if err.Error() != "ReadOnlyHost is not configured" {
		t.Errorf("unexpected error message: %s", err.Error())
	}
}

func TestInitReadOnlyDbPool_InvalidHost(t *testing.T) {
	cfg := &DBConfig{
		Host:                  "localhost",
		ReadOnlyHost:          "invalid-readonly-host-that-does-not-exist",
		Port:                  "5432",
		DatabaseName:          "testdb",
		User:                  "testuser",
		Password:              "testpass",
		MaxConnections:        5,
		MinConnections:        1,
		MaxConnectionLifetime: time.Hour,
		MaxConnectionIdleTime: 30 * time.Minute,
		ConnectionTimeout:     1 * time.Second,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	pool, err := InitReadOnlyDbPool(ctx, cfg)
	if err == nil {
		pool.Close()
		t.Error("expected error for invalid read-only host")
	} else if !strings.HasPrefix(err.Error(), "unable to ping read-only database:") {
		t.Errorf("error wording changed: %v", err)
	}
}

// TestConnString_SpecialCharacters guards against DSN injection/breakage from unescaped values.
func TestConnString_SpecialCharacters(t *testing.T) {
	cases := []string{"simple", "has space", `it's`, `back\slash`, `a\'b`, "x sslmode=require", ""}
	for _, pw := range cases {
		t.Run(pw, func(t *testing.T) {
			cfg := &DBConfig{Port: "5432", DatabaseName: "my db", User: "o'neil", Password: pw}
			pc, err := pgxpool.ParseConfig(connString("db.local", cfg))
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			cc := pc.ConnConfig
			if cc.Password != pw || cc.User != "o'neil" || cc.Database != "my db" || cc.Host != "db.local" || cc.Port != 5432 {
				t.Errorf("round-trip mismatch: host=%q port=%d db=%q user=%q pw=%q", cc.Host, cc.Port, cc.Database, cc.User, cc.Password)
			}
			if cc.TLSConfig != nil {
				t.Error("password value overrode sslmode=disable")
			}
		})
	}
}

// TestInitDbPool_DoesNotLogPassword ensures no DBConfig value (incl. password) reaches the logger.
func TestInitDbPool_DoesNotLogPassword(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	cfg := &DBConfig{Host: "localhost", ReadOnlyHost: "localhost", Port: "not-a-port", Password: "s3cret-pw"}
	_, _ = InitDbPool(context.Background(), cfg)
	_, _ = InitReadOnlyDbPool(context.Background(), cfg)

	if strings.Contains(buf.String(), "s3cret-pw") {
		t.Errorf("password leaked to logs: %s", buf.String())
	}
}
