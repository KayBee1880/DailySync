# Migrations

Managed with [golang-migrate](https://github.com/golang-migrate/migrate). Every
schema change is a paired up/down SQL file:

```
0001_create_users_table.up.sql
0001_create_users_table.down.sql
```

No migrations yet — the first one (`users`) lands in Milestone 3 alongside auth.

Naming: `NNNN_description.{up,down}.sql`, sequential, never edited after being
committed (schema changes are new migrations, not edits to old ones).
