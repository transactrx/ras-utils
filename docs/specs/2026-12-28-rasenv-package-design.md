# `rasenv` — Dependency-free environment helpers — Design

**Status:** Draft
**Created:** 2026-12-28
**Branch:** `feature/rasenv`
**Repos touched:** `ras-utils` (consumers migrate later, at their own pace)
**Triggered by:** `notificationEngine/docs/specs/2026-12-15-jwks-key-validation-design.md` (Phase 2 config cleanup)

---

## Explain it like I'm 5

`rasconfig` is a toolbox holding a tiny screwdriver (read an env var) and a forklift (Snowflake +
Postgres drivers). Today you can't borrow the screwdriver without the forklift coming along in the
truck. This change puts the screwdriver in its own small box, `rasenv`. The old toolbox still has a
screwdriver slot that just hands you the one from the new box, so nobody's code breaks.

---

## Intent

Move the four env-var helpers out of `rasconfig` into a new top-level package `rasenv` that imports
only the standard library. Keep the `rasconfig` versions as deprecated one-line wrappers so every
existing caller keeps compiling unchanged.

**Why:** importing `rasconfig` compiles and links the whole package, including `snowflake.go`
(`github.com/snowflakedb/gosnowflake/v2`) and `db.go` (`pgxpool`). A service that only wants
`GetEnvironmentVariableOrDefault` — notificationEngine today — pays for the Snowflake driver in its
dependency graph, `go.sum`, and binary.

## Goals

1. `github.com/transactrx/ras-utils/rasenv` exists, imports stdlib only, and exposes the same four
   functions with identical signatures and behaviour.
2. Zero breaking change: every current `rasconfig.GetEnvironmentVariable*` call compiles and behaves
   exactly as before.
3. notificationEngine can import `rasenv` without `gosnowflake` / `pgxpool` entering its module graph.

## Non-goals

- Migrating existing consumers (clinicalPlus, clinicalPlusPortal, clinicalPlusApi, clinicalPlusJobs,
  clinicalDocumentsRepo, clinicalPlusTools, rasUrlShortener, rxCashPlusDashboard). They keep working
  via the wrappers; migrate opportunistically.
- Changing helper behaviour (e.g. making `...OrDefaultInt` warn on bad input, adding `Bool`/`Float`
  variants). Pure move.
- Splitting `db.go` / `snowflake.go` apart from each other.
- Removing the `rasconfig` wrappers (needs a major version or a full consumer sweep first).

## Anti-goals

- `rasenv` importing anything outside the standard library.
- `rasconfig` wrappers containing logic — they must delegate, or the two copies drift.
- Moving the tests instead of copying the behaviour checks (the wrappers still need one test proving
  delegation).

---

## Current state

| Where | What |
|-------|------|
| `rasconfig/environment.go` | `GetEnvironmentVariableOrDefault`, `...OrPanic`, `...OrDefaultInt`, `...OrDefaultDuration` (stdlib-only file) |
| `rasconfig/environment_test.go` | Table tests for all four |
| `rasconfig/db.go` | Imports `pgxpool` |
| `rasconfig/snowflake.go` | Imports `gosnowflake/v2` |
| `INDEX.md:10,38`, `README.md:28,102-112`, `rasconfig/README.md` | Document the helpers under `rasconfig` |
| 8 consumer repos | Import `rasconfig` (mostly for DB pools *and* env helpers) |

---

## Design

### 1. New package `rasenv/`

```
rasenv/
  env.go        // moved body of rasconfig/environment.go, package rasenv
  env_test.go   // moved body of rasconfig/environment_test.go
  README.md
```

Public API — signatures unchanged:

```go
func GetEnvironmentVariableOrDefault(key, defaultValue string) string
func GetEnvironmentVariableOrPanic(key, panicMessage string) string
func GetEnvironmentVariableOrDefaultInt(key string, defaultValue int) int
func GetEnvironmentVariableOrDefaultDuration(key, defaultValue string) time.Duration
```

Package doc comment states the stdlib-only rule.

Name choice: top-level `rasenv` follows the existing `ras*` package convention (`rascache`,
`rastime`, ...) and avoids a nested `rasconfig/env` whose import name (`env`) collides with common
local variable names.

### 2. `rasconfig/environment.go` becomes wrappers

```go
// Deprecated: use rasenv.GetEnvironmentVariableOrDefault.
func GetEnvironmentVariableOrDefault(key, defaultValue string) string {
	return rasenv.GetEnvironmentVariableOrDefault(key, defaultValue)
}
// ...same for the other three
```

`// Deprecated:` makes gopls/staticcheck flag call sites, nudging migration without breaking builds.

`rasconfig/environment_test.go`: replace the table tests with one small test per wrapper (or one
table) proving delegation — the behavioural tables now live in `rasenv/env_test.go`.

### 3. Docs

- `INDEX.md`: add `rasenv/` row ("Env var helpers, stdlib only", `env.go`); point the
  "Env var with default" lookup row at `rasenv`; trim "env helpers" from the `rasconfig/` row.
- `README.md`: add `rasenv` to the package table and a short usage section; change the
  `rasconfig` section's env examples to point at `rasenv`.
- `rasconfig/README.md`: replace the env section with a one-line "moved to `rasenv`" note.
- `AGENTS.md` "File Access": add `rasconfig` depends on `rasenv` next to the existing
  `raslocation` → `rastime` exception (one-way; `rasenv` imports nothing internal).
- Godoc on every exported symbol.

---

## Testing

- `rasenv/env_test.go`: existing table tests, moved (default/empty/set; panic message; bad int →
  default; bad duration → default).
- `rasconfig/environment_test.go`: wrapper delegation tests.
- Dependency guard (the anti-goal check), run once before release:
  `go list -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' ./rasenv` → must print only
  `github.com/transactrx/ras-utils/rasenv`.
- `go build ./... && go test ./...` green.

---

## Rollout

1. Merge to `main`, tag `v1.0.25`. (Owner handles the release.)
2. notificationEngine: bump to `v1.0.25`, import `rasenv` (not `rasconfig`) in `pkg/config`;
   confirm `go.mod` / `go.sum` do not gain `gosnowflake`.
3. Other consumers: optional migration whenever they next touch config.

## Left to the builder

- Whether `rasconfig` wrapper tests are one table or four small tests.
- README wording.
