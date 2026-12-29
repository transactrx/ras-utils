# rasenv

Typed environment variable helpers.

**Dependencies:** stdlib only.

## Installation

```go
import "github.com/transactrx/ras-utils/rasenv"
```

## Usage

```go
// With defaults
host := rasenv.GetEnvironmentVariableOrDefault("DB_HOST", "localhost")
port := rasenv.GetEnvironmentVariableOrDefaultInt("DB_PORT", 5432)
timeout := rasenv.GetEnvironmentVariableOrDefaultDuration("DB_TIMEOUT", "30s")

// Required (panics if missing)
apiKey := rasenv.GetEnvironmentVariableOrPanic("API_KEY", "API_KEY is required")
```

## API Reference

- `GetEnvironmentVariableOrDefault(key, defaultValue string) string`
- `GetEnvironmentVariableOrDefaultInt(key string, defaultValue int) int`
- `GetEnvironmentVariableOrDefaultDuration(key, defaultValue string) time.Duration`
- `GetEnvironmentVariableOrPanic(key, panicMessage string) string`
