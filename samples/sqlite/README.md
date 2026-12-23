# sqlite sample

Minimal end-to-end example of the `provider/sqlite` provider:

- opens a SQLite database file (pure-Go driver, no CGO)
- applies an embedded migration
- inserts and reads records through the repository

## Run

```
go run ./samples/sqlite
```

The database file is created in a new temporary directory, which is removed at the end.
