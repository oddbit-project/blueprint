# SQLite Provider Changelog

All notable changes to the Blueprint SQLite provider will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/).

## [Unreleased]

## [v0.11.0] - 2026-12-23

Requires Blueprint core v0.12.0 or later.

### Security

- **github.com/doug-martin/goqu/v9**: upgraded from v9.19.0 to v9.27.1, which renders nested datasets with the dialect of
  the enclosing query. Before, they were rendered with their own, whose escaping can be wrong for the database.

### Breaking changes

- Requires Go 1.27.5 (was 1.26.5), whose standard library fixes CVE-2026-97044, CVE-2026-97047,
  CVE-2026-97048, CVE-2026-97049, CVE-2026-97050 and CVE-2026-97053.

## [v0.10.0] - 2026-09-28

Requires Blueprint core v0.12.0.

### Changed

- Bumped `gohan` to v0.3.0.

## [v0.9.1] - 2026-09-28

Requires Blueprint core v0.11.1.

### Changed

- Bumped `gohan` to v0.2.0 (see the core v0.11.1 changelog for the stricter
  `Delete`/`Update` guard).

## [v0.9.0] - 2026-09-27

Requires Blueprint core v0.11.0.

### Changed

- Code-quality fixes from enabling golangci-lint (unchecked errors made explicit, staticcheck
  simplifications, dead unexported code removed); no API changes.

## [v0.8.3] - 2026-09-20

### Security

- Requires Blueprint core v0.10.2, which upgrades `golang.org/x/crypto` to v0.57.0 (CVE-2026-56854) and `google.golang.org/grpc` to v1.83.2 (CVE-2026-84445, CVE-2026-84304).

## [v0.8.2] - 2026-09-20

Requires Blueprint core v0.10.0.

### Fixed

- `MigrationExists()` fetched a single record through a multi-row fetch, so it failed on every call with `expected slice but got struct`, which made `RunMigration()` and `RegisterMigration()` unusable. It now fetches a single record, and looks the migration up by name, so an already-applied migration is reported as such and one recorded under the same name with different contents returns `ErrMigrationNameHashMismatch`.
- `Run()` no longer ignores the error from listing applied migrations; previously a failed lookup left the applied set empty and re-ran every migration.
- A migration that ran but could not be registered now returns `ErrRegisterMigration` wrapping the cause, as documented; previously the raw repository error was returned and the documented error was never used.

## [v0.8.1]

### Security

- Upgraded Go from 1.24.7 to 1.26.3, fixing 15 stdlib vulnerabilities.
- Upgraded `github.com/jackc/pgx/v5` from v5.7.6 to v5.9.2.
- Upgraded `golang.org/x/net` to v0.54.0, fixing HTTP/2 DoS (GO-2026-4918).

## [v0.8.0]

### Added
- Initial release of SQLite provider as independent module
- Pure Go (non-CGO) SQLite driver via `modernc.org/sqlite`
- Repository pattern integration with the Blueprint `db` package
- Database migration system with schema versioning (module-aware)
- Connection pool configuration (max open/idle connections, lifetimes)
- Integration tests for client and migration flows

### Technical Details
- Driver name: `sqlite`
- Uses file-based DSNs (or `:memory:`) supported by `modernc.org/sqlite`
- Registers goqu + `db/qb` dialects under the `sqlite` driver name

### Dependencies
- Compatible with Blueprint core framework v0.8.0+
- Requires no C toolchain (pure Go driver)
