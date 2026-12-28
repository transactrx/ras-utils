# rasconfig

> **Deprecated.** Use [rasenv](../rasenv/README.md), [raspg](../raspg/README.md), or [rassnowflake](../rassnowflake/README.md) directly.

`rasconfig` is a **deprecated facade**. Every symbol is an alias or one-line wrapper over the packages below; it still compiles, but importing it pulls in both the pgx and gosnowflake dependency trees.

Migrate by swapping the import — symbol names are unchanged:

| Old | New |
|-----|-----|
| `rasconfig.GetEnvironmentVariableOr*` | `rasenv.GetEnvironmentVariableOr*` |
| `rasconfig.DBConfig`, `InitDbPool`, `InitReadOnlyDbPool` | `raspg.DBConfig`, `raspg.InitDbPool`, `raspg.InitReadOnlyDbPool` |
| `rasconfig.SnowflakeDBConfig`, `NewSnowflakePool` | `rassnowflake.SnowflakeDBConfig`, `rassnowflake.NewSnowflakePool` |
