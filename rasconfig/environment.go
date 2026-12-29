// Package rasconfig is a compatibility facade over rasenv, raspg, and rassnowflake.
//
// Deprecated: import rasenv, raspg, or rassnowflake directly.
//
// Every symbol here is a type alias or one-line wrapper delegating to those packages.
// Importing rasconfig pulls in the pgx and gosnowflake dependency sets; importing the
// specific package avoids that.
package rasconfig

import (
	"time"

	"github.com/transactrx/ras-utils/rasenv"
)

// GetEnvironmentVariableOrDefault returns the value of key, or defaultValue if unset or empty.
//
// Deprecated: use rasenv.GetEnvironmentVariableOrDefault.
func GetEnvironmentVariableOrDefault(key string, defaultValue string) string {
	return rasenv.GetEnvironmentVariableOrDefault(key, defaultValue)
}

// GetEnvironmentVariableOrPanic returns the value of key, panicking with panicMessage if unset or empty.
//
// Deprecated: use rasenv.GetEnvironmentVariableOrPanic.
func GetEnvironmentVariableOrPanic(key string, panicMessage string) string {
	return rasenv.GetEnvironmentVariableOrPanic(key, panicMessage)
}

// GetEnvironmentVariableOrDefaultInt returns the int value of key, or defaultValue if unset, empty, or invalid.
//
// Deprecated: use rasenv.GetEnvironmentVariableOrDefaultInt.
func GetEnvironmentVariableOrDefaultInt(key string, defaultValue int) int {
	return rasenv.GetEnvironmentVariableOrDefaultInt(key, defaultValue)
}

// GetEnvironmentVariableOrDefaultDuration returns the duration value of key, or the parsed defaultValue.
//
// Deprecated: use rasenv.GetEnvironmentVariableOrDefaultDuration.
func GetEnvironmentVariableOrDefaultDuration(key string, defaultValue string) time.Duration {
	return rasenv.GetEnvironmentVariableOrDefaultDuration(key, defaultValue)
}
