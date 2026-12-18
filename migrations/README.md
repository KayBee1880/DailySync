# Migrations

Managed with [golang-migrate](https://github.com/golang-migrate/migrate). Every
schema change is a paired up/down SQL file:

```
0001_create_users_table.up.sql
0001_create_users_table.down.sql
```

Apply / roll back against the local compose database:

```
migrate -path migrations -database "postgres://dailysync:dailysync@localhost:5433/dailysync?sslmode=disable" up
migrate -path migrations -database "postgres://dailysync:dailysync@localhost:5433/dailysync?sslmode=disable" down 1
```

Naming: `NNNN_description.{up,down}.sql`, sequential, never edited after being
committed (schema changes are new migrations, not edits to old ones).
