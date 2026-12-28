# Split `rasconfig` into `rasenv`, `raspg`, `rassnowflake` — Design

**Status:** Draft
**Created:** 2026-12-28
**Branch:** `feature/rasenv`
**Repos touched:** `ras-utils` (consumers migrate later, at their own pace)
**Triggered by:** `notificationEngine/docs/specs/2026-12-15-jwks-key-validation-design.md` (Phase 2 config cleanup)

---

## Explain it like I'm 5

`rasconfig` is one toolbox holding a tiny screwdriver (read an env var), a Postgres forklift, and a
Snowflake crane. You can't borrow any one tool without the whole truck showing up. This change gives
each tool its own box. The old toolbox keeps empty-looking slots that just hand you the tool from
the new box, so nobody's code breaks — but new code can borrow only the box it needs.

---

## Intent

Split `rasconfig` by dependency weight into three packages, each importing only what it needs:

| New package | Moves from | Third-party deps |
|-------------|------------|------------------|
| `rasenv` | `rasconfig/environment.go` | none (stdlib only) |
| `raspg` | `rasconfig/db.go` | `github.com/jackc/pgx/v5/pgxpool` |
| `rassnowflake` | `rasconfig/snowflake.go` | `github.com/snowflakedb/gosnowflake/v2` |

`rasconfig` stays as a deprecated facade: type aliases + one-line wrappers that delegate to the new
packages, so every existing caller compiles unchanged.

**Why:** Go compiles and links every import of a package. Today a service that wants only env helpers
(notificationEngine) gets the Snowflake driver; a service that wants only Postgres (portal, api,
documentsRepo, urlShortener, dashboard) also gets the Snowflake driver. Only clinicalPlus and
clinicalPlusJobs actually use Snowflake.

## Goals

1. `rasenv`, `raspg`, `rassnowflake` exist with the same exported API (names, signatures, behaviour)
   as today's `rasconfig` symbols.
2. Each new package's non-stdlib dependency set is exactly the one in the table above.
3. Zero breaking change: every current `rasconfig.*` reference compiles and behaves as before.
4. notificationEngine can import `rasenv` without `pgxpool` or `gosnowflake` entering its **build** graph (`go list -deps`). The module graph still lists them
   (ras-utils is one module), so `go.sum` gains `/go.mod` hash lines — expected, nothing is compiled
   or linked. Full module isolation would need nested modules; not worth it today.

## Non-goals

- Migrating existing consumers (8 repos). They keep working via the facade; migrate when they next
  touch config.
- Behaviour changes (e.g. `...OrDefaultInt` warning on bad input, new pool options). Pure move.
- Removing `rasconfig` (needs a major version or a full consumer sweep first).
- Making the new packages depend on each other (e.g. `raspg` reading env vars itself).

## Anti-goals

- A new package importing anything beyond its row in the table.
- Facade wrappers containing logic — they must delegate, or two copies drift.
- `rasconfig` facade aliases implemented as new struct types (breaks callers passing
  `*rasconfig.DBConfig` to code expecting `*raspg.DBConfig`) — must be `type X = pkg.X`.

---

## Current state

| Where | What |
|-------|------|
| `rasconfig/environment.go` (+ `_test`) | `GetEnvironmentVariableOrDefault`, `...OrPanic`, `...OrDefaultInt`, `...OrDefaultDuration` |
| `rasconfig/db.go` (+ `_test`) | `DBConfig`, `InitDbPool`, `InitReadOnlyDbPool` |
| `rasconfig/snowflake.go` (+ `_test`) | `SnowflakeDBConfig`, `NewSnowflakePool`; unexported `buildSnowflakeDSN`, `adaptToRsaPrivateKey` (tested directly) |
| Coupling between the three files | none |
| `INDEX.md:10,36-38`, `README.md:28,102-112`, `rasconfig/README.md` | Document all of the above under `rasconfig` |
| `AGENTS.md` "File Access" | "All packages are independent except `raslocation` depends on `rastime`" |

Consumers of DB/Snowflake symbols: clinicalPlus, clinicalPlusJobs, clinicalPlusApi,
clinicalPlusPortal, clinicalDocumentsRepo, rasUrlShortener, rxCashPlusDashboard. Env helpers: those
plus clinicalPlusTools and notificationEngine.

---

## Design

### 1. New packages (files moved, `package` line changed)

```
rasenv/        env.go, env_test.go, README.md
raspg/         pg.go, pg_test.go, README.md
rassnowflake/  snowflake.go, snowflake_test.go, README.md
```

Exported API — unchanged from `rasconfig`:

```go
// rasenv
func GetEnvironmentVariableOrDefault(key, defaultValue string) string
func GetEnvironmentVariableOrPanic(key, panicMessage string) string
func GetEnvironmentVariableOrDefaultInt(key string, defaultValue int) int
func GetEnvironmentVariableOrDefaultDuration(key, defaultValue string) time.Duration

// raspg
type DBConfig struct { /* same fields */ }
func InitDbPool(ctx context.Context, cfg *DBConfig) (*pgxpool.Pool, error)
func InitReadOnlyDbPool(ctx context.Context, cfg *DBConfig) (*pgxpool.Pool, error)

// rassnowflake
type SnowflakeDBConfig struct { /* same fields */ }
func NewSnowflakePool(ctx context.Context, config *SnowflakeDBConfig) (*sql.DB, error)
```

`buildSnowflakeDSN` / `adaptToRsaPrivateKey` move with `snowflake.go` and stay unexported; their
tests move with them (same package, so direct access still works).

Package doc comments state each package's dependency rule.

**Naming:** `raspg` over `rasdb` — Snowflake is also a DB, so `rasdb` would be ambiguous.
`rassnowflake` over `rassf` for readability. Type names keep their current names (`DBConfig`,
`SnowflakeDBConfig`) even though `raspg.DBConfig` / `rassnowflake.SnowflakeDBConfig` stutter a bit —
renaming would make the facade aliases and later consumer migration non-mechanical.

### 2. `rasconfig` becomes a facade

```go
// Package rasconfig is deprecated: use rasenv, raspg, or rassnowflake directly.
package rasconfig

// Deprecated: use raspg.DBConfig.
type DBConfig = raspg.DBConfig

// Deprecated: use raspg.InitDbPool.
func InitDbPool(ctx context.Context, cfg *DBConfig) (*pgxpool.Pool, error) {
	return raspg.InitDbPool(ctx, cfg)
}
// ...same pattern for every exported symbol
```

Files: keep `environment.go`, `db.go`, `snowflake.go` names, each now containing only its wrappers —
smallest diff and `git log --follow` stays readable. Importing `rasconfig` still pulls all three
dependency sets; that is the deprecation cost callers escape by migrating.

Facade tests: replace each moved test file with a minimal delegation test per symbol (env: set var,
compare both functions; pg/snowflake: assert the existing invalid-input error path matches the
underlying package's). Behavioural tables live in the new packages.

### 3. Docs and repo rules

- `INDEX.md`: add rows for `rasenv/`, `raspg/`, `rassnowflake/`; repoint lookup rows (DB pool,
  Snowflake, env var); mark `rasconfig/` row "deprecated facade".
- `README.md`: add the three packages to the table with short usage sections; replace the
  `rasconfig` section with a migration note (old import → new import, symbol names unchanged).
- `rasconfig/README.md`: replace body with the same migration note.
- `AGENTS.md` "File Access": `rasconfig` depends on `rasenv`, `raspg`, `rassnowflake` (one-way;
  the new packages import nothing internal).
- Godoc on every exported symbol (`// Deprecated:` on every facade symbol).

---

## Testing

- Moved tests pass in their new packages unchanged apart from the `package` line.
- Facade delegation tests in `rasconfig`.
- Dependency guard (anti-goal check), run before release:
  ```
  for p in rasenv raspg rassnowflake; do
    echo "== $p"; go list -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' ./$p | grep -v ras-utils
  done
  ```
  Expect: `rasenv` → nothing; `raspg` → only `github.com/jackc/...` (+ its transitive deps, no
  `snowflakedb`); `rassnowflake` → no `jackc`.
- Compat check: build one real consumer (e.g. clinicalPlusPortal) against the branch via a temporary
  `go.work` or `replace` — no source changes needed.
- `go build ./... && go test ./...` green.

---

## Rollout

1. Merge to `main`, tag `v1.0.25`. (Owner handles the release.)
2. notificationEngine: bump to `v1.0.25`, import `rasenv` in `pkg/config`; confirm
   `go list -deps ./... | grep snowflakedb` is empty. `go.sum` will gain gosnowflake `/go.mod` hash
   lines (module graph, not build graph) — expected. NE already uses pgx directly, so `jackc` is fine.
3. Other consumers: switch imports (`rasconfig` → `raspg` / `rassnowflake` / `rasenv`) whenever they
   next touch config — a mechanical find/replace since symbol names are unchanged.

## Left to the builder

- Exact delegation-test shape per facade file.
- README wording.
