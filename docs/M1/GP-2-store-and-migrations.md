# GP-2 Store, migrations and schema

| Field | Value |
| --- | --- |
| Milestone | M1, walking skeleton on k3s |
| Status | Open |
| Branch | `GP-2-store-and-migrations` |
| Depends on | GP-1 |

## Goal

Open the SQLite file with the correct settings and create the schema through the migration runner. After this ticket, the app has an empty database with all four tables.

## Scope

### Open and close

- `store.Open(path string) (*Store, error)`:
  1. Opens the file with `modernc.org/sqlite`.
  2. Sets the pragmas `foreign_keys = ON`, `journal_mode = WAL` and `busy_timeout = 5000` on each connection. The `_pragma` parameters in the DSN do this, so a new connection in the pool also gets them.
  3. Runs the migrations.
- `(*Store).Close() error`.
- `(*Store).Ping(ctx) error`, for `/healthz` in GP-3.

### Migration runner

- `internal/store/migrations/` holds the numbered SQL files. `embed` puts them in the binary.
- The runner reads `PRAGMA user_version`.
- It applies each file with a number higher than `user_version`, in order.
- Each file runs in its own transaction, together with the update of `user_version`.
- A file name that does not start with a number, or two files with the same number, stop the runner with an error.

### Schema

- `001_init.sql` contains the four tables and the two indexes from the LLD: `categories`, `etfs`, `purchases`, `prices`, `etfs_one_default` and `purchases_etf_date`.

### Named errors

- `ErrNotFound`, `ErrInUse` and `ErrDuplicate`.
- One helper converts a SQLite error into one of these errors:
  - A foreign key error gives `ErrInUse`.
  - A unique constraint error gives `ErrDuplicate`.
  - `sql.ErrNoRows` gives `ErrNotFound`.
  - Any other error stays as it is.

## Out of scope

- The CRUD methods. M2 adds the price methods, and M3 adds the methods for categories, ETFs and purchases.

## Acceptance criteria

1. `make test` and `make check` pass.
2. `Open` on a new file in `t.TempDir()` creates the four tables. After `Open`, `user_version` is `1`.
3. A second `Open` on the same file applies nothing and returns no error.
4. A test with a broken second migration proves that the failed file leaves no change and that `user_version` stays `1`.
5. Tests with plain SQL check each constraint:
   - A second default ETF in one category fails with `ErrDuplicate`.
   - A delete of a category that holds an ETF fails with `ErrInUse`.
   - A purchase with `units = 0` fails.
   - A second price for the same ETF and date fails with `ErrDuplicate`.
6. A test reads back the three pragmas and checks their values on a new connection.

## References

- [LLD: Data model and SQLite schema](../LLD.md#data-model-and-sqlite-schema)
- [LLD: SQLite driver](../LLD.md#sqlite-driver)
- [LLD: Query layer](../LLD.md#query-layer)
- [LLD: Migrations](../LLD.md#migrations)
- [LLD: Store](../LLD.md#store)
