package rasconfig

import (
	"context"
	"encoding/base64"
	"testing"

	"github.com/transactrx/ras-utils/rasenv"
	"github.com/transactrx/ras-utils/raspg"
	"github.com/transactrx/ras-utils/rassnowflake"
)

// TestEnvFacadeDelegates checks each env wrapper returns the same value as rasenv.
func TestEnvFacadeDelegates(t *testing.T) {
	t.Setenv("RASCONFIG_FACADE_STR", "hello")
	t.Setenv("RASCONFIG_FACADE_INT", "42")
	t.Setenv("RASCONFIG_FACADE_DUR", "3s")

	if got, want := GetEnvironmentVariableOrDefault("RASCONFIG_FACADE_STR", "x"), rasenv.GetEnvironmentVariableOrDefault("RASCONFIG_FACADE_STR", "x"); got != want || got != "hello" {
		t.Errorf("OrDefault: got %q, want %q", got, want)
	}
	if got, want := GetEnvironmentVariableOrPanic("RASCONFIG_FACADE_STR", "boom"), rasenv.GetEnvironmentVariableOrPanic("RASCONFIG_FACADE_STR", "boom"); got != want || got != "hello" {
		t.Errorf("OrPanic: got %q, want %q", got, want)
	}
	if got, want := GetEnvironmentVariableOrDefaultInt("RASCONFIG_FACADE_INT", 0), rasenv.GetEnvironmentVariableOrDefaultInt("RASCONFIG_FACADE_INT", 0); got != want || got != 42 {
		t.Errorf("OrDefaultInt: got %d, want %d", got, want)
	}
	if got, want := GetEnvironmentVariableOrDefaultDuration("RASCONFIG_FACADE_DUR", "1s"), rasenv.GetEnvironmentVariableOrDefaultDuration("RASCONFIG_FACADE_DUR", "1s"); got != want || got.String() != "3s" {
		t.Errorf("OrDefaultDuration: got %v, want %v", got, want)
	}

	defer func() {
		if r := recover(); r != "missing" {
			t.Errorf("OrPanic on unset key: recovered %v, want %q", r, "missing")
		}
	}()
	GetEnvironmentVariableOrPanic("RASCONFIG_FACADE_UNSET", "missing")
}

// TestDBFacadeDelegates checks the alias is interchangeable and the error path matches raspg.
func TestDBFacadeDelegates(t *testing.T) {
	var cfg *raspg.DBConfig = &DBConfig{Host: "localhost"} // compiles only if DBConfig is an alias

	_, got := InitReadOnlyDbPool(context.Background(), cfg)
	_, want := raspg.InitReadOnlyDbPool(context.Background(), cfg)
	if got == nil || want == nil || got.Error() != want.Error() {
		t.Errorf("InitReadOnlyDbPool: got %v, want %v", got, want)
	}

	// A non-numeric port is rejected by pgxpool.ParseConfig before any network I/O.
	bad := &DBConfig{Host: "localhost", Port: "not-a-port"}
	_, got = InitDbPool(context.Background(), bad)
	_, want = raspg.InitDbPool(context.Background(), bad)
	if got == nil || want == nil || got.Error() != want.Error() {
		t.Errorf("InitDbPool: got %v, want %v", got, want)
	}
}

// TestSnowflakeFacadeDelegates checks the alias is interchangeable and the error path matches rassnowflake.
func TestSnowflakeFacadeDelegates(t *testing.T) {
	key := base64.StdEncoding.EncodeToString([]byte("not a key"))
	var cfg *rassnowflake.SnowflakeDBConfig = &SnowflakeDBConfig{Host: "acct", PrivateKey: key} // alias check

	_, got := NewSnowflakePool(context.Background(), cfg)
	_, want := rassnowflake.NewSnowflakePool(context.Background(), cfg)
	if got == nil || want == nil || got.Error() != want.Error() {
		t.Errorf("NewSnowflakePool: got %v, want %v", got, want)
	}
}
