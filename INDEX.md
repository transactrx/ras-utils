# INDEX.md

Navigation map for LLM agents. Use this to find files by topic.

## Package Directory

| Package | Purpose | Entry Point |
|---------|---------|-------------|
| `rascache/` | TTL cache with singleflight | `cache.go` |
| `rasconfig/` | Deprecated facade over `rasenv`/`raspg`/`rassnowflake` | `environment.go`, `db.go`, `snowflake.go` |
| `rasconversion/` | pgtype ↔ Go type conversions | `pgtypeHelpers.go` |
| `rasenv/` | Env var helpers (stdlib only) | `env.go` |
| `rasevents/` | NATS event publishing | `eventsHandler.go` |
| `rasformat/` | PHI masking, phone/date formatting | `format.go` |
| `rashttp/` | HTTP request/response helpers | `http.go` |
| `raslocation/` | Operating hours, timezone scheduling | `location.go` |
| `raslogging/` | HTTP logging middleware | `logging.go` |
| `raspg/` | PostgreSQL pools (pgxpool) | `pg.go` |
| `rassnowflake/` | Snowflake pool (JWT auth) | `snowflake.go` |
| `rasstack/` | Middleware composition | `stack.go` |
| `rastime/` | TimeOfDay, DateRange, DayOfWeek | `time.go` |
| `rasvalidation/` | UUID, email, phone, NPI validators | `validation.go` |
| `rasworker/` | Worker pool with shutdown | `worker.go` |
| `rasauth/` | OAuth2 client credentials, JWKS key fetching for JWT validation | `auth.go`, `jwks.go` |

## Dependency Graph

```
rastime ← raslocation
rasformat ← rasvalidation (deprecated wrappers)
rasenv, raspg, rassnowflake ← rasconfig (deprecated facade)
(all others are independent)
```

## By Topic

| Need | Package | Key Functions |
|------|---------|---------------|
| Cache with TTL | `rascache` | `NewCache`, `GetOrStore` |
| DB connection pool | `raspg` | `InitDbPool`, `InitReadOnlyDbPool` |
| Snowflake connection | `rassnowflake` | `NewSnowflakePool` |
| Env var with default | `rasenv` | `GetEnvironmentVariableOrDefault` |
| Nullable → pgtype | `rasconversion` | `ConvertToPgtype*` |
| pgtype → Go | `rasconversion` | `ConvertFromPgtype*` |
| Publish NATS event | `rasevents` | `SendEvent`, `SendEventAsync` |
| JSON response | `rashttp` | `WriteJSON`, `OK`, `BadRequest` |
| Decode JSON body | `rashttp` | `DecodeJSON` |
| Mask PHI for logs | `rasformat` | `MaskPhone`, `MaskEmail`, `MaskName`, `MaskDOB` |
| Format phone | `rasformat` | `FormatPhoneParens`, `FormatPhoneDots`, `FormatPhoneDashes` |
| Normalize date to ISO | `rasformat` | `NormalizeDateISO` |
| Check if location open | `raslocation` | `IsOpenAt`, `IsOpenAtZone` |
| Request logging | `raslogging` | `LoggingMiddleware` |
| Chain middleware | `rasstack` | `CreateStack` |
| Time without date | `rastime` | `TimeOfDay`, `NewTimeOfDay` |
| Date range | `rastime` | `DateRange`, `CalendarYear` |
| Validate UUID | `rasvalidation` | `IsValidUUID` |
| Validate NPI | `rasvalidation` | `IsValidNPI` |
| Worker pool | `rasworker` | `NewPool`, `Submit` |
| OAuth token | `rasauth` | `GetToken` |
| Validate JWT via JWKS | `rasauth` | `NewJWKSFetcher`, `KeyFunc`, `GetKey` |
