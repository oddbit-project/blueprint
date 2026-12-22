# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/).

## About Module Versioning

Starting with v0.8.0, Blueprint uses independent module versioning. Each provider is a separate Go module with its own
semantic versioning. This changelog tracks:

- **Core Framework Changes**: Changes to the main blueprint module
- **Module Version Updates**: Which provider modules are updated in each release
- **Breaking Changes**: Cross-module compatibility impacts

For detailed changes in specific providers, see the individual CHANGELOG.md files in each provider directory.

## [Unreleased]

## [v0.21.0] - 2026-12-23

### Module versions

No provider is released with this version. Upgrading core also upgrades these modules, where an application uses them, to
at least `provider/httpserver` v0.14.0, `provider/jwtprovider` v0.13.0, `provider/htpasswd` v0.12.0,
`provider/hmacprovider` v0.12.0 and `provider/redis` v0.13.0: read their changelogs for breaking changes.

### Breaking changes

- `db`: a `Grid` returns at most 1000 rows (`db.DefaultMaxLimit`), also through `Repository.QueryGrid`. Before, a query
  without `Limit` returned the whole table, and any `Limit` was accepted (#162). The new `Grid.WithMaxLimit` changes the
  cap, and `WithMaxLimit(0)` removes it: exports and other code that reads all rows through a grid must build the query
  with such a grid.

## [v0.20.0] - 2026-12-22

### Module versions

A security release. Released together with core v0.20.0; etcd, httpserver and prometheus require it, the others work
with earlier core releases:

- `provider/etcd` v0.14.0: encrypted values are bound to their key, and encryption without a key is an error. **Earlier
  releases cannot read values that this one encrypts: upgrade all clients that share encrypted keys together.**
- `provider/httpserver` v0.14.0: `ValidateJSON` limits the request body to 10 MiB, session authentication no longer
  exposes the session ID as `AuthIdentity.ID`, and the non-strict device fingerprint comparison no longer accepts every
  device in a subnet.
- `provider/s3` v0.13.0: `PresignPutObject` no longer ignores options, but returns an error. **Use
  `PresignPutObjectHeaders` for uploads with options.**
- `provider/jwtprovider` v0.13.0: `MaxUserSessions` and the single use of refreshed tokens hold under concurrency.
  **Custom revocation backends must revoke atomically and report tokens that are already revoked.**
- `provider/htpasswd` v0.12.0: the response time no longer reveals usernames, and `HashTypeCrypt` hashes can be verified
  but not created.
- `provider/prometheus` v0.13.0: requires httpserver v0.14.0.

The other providers are not released and work with core v0.20.0 at their current versions.

### Security

- `crypt/secure`: AES-256-GCM nonces are now fully random. They were a 4-byte random prefix and a counter that started at
  zero in every instance, so instances that share a long-lived key could repeat a nonce. The format does not change:
  existing data still decrypts. A key must not be used for more than 2^32 encryptions.
- `log`: the `pretty` format escapes control characters, line separators and bidirectional formatting characters in
  messages, field names and nested values, so request data can no longer forge log lines or send escape sequences to a terminal. A
  message with line breaks is now printed on one line. The `json` format is not affected.

### Added

- `secure.AES256GCM` has `EncryptWithAAD` and `DecryptWithAAD`, which authenticate additional data. Other
  implementations of the interface must add them.

### Deprecated

- `secure.ErrNonceExhausted` is no longer returned.


## [v0.19.0] - 2026-12-22

### Module versions

A security release. Released together with core v0.19.0; each requires core v0.19.0, except htpasswd, which does not
use core, and jwtprovider, which requires v0.11.0 or later:

- `provider/httpserver` v0.13.0: concurrent requests no longer undo a logout, session cookies cannot name other keys,
  HMAC signatures can cover the method, path and query, and nested validation is complete. **Update HMAC clients to
  `SignRequest256`, then set `auth.WithRequireSignedRequest()`**: signatures of the old scheme are valid on any route
  and are accepted until then.
- `provider/franz` v0.13.0: `oauth` sent the client secret to the broker. It now uses the client credentials grant and
  requires TLS and a client ID. **Rotate the client secret if you used it.**
- `provider/htpasswd` v0.11.0: unsupported hashes are no longer compared as plaintext, and passwords are limited to
  1024 bytes. **Plaintext passwords that start with `$`, `{`, `*` or `!` stop working.**
- `provider/jwtprovider` v0.12.0: `RevokeAllUserTokens` covers untracked tokens, and custom revocation backends are
  used for tracking and session limits.
- `provider/nats` v0.12.0: credentials in the server URL are kept out of logs and errors.
- `provider/hmacprovider` v0.12.0: adds `SignRequest256` and `VerifyRequest256`.
- `provider/clickhouse` v0.14.0: identifiers in update statements are escaped.
- `provider/redis` v0.13.0: adds `Client.CompareAndSwap`, which the session store uses. The Redis user needs
  permission for `EVAL` and `EVALSHA`.
- `provider/etcd` v0.13.0: grpc-gateway v2.29.0 (CVE-2026-37236).
- `provider/prometheus` v0.12.0: requires httpserver v0.13.0.

The other providers are not released and work with core v0.19.0 at their current versions.

### Security

- **db/qb**: identifiers are escaped. A quote in a field, table or schema name, for example a map key passed to
  `UpdateFields`, ended the quoted identifier and could change the statement. The new `SqlDialect.EscapeBackslash` is
  for databases where a backslash in a quoted identifier is an escape character, such as ClickHouse.

### Added

- **kv**: optional `kv.AtomicSwapper` interface (`CompareAndSwap`), implemented by the in-memory backend.

## [v0.18.0] - 2026-12-22

### Module versions

A security release. Released together with core v0.18.0; each requires core v0.18.0, except htpasswd, which does not use core:

- `provider/clickhouse` v0.13.0: datasets are always rendered with the ClickHouse dialect, which fixes an
  SQL injection through datasets built with another dialect, including `Grid.Build(nil, ...)`.
- `provider/htpasswd` v0.10.0: usernames and hashes that would inject entries into the file are rejected.
- `provider/hmacprovider` v0.11.0: nonces that contain `:` are rejected, which fixes a signature replay.
- `provider/httpserver` v0.12.0: a logout is no longer undone by a request still running, and an empty
  `trustedProxies` trusts no proxy. **Services behind a reverse proxy must set `trustedProxies` before
  upgrading.** It requires the new hmacprovider and htpasswd.
- `provider/redis` v0.12.0: adds `Client.SetXX`, which the session fix uses.

All of them include breaking changes; see each provider's changelog. The other providers are not released
and work with core v0.18.0 at their current versions. An application that uses `provider/prometheus`
together with `provider/httpserver` should require httpserver v0.12.0 itself.

### Added

- **kv**: optional `kv.AtomicUpdater` interface (`SetXX`, set only if the key exists), implemented by the
  in-memory backend.

### Security

- **db.Grid**: `Build(nil, ...)` on a grid from `repository.Grid()` uses the repository's dialect instead of
  goqu's default one, which does not escape backslashes for ClickHouse. For a grid created with `NewGrid`,
  set the dialect with the new `Grid.WithDialect`.
- **github.com/doug-martin/goqu/v9**: upgraded from v9.19.0 to v9.27.1, which renders nested datasets with
  the dialect of the enclosing query. The provider modules that list goqu get the same version.
- **github.com/grpc-ecosystem/grpc-gateway/v2**: upgraded from v2.27.3 to v2.29.0, fixing CVE-2026-37236 (access
  control bypass via the X-HTTP-Method-Override header; rated CRITICAL). It is an indirect dependency, used by
  the etcd client only for its API definitions. `provider/etcd` gets it with its next release.
- **github.com/klauspost/compress**: upgraded from v1.18.7 to v1.20.2, fixing CVE-2026-116591 (panic on
  two-block frames). It is an indirect dependency.
- **github.com/andybalholm/brotli**: upgraded from v1.2.0 to v1.2.7, fixing CVE-2026-111497 (excessive
  memory allocation when decompressing crafted streams). It is an indirect dependency.
- **golang.org/x/net**: upgraded from v0.62.0 to v0.64.0, fixing CVE-2026-97044 (IDNA CPU use) and
  CVE-2026-97047 (`httputil.ReverseProxy` CPU use with many trailers). It is an indirect dependency. The
  upgrade also moves `golang.org/x/crypto` to v0.60.0, `golang.org/x/term` to v0.48.0, and `x/mod`,
  `x/sync`, `x/sys` and `x/text`.
- The provider modules that list these dependencies get the same versions: compress in clickhouse, etcd,
  franz, kafka, mqtt, nats, pgsql, redis and s3; brotli in clickhouse; x/net in etcd, httpserver, mqtt,
  prometheus and s3.

### Breaking changes

- **Go 1.27.5**: core requires Go 1.27.5 (was 1.27.4), and so does every provider module from its next
  release. Go 1.27.5's standard library fixes CVE-2026-97044, CVE-2026-97047, CVE-2026-97048,
  CVE-2026-97049, CVE-2026-97050 and CVE-2026-97053 (`net/http`, `net/http/httputil`, `mime/multipart`,
  `encoding/json`), which govulncheck reports as reachable from core and most providers. A consumer's
  `go get` of such a release raises the consumer's own `go` line.

## [v0.17.1] - 2026-12-07

### Module versions

Core only: no provider is released.

### Security

- **github.com/klauspost/compress**: upgraded from v1.18.6 to v1.18.7, fixing CVE-2026-63209 (denial of
  service via integer overflow; rated HIGH). It is an indirect dependency.
- **golang.org/x/net**: upgraded from v0.60.0 to v0.62.0, fixing CVE-2026-78661 (`x/net/html` denial of
  service via crafted HTML; rated HIGH). It is an indirect dependency. The upgrade also moves
  `golang.org/x/crypto` to v0.58.0, `golang.org/x/term` to v0.47.0, and `x/sync`, `x/sys` and `x/text`.

## [v0.17.0] - 2026-12-07

### Module versions

Core v0.17.0, and `provider/jwtprovider` v0.10.0 and v0.11.0. jwtprovider v0.10.0 (key-material
validation, verify-only providers, a `Refresh` fix) is tagged from `9aaa60e` and is its last release on
Go 1.26.5; v0.11.0 adds ML-DSA-44/65/87 signing and requires Go 1.27.4. Both require core v0.11.0 or
later. No other provider is released: their `[Unreleased]` sections carry the Go 1.27.4 requirement (and,
for `provider/httpserver`, the #145 doc-comment fix), which ships with each one's next release. They work
with core v0.17.0 at their current versions.

### Fixed

- dbx: `Changeset.Set` now rejects a string for a column whose type is a slice of a named byte type (and the
  reverse) on every Go toolchain. Built with Go 1.27, `reflect` allows that conversion and `Set` accepted it.

### Breaking changes

- **Go 1.27.4**: core now requires Go 1.27.4 (was 1.26.5), and so does every provider module from its
  next release. A consumer's `go get` of such a release raises the consumer's own `go` line (and with it
  their binaries' GODEBUG defaults). The move comes with `provider/jwtprovider`'s ML-DSA support (Go's
  `crypto/mldsa`). Core v0.16.0 is core's last release on Go 1.26, jwtprovider v0.10.0 is jwtprovider's,
  and each other provider's current tag is its last.

## [v0.16.0] - 2026-10-18

### Module versions

Core only: no provider is released. The providers are unchanged and work with core v0.16.0 at their
current versions. `provider/httpserver`'s `[Unreleased]` section carries a doc-comment fix only (#145),
which ships with its next release.

### Added

- `ShutdownContext()`, the context for destructors to pass to `Shutdown`/`Stop` calls: it is not
  cancelled when the destructors start, and its deadline is the shutdown timeout counted from the start of
  `Shutdown`, shared by all destructors. The timeout defaults to `DefaultShutdownTimeout` (5s); change it
  with `SetShutdownTimeout`, keeping it below the grace period of whatever stops the process
  (`docker stop`: 10s) (#145).

### Fixed

- The README, `docs/index.md`, the `provider/httpserver` `Start` example and the `application` and
  `httpserver-session` samples passed the application context to `Shutdown`/`Stop` in a destructor. That
  context is already cancelled when the destructors run, so the server gave up at once and dropped
  requests in flight on every graceful stop. They now pass `ShutdownContext()` (the provider example, whose
  module does not require this core yet, a `context.WithTimeout`). If your code has
  `server.Shutdown(app.GetContext())` (or `Stop`) in a destructor, replace the context with
  `blueprint.ShutdownContext()` (#145).

## [v0.15.0] - 2026-10-11

### Module versions

Released together with core v0.15.0; each requires core v0.15.0:

- `provider/nats` v0.11.0: an incomplete client certificate/key pair is rejected (#115); the new
  `JSProducerConfig.DrainTimeout` bounds the ack wait in `JSProducer.Disconnect` (#114, #127);
  methods no longer race `Disconnect` on `Conn` (#113); a nil receiver returns an error, with the
  new `ErrNilProducer`, and a missing `Logger` is tolerated, where both used to panic (#126, #134).
- `provider/httpserver` v0.11.0: an incomplete server certificate/key pair now fails `Validate()`
  (#128); `Start()` returns the new `ErrTLSNoCertificate` when TLS is enabled without a certificate
  (#135); an out-of-range port is reported with the new `ErrInvalidPort` (#141).
- `provider/prometheus` v0.11.0: the same three changes, through httpserver; it now requires
  `provider/httpserver` v0.11.0 (#128, #135, #141).
- `provider/clickhouse` v0.12.0, `provider/etcd` v0.12.0, `provider/franz` v0.11.0, `provider/kafka`
  v0.11.0, `provider/mqtt` v0.11.0, `provider/redis` v0.11.0, `provider/s3` v0.12.0 and
  `provider/smtp` v0.11.0: an incomplete client certificate/key pair is rejected (#115).

All of them include breaking changes; see each provider's changelog. etcd, httpserver, mqtt,
prometheus and s3 also carry the `golang.org/x/net` fix below. The other providers (hmacprovider,
htpasswd, jwtprovider, metrics, pgsql and sqlite) are unchanged and work with core v0.15.0 at their
current versions.

### Security

- **golang.org/x/net**: upgraded from v0.58.0 to v0.60.0, fixing CVE-2026-78669 (HTTP/2; rated HIGH), in the
  core module and in the etcd, httpserver, mqtt, prometheus and s3 providers, which list it. It is an indirect
  dependency. The other providers pick the fixed version up through core once they require this core release.

### Breaking changes

- `config/provider`: `EnvProvider.Get` and `GetKey` no longer allocate a nested pointer section that no
  variable writes to, unless a `default:` tag inside it sets a non-zero value, as `JsonProvider` does for
  absent JSON sections since v0.14.0. A variable that writes nothing (a field kind the provider does not
  parse, an invalid value, or the key of a section itself) does not count. Code that reads such a section
  without a nil check (it used to be allocated with zero values) must check for nil, or give the section a
  default (#107).
- `provider/tls`: with `tlsEnable`, `ClientConfig.ValidateEnabled()` now rejects a `tlsCert` without
  `tlsKey`, a `tlsKey` without `tlsCert`, and a key password (`tlsKeyPassword`,
  `tlsKeyPasswordEnvVar` or `tlsKeyPasswordFile`) without both, with the new
  `ErrTLSIncompleteKeyPair`. `TLSConfig()` ignores them, so the connection went without a client
  certificate. The clickhouse, etcd, franz, kafka, mqtt, nats, redis, s3 and smtp providers call
  `ValidateEnabled()` from their config validation, so they reject such a config when built with
  this core release, whether the provider or the application requires it: set both `tlsCert` and
  `tlsKey`, or remove the client certificate settings (#115).

### Added

- `provider/tls`: `ErrTLSIncompleteKeyPair`, returned by `ClientConfig.ValidateEnabled()` for an
  incomplete client certificate/key pair (#115).
- `provider/tls`: `ServerConfig.ValidateKeyPair()`, which returns `ErrTLSIncompleteKeyPair` for a
  `tlsCert` without `tlsKey`, a `tlsKey` without `tlsCert`, or a key password without both, with
  `tlsEnable`. `TLSConfig()` still ignores them; nothing in core calls the method, so core alone
  changes no behaviour. The httpserver provider calls it from `ServerConfig.Validate()` (see its
  CHANGELOG) (#128).

### Build

- The Makefile's `PROVIDERS` list is now derived from `provider/*/go.mod` instead of being written
  by hand. `make test` (and so CI) now also runs the `provider/prometheus` and
  `provider/jwtprovider` tests, which no automated run executed before, and `build-all`,
  `tidy-all`, `sbom`, `update-deps` and `tag-version` now act on those two modules as well.
  Maintainers: `make tag-version VERSION=…` now also tags `provider/prometheus` and
  `provider/jwtprovider`; a new provider module is covered without editing the Makefile; the targets
  that loop over the providers now fail with "no provider modules found" when the list is empty
  (make run from outside the repository root, or `PROVIDERS=` given), where `make test PROVIDERS=`
  used to run the core tests and no provider; and the Makefile now needs GNU make (#138).

### Fixed

- `config/provider`: `EnvProvider.Get` and `GetKey` no longer panic on a config struct with an unexported field
  (struct, pointer, or scalar with a `default:` tag or a matching variable) or an embedded field of an
  unexported type, and no longer panic on the NATS `JSConsumerConfig` and `StreamConfig`. Unexported fields are
  left alone, and so is an embedded pointer to an unexported type; the exported fields of an embedded struct
  value of an unexported type are now read, under the type name as prefix like any
  embedded struct. Unlike `JsonProvider`, fields tagged `json:"-"` (such as the NATS `Native` sections) are
  still read from the environment (#107).
- `config/provider`: a variable for a slice of anything but strings (for example the NATS `Native.BackOff`) is
  now ignored instead of panicking, and a variable named after a nested section itself (`APP_DATABASE=x`) no
  longer stops the section's fields (`APP_DATABASE_HOST`) from being read (#107).
- `config/provider`: `EnvProvider` and `JsonProvider` `Get`/`GetKey` no longer crash the process
  (`fatal error: stack overflow`) on a self-referential config type (`Next *Node` inside `Node`, or
  `A → *B → *A`), or on a cycle of pointers built into the destination. A nil section whose type already
  encloses it stays nil instead of being allocated without end: with `JsonProvider` always, with
  `EnvProvider` unless a variable under its key writes a value (`APP_NEXT_NAME`). A cycle is walked once.
  Configs without a recursive type are unaffected (#120).

## [v0.14.0] - 2026-10-08

### Module versions

Released together with core v0.14.0; each requires core v0.14.0:

- `provider/clickhouse` v0.11.0: cluster mode creates a replicated, shared migration log and rejects
  an existing node-local one (#98); TLS settings without `tlsEnable` are rejected (#116).
- `provider/nats` v0.10.0: `url` accepts a server list (#99); `tlsEnable` now requires TLS (#104);
  documented ping/drain defaults are applied and `Disconnect` drains gracefully (#105); TLS
  settings without `tlsEnable` are rejected (#110, #116).
- `provider/etcd` v0.11.0, `provider/franz` v0.10.0, `provider/kafka` v0.10.0, `provider/mqtt`
  v0.10.0, `provider/redis` v0.10.0, `provider/s3` v0.11.0: TLS settings without `tlsEnable` are
  rejected; s3 also rejects `tlsEnable` without `useSSL` (#116).
- `provider/smtp` v0.10.1: uses the shared core check; no behaviour change (#116).

All but smtp include breaking changes; see each provider's changelog. The other providers are unchanged and
work with core v0.14.0 at their current versions.

### Breaking changes

- `config/provider`: `JsonProvider.Get` and `GetKey` no longer allocate a nested pointer section
  that is absent from the JSON, unless a `default:` tag inside it sets a non-zero value. Code
  that reads such a section without a nil check (it used to be allocated with zero values)
  must check for nil, or give the section a default (#100).

### Added

- `provider/tls`: `ClientConfig.ValidateEnabled()` and `ErrTLSNotEnabled`, the check that TLS
  settings are not given without `tlsEnable` (which `TLSConfig()` would silently ignore). The
  clickhouse, etcd, franz, kafka, mqtt, nats, redis, s3 and smtp providers call it from their
  config validation (#116).
- `log.LogHostnameKey` (`"hostname"`), the field name `IncludeHostname` writes (#97).

### Fixed

- `log`: `IncludeHostname` now adds a `hostname` field to every line written by loggers built
  from the configuration (`Config.Logger()`, `Config.ModuleLogger()`, and `log.New()` /
  `log.NewWithComponent()` after `log.Configure()`). It was accepted but ignored. The default
  is `true`, so on upgrade JSON lines gain the field and the default pretty console output
  shows `hostname=...`; set `includeHostname: false` to keep the previous output. Code that
  adds its own `hostname` field should stop doing so, or disable the option, to avoid a
  duplicate key (#97).
- `config/provider`: `JsonProvider.Get` and `GetKey` no longer panic on a config struct with an
  unexported field of any kind (struct, pointer or scalar with a `default:` tag) or an embedded
  field of an unexported type, value or pointer (the pointer cases since v0.8.7, the others in
  earlier versions too). Fields tagged `json:"-"` are no longer given defaults or allocated
  (#100).

## [v0.13.0] - 2026-10-05

### Module versions

Released together with core v0.13.0:

- `provider/s3` v0.10.0 (requires core v0.11.0). `BucketInterface` gains methods, which breaks
  custom implementations; see its changelog.

The other providers are unchanged and work with core v0.13.0 at their current versions.

### Added

- `config.CheckRemovedKeys` rejects a config that still contains a removed or renamed key
  (dotted path, case-insensitive like `encoding/json`), naming the key and its replacement hint;
  new sentinels `config.ErrRemovedKey` and `config.ErrInvalidKeyPath` (#93).

## [v0.12.0] - 2026-09-28

> **Breaking release.** Most changes are bug fixes, but several change behaviour that existing
> code may rely on. Read "Breaking changes" below before upgrading. Providers released with it
> have their own breaking changes: `provider/redis` (TLS config), `provider/prometheus` (disabled
> server, default host), `provider/metrics` (config validation) and `provider/clickhouse`
> (record tag check, bound time zones); see their changelogs.

### Module versions

Released together with core v0.12.0:

- `provider/redis` v0.9.0 (requires core v0.12.0)
- `provider/hmacprovider` v0.10.0 (requires core v0.12.0 and `provider/redis` v0.9.0)
- `provider/clickhouse` v0.10.0 (requires core v0.12.0)
- `provider/pgsql` v0.10.0 (requires core v0.12.0)
- `provider/sqlite` v0.10.0 (requires core v0.12.0)
- `provider/prometheus` v0.10.0
- `provider/metrics` v0.9.0

The other providers are unchanged and work with core v0.12.0 at their current versions.

### Breaking changes

- **`provider/tls`: the mTLS `TLSAllowedDNSNames` check is fixed (security).** It was inverted:
  a client certificate with a listed DNS name was rejected, and one with any unlisted name was
  accepted. Deployments that happened to work with the inverted check will now reject clients
  whose certificates carry no listed name. Check `TLSAllowedDNSNames` against the SANs of your
  client certificates.
- **`provider/tls`: `ServerConfig.TLSConfig()` validates versions and ciphers even without
  certificates.** With `TLSEnable` set but no cert, key or CA, it used to return an empty
  `tls.Config` and accept anything. It now applies the TLS 1.3 minimum and returns an error for
  invalid `TLSMinVersion`/`TLSMaxVersion`/`TLSCipherSuites`. Version strings must be `"TLS12"` or
  `"TLS13"`; `"1.2"`/`"1.3"` (shown in earlier docs) are rejected.
- **`provider/kv`: TTL <= 0 now means "no expiry" in the memory store.** Previously
  `SetTTL(k, v, 0)` expired on the next read and keys written with `Set` could never be read
  back. Both are now kept until deleted, matching the Redis client. Code that used a zero TTL to
  store a throwaway value must delete it explicitly.
- **`callstack.CallStack.Run(false)`/`RunLinear(false)` return errors.** They return the callback
  errors combined with `errors.Join`; they used to always return nil. Callers that treated any
  non-nil result as fatal will now see destructor errors. Callbacks run on a snapshot taken
  without holding the lock, so concurrent `Run` calls are no longer serialized, and `IsCalling()`
  is only reliable when runs don't overlap.
- **Shutdown order in `Container.Run`.** On SIGINT/SIGTERM/SIGHUP the application context is now
  cancelled *before* destructors run (it used to be after). When the context is cancelled any
  other way, destructors now run before exit (they used to be skipped). Goroutines watching the
  context stop earlier, and destructors must not depend on the context still being live.
- **`Shutdown` no longer waits when a shutdown is already in progress.** A call made while the
  destructors are running returns immediately (nil `arg`) or logs the fatal error and exits at
  once (non-nil `arg`, e.g. `AbortFatal`), instead of blocking until they finish. This fixes the
  deadlock when a destructor calls `Shutdown`/`AbortFatal`. `Container.Run` still waits for an
  in-progress shutdown before exiting; code that called `Shutdown(nil)` from another goroutine and
  then exited must no longer rely on it waiting.
- **`utils/env` no longer caches.** `GetEnvVar`/`SetEnvVar` read and write the process environment
  directly, so changes made with `os.Setenv`/`os.Unsetenv` are now seen (they used to be ignored
  after the first read).
- **`dbx.Grid` caps rows by default.** A new `Grid` applies `dbx.DefaultMaxLimit` (1000):
  `Limit == 0` or a larger `Limit` now returns at most 1000 rows instead of the whole table. Call
  `WithMaxLimit(n)` to change the cap, or `WithMaxLimit(0)` to restore unlimited results.
- **`dbx.Grid` rejects search text when the type has no searchable fields** ("no searchable
  fields") instead of silently returning unfiltered rows.
- **`dbx.Grid` validates filter func results**: a `gohan` type (an expression or subquery, which
  was rendered as SQL instead of bound) or a map is rejected as "value is not valid", also inside a
  list; a typed slice such as `[]string` or `[]uuid.UUID` now becomes an `IN` list instead of being
  bound as a single value. Arrays, byte slices and `driver.Valuer`s (`uuid.UUID`,
  `pq.StringArray`, `json.RawMessage`) still bind as one value.
- **`dbx.Grid.WithMaxLimit` above `math.MaxInt64` and `WithTiebreaker` with an unmapped column**
  are configuration errors reported by both `ValidQuery` and `Build`.
- **`dbx.Grid` rejects `Offset`/`Limit` above `math.MaxInt64`** as a `GridError` (it used to fail
  later with `gohan.ErrInvalidLimit`).
- **`AbortFatal` after `Shutdown` exits with code 1** and logs the error; it used to exit with
  255 silently.
- **Environment-variable secrets are no longer cleared after `Fetch`** (`crypt/secure`,
  `provider/tls` key passwords). A second `Fetch` returns the same secret instead of an empty
  string. Clearing never removed the value from the process's initial environment block. If you
  relied on the variable being empty afterwards, unset it yourself.
- **`utils/fs.ReadString` trims `\r` and strips a leading UTF-8 BOM.** Secrets and passwords
  read from files (`PasswordFile`, `KeyFile`, TLS key password files, `CredentialFromFile`) lose
  a trailing `\r` or leading BOM they used to keep. A password that genuinely ends in `\r` will
  now differ.
- **`db`: `NewGrid` rejects grid fields whose alias is empty or `-`** (`json:"-"` or
  `json:",omitempty"` on a field tagged `grid:"sort"`, `"filter"` or `"search"`), as `dbx` already
  did. Such aliases are no longer mapped for non-grid fields. Give those fields an explicit json
  name or drop the `grid` tag.
- **`runtime`: struct tag parts are whitespace-trimmed.** `db:"id, auto"` now marks the field as
  auto (excluded from INSERT) and `grid:"sort, filter"` now enables filtering; before, the part
  after the space was silently ignored. Review tags written with spaces after commas.
- **`utils.NotNil` panics on typed nils**, including nil pointers, maps, slices, funcs, chans and
  interfaces wrapped in `any`. A nil slice or map passed to it now panics.
- **`utils/debug.GetStackTrace(0)` no longer includes `GetStackTrace` itself**; `skip` values 0
  and 1 both start at the caller. Frames under a user directory named `runtime/` are no longer
  dropped.
- **`utils/parallel.ForInt` waits for all iterations** before returning the first error (it used
  to return immediately while the other goroutines kept running), and returns nil for
  `to <= 0` instead of panicking.
- **`console.BgDefault` is 49** (default background); it was 39 (the foreground reset).
- **`runner.PeriodicRunner.Stop` after the parent context was cancelled returns nil once**
  instead of the "not running" error, and a normal stop no longer logs an ERROR.
- **`provider/ratelimiter`: `ShutdownWithContext` without `Start`** returns immediately, and a
  later `Start` is then a no-op.

### Added

- `dbx` keyset (cursor) pagination: `Repository.ListKeyset` and `Repository.QueryGridKeyset` return a
  `KeysetPage[T]` (items, next cursor, has-more) ordered by `KeysetKey`s (`KeyAsc`/`KeyDesc`).
  Cursors are opaque, versioned base64url, strictly validated, and tied to the table, key columns,
  directions and key types; string keys must be short and valid UTF-8, and on ClickHouse time keys
  must lie in 1900-01-01..2262-04-11. New errors `ErrInvalidCursor`, `ErrCursorTooLarge`,
  `ErrInvalidKeysetKey`, `ErrKeysetNotUnique`; new constants `MaxCursorBytes`, `MaxKeysetKeys`.
- `dbx.GridError.Is`: a `GridError` with the new `"cursor"` scope matches `ErrInvalidCursor`.
- `dbx.Grid.WithCaseInsensitiveSearch()`: grid search with `ILIKE` on PostgreSQL and ClickHouse
  (`LIKE` on SQLite), via gohan v0.3.0's fold helpers.
- `types/optional`: `Optional[T]`, a tri-state value (None / Null / Some) for PATCH bodies;
  `IsZero` lets `json:",omitzero"` omit absent fields.
- `types/jsoncol`: `JSON[T]`, a generic JSON column type (`driver.Valuer`/`sql.Scanner`) for
  PostgreSQL `json`/`jsonb` and SQLite `TEXT`; use `*JSON[T]` for nullable columns. `Scan` fails
  with `jsoncol.ErrScanType` for a source that is not `[]byte`, `string` or nil.
- `dbx.Changeset[T]` (`NewChangeset`, `Set`, `Changes`) and `dbx.SetOptional` build validated
  partial-update maps for `Repository.UpdateFields`, rejecting unknown columns (`ErrUnknownColumn`),
  auto columns (`ErrAutoColumn`) and lossy or ill-typed values (`ErrValueType`; the message names the
  column and types, never the value). `nil` is accepted only for pointer, interface, map and slice
  fields and NULL-style structs (`sql.NullString`, `sql.Null[T]`); `json.Number` values
  (`json.Decoder.UseNumber`) are parsed exactly.
- `dbx.Changes(old, new)` returns the non-auto columns whose values differ between two records, for
  load-modify-save updates (`ErrNilRecord` on nil input).
- `dbx.Grid.Conds` returns a grid query's WHERE conditions (filters and search, no sort or paging);
  `dbx.Repository.QueryGridWithCount` returns a grid page plus the total number of matching rows.
- `dbx.Repository.InsertIgnore` inserts with `ON CONFLICT [(cols)] DO NOTHING` and reports whether
  the row was inserted (PostgreSQL, SQLite).
- `dbx.Repository.UpdateReturning` and `UpsertReturning` return the rows as stored, via `RETURNING`
  (PostgreSQL, SQLite 3.35+); `UpsertReturning` returns `ErrNotFound` when the upsert resolves to
  `DO NOTHING` on an existing row.
- `dbx.Query[D]` / `dbx.QueryOne[D]` scan a gohan `SELECT` into a DTO type (joins, aggregates,
  projections); on a `RecordChecker` Querier (ClickHouse) `D` is checked first.
- `dbx.Repository.WithGroupedInserts` (opt-in) lets `Insert` take records that omit different
  `omitnil`/`omitempty` columns, grouping them into separate INSERTs (`DEFAULT VALUES` for records
  with no columns) inside one transaction; the default `Insert` and the ClickHouse batch path still
  return `gohan.ErrInconsistentOmit`.
- `dbx.RecordChecker`: optional Querier interface; `NewRepository` calls `CheckRecord` with the
  record type and fails with its error.
- `dbx.WithTxRetry`: runs a transaction and retries it with full-jitter backoff when it fails with a
  transient error (PostgreSQL serialization failure `40001` / deadlock `40P01`, SQLite
  `SQLITE_BUSY` / `SQLITE_LOCKED`). Retries happen only when the Querier implements the new
  `dbx.RetryClassifier` interface, which `SQLQuerier` implements (`SQLQuerier.IsRetryable`);
  inside an existing transaction it runs once and never retries.
- `dbx.GridQuery.Sort` (`[]dbx.SortField`, JSON `"sort"`): sort fields in precedence order, beside
  the `SortFields` map (which applies in alias order); the two cannot be combined, and a repeated
  field is rejected.
- `dbx.Grid.WithTiebreaker(cols...)`: appends a unique key to every grid query's `ORDER BY` so rows
  with equal sort values keep a stable order across `LIMIT`/`OFFSET` pages.
- `dbx.DefaultMaxLimit`.
- `kv.AtomicSetter` optional interface (`SetNX(k, v, ttl) (bool, error)`), implemented by
  `kv.NewMemoryKV()`.
- `runner.ErrAlreadyRunning` and `runner.ErrNotRunning` (same messages as before, now matchable
  with `errors.Is`).

### Changed

- Bumped `gohan` to v0.3.0 (adds `ContainsFold`/`HasPrefixFold`/`HasSuffixFold`).
- `RegisterDestructor` called during or after `Shutdown` is a no-op (it used to panic).
- `types/duration`: package doc no longer refers to goauth.

### Fixed

- **Security** `provider/tls`: the mTLS `TLSAllowedDNSNames` check was inverted. A client
  certificate whose DNS name was in the list was rejected, and one with any name not in the list
  was accepted.
- `provider/tls`: `ServerConfig.TLSConfig()` applies and validates `TLSMinVersion`,
  `TLSMaxVersion` and `TLSCipherSuites` (and the TLS 1.3 minimum) when TLS is enabled without
  cert, key or CA files. It used to return an empty `tls.Config`.
- `provider/kv`: memory KV `Get` deleted expired keys under a read lock (data race, could crash
  with a concurrent map write).
- `provider/kv`: keys stored with `Set` or a TTL <= 0 were unreadable. TTL <= 0 now means no
  expiry in `Get` and `Prune`, matching Redis.
- `provider/kv`: `Prune` could delete a key re-set with a fresh TTL while pruning.
- `Shutdown` now logs errors returned by destructors.
- A destructor calling `RegisterDestructor`, `Shutdown` or `AbortFatal` no longer deadlocks.
- `db`: grid specs were cached by bare type name, so two structs with the same name in different
  packages (or two anonymous structs) shared one spec; the cache is now keyed by type.
- `RegisterDestructor` after `Shutdown` no longer panics; data race between
  `RegisterDestructor`/`GetDestructorManager` and `Shutdown`.
- `Container.Run` runs registered destructors when the application context is cancelled.
- `AbortFatal` after `Shutdown` logs the error and exits 1 instead of exiting 255 silently.
- `Container.Run` doc-comment example now compiles.
- `runner.PeriodicRunner` no longer logs an ERROR "context canceled" on `Stop` or parent
  cancellation; data race between `Start` and `Stop` (`Stop` could return nil while still
  running, or block forever); `Stop` returns nil after a parent-context stop and no longer leaks
  a goroutine when its context expires.
- `console`: `BgDefault` is 49 (default background); it was 39, the foreground reset.
- `db/migrations`: progress output no longer garbles migration names or errors containing `%`.
- `utils/parallel`: `ForInt` waits for all goroutines before returning the first error, and
  returns nil for `to <= 0` instead of panicking.
- `utils/fs`: `ReadString` trims `\r` (CRLF files) and strips a leading UTF-8 BOM, so secret
  files edited on Windows work.
- `utils`: `NotNil` panics on typed nil pointers, maps, slices, funcs, chans and interfaces.
- `dbx`: `GridQuery.Page` no longer overflows on a huge page number; the offset saturates.
- `utils/str`: `DumpJSON` no longer indents continuation lines by an extra space.
- `utils/debug`: `GetStackTrace` filters only Go runtime frames (user paths containing
  `runtime/` are kept) and never includes its own frame.
- `types/threadsafe`, `types/collections`: a zero-value `Map` no longer panics on `Set`/`Add`.
- `provider/ratelimiter`: `NewRateLimiter(nil)` uses `NewConfig()` defaults instead of
  panicking; `ShutdownWithContext` returns immediately if `Start` was never called.

## [v0.11.1] - 2026-09-28

### Module versions

Released together with core v0.11.1 (each requires core v0.11.1):

- `provider/pgsql` v0.9.1
- `provider/sqlite` v0.9.1

### Changed

- Bumped `gohan` to v0.2.0. It adds a stricter guard: `dbx.Repository.Delete`/`Update` with a
  column-free condition (for example `gohan.Raw("1=1")`) now fails with `gohan.ErrNoWhere`; to
  affect every row deliberately, run `repo.Exec(ctx, gohan.Delete(table).All())` (or
  `gohan.Update(table).…All()`).

## [v0.11.0] - 2026-09-27

> **Breaking release.** No exported API was removed, but the SQL-injection fix in the
> legacy `db` package changes how queries are rendered, and some existing code will fail at run
> time after upgrading. Read "Breaking changes" below before upgrading.

### Module versions

Released together with core v0.11.0 (each requires core v0.11.0):

- `provider/clickhouse` v0.9.0
- `provider/etcd` v0.10.0
- `provider/franz` v0.9.0
- `provider/hmacprovider` v0.9.0
- `provider/htpasswd` v0.9.0
- `provider/httpserver` v0.10.0
- `provider/jwtprovider` v0.9.0
- `provider/kafka` v0.9.0
- `provider/mqtt` v0.9.0
- `provider/nats` v0.9.0
- `provider/pgsql` v0.9.0
- `provider/s3` v0.9.0
- `provider/smtp` v0.10.0
- `provider/sqlite` v0.9.0

`provider/metrics`, `provider/prometheus` and `provider/redis` are unchanged.

### Breaking changes

- **`db`: values in goqu queries are now bound, not inlined.** `db.Exec`, `Fetch`, `FetchOne`,
  `FetchRecord`, `FetchByKey`, `FetchWhere`, `Exists`, `Count`, `Delete`, `DeleteWhere` and
  `DeleteByKey`, and the `db.Repository` methods built on them, now render goqu datasets with
  `Prepared(true)`. The placeholder style comes from the dataset's goqu dialect, so on
  PostgreSQL the dataset **must use a registered dialect**:
  - Queries from `repo.SqlSelect()`/`repo.SqlDelete()` are unaffected: they use the client's
    dialect (`pgx`, registered by `provider/pgsql`).
  - Datasets built with `goqu.From(...)`, `goqu.Select(...)`, or
    `goqu.Dialect("postgres")` without importing `github.com/doug-martin/goqu/v9/dialect/postgres`,
    fall back to goqu's default dialect and render `?` placeholders, which PostgreSQL rejects.
    Build them from `repo.SqlSelect()`/`repo.SqlDelete()` or `goqu.Dialect("pgx")` instead.
    `db.Update` and `db.Do` already bound values, so they already had this requirement.
  - Values PostgreSQL cannot type from context now fail. For example, a bound integer in a select
    list or inside `SUM(CASE WHEN … THEN 1 …)` is sent as text (`function sum(text) does not
    exist`). Use `goqu.L("1")` for such constants.
  - A single statement is limited to 65535 bound values, which affects very large `IN` lists.
- **`db.DeleteWhere` and `provider/clickhouse`'s `DeleteWhere` refuse an empty map** with
  `ErrInvalidParameters`. Previously, in the legacy `db` package, a non-nil empty map deleted
  every row.
- **Column names are validated.** Column names passed to the `db` helpers and the
  `Fetch*`/`Exists`/`CountWhere`/`Delete*` repository methods (legacy `db` and
  `provider/clickhouse`) are rejected with `db.ErrInvalidIdentifier` if they contain `"`, `\` or
  NUL.
- **`provider/clickhouse`: backslashes in values are escaped.** ClickHouse treats `\` as an escape
  character in string literals. Blueprint now sends it literally, so a value such as `a\nb` is
  stored as those four characters instead of `a`, a newline, and `b`. Rows written by earlier
  versions keep what ClickHouse stored at the time. If you rely on the old behaviour, compare
  those rows explicitly.
- **Dependency:** the core module now requires `github.com/oddbit-project/gohan` (v0.1.0). The Go
  version stays 1.26.5.

### Added

- **`SECURITY.md`**: vulnerabilities are reported through GitHub private vulnerability
  reporting (now enabled on the repository).
- **`dbx` is built on the new standalone module `github.com/oddbit-project/gohan` (v0.1.0)**: a
  SQL query builder where values are always bound and identifiers are always quoted and escaped
  by construction, so the normal API cannot reintroduce SQL injection the way goqu's inlined
  rendering did (fixed in v0.11.0). It supports
  `SELECT`/`INSERT`/`UPDATE`/`DELETE`, joins, CTEs, `UNION`/`UNION ALL`, and ClickHouse-specific
  clauses (`FINAL`, `SAMPLE`, `ARRAY JOIN`, `PREWHERE`, `SETTINGS`) across the PostgreSQL, SQLite
  and ClickHouse dialects. `SelectBuilder.IsCompound()` reports whether a builder has UNION
  members, for callers (like `dbx.Grid`) that need to reject or wrap a compound base query.
  ClickHouse's value check recurses into pointers/interfaces and accepts `fmt.Stringer` values,
  and rejects a `database/sql/driver.Valuer` nested inside a slice/pointer/interface argument
  (`ErrUnsafeValue`) unless it is also a `Stringer`, matching what `clickhouse-go` actually calls
  `Value()` on; a top-level nil pointer `Valuer` is bound as `NULL` instead of reaching the
  driver, where it previously panicked. `Not`/`Or` of a trivially true/false condition (e.g.
  `Not(Or())`) is now recognized by the `DELETE`/`UPDATE` no-WHERE guard, not just a bare
  `And()`/empty `NotIn`. See [docs/db/gohan.md](docs/db/gohan.md).
- **`dbx`**: typed generic repositories (`dbx.Repository[T]`) built entirely on `gohan`, with a
  `database/sql` adapter (`dbx.FromClient`), a transaction helper (`dbx.WithTx`), and a
  data-grid system (`dbx.Grid[T]`) restricted to fields a struct explicitly flags with
  `grid:"sort"`/`"filter"`/`"search"`. Every call takes a `context.Context`; `dbx.ErrNotFound` is
  an alias for `sql.ErrNoRows`. `Grid.Build` rejects a `UNION`/`UNION ALL` base query outright
  (`SelectBuilder.IsCompound()`) instead of silently filtering only its first member. See
  [docs/db/dbx.md](docs/db/dbx.md) and [docs/db/migrating-to-dbx.md](docs/db/migrating-to-dbx.md)
  for a full `db`/goqu migration mapping.
- **`provider/clickhouse`: `Client.Querier()`** — returns a `dbx.Querier`/`dbx.BatchInserter`
  bound to the client's native ClickHouse connection, so `dbx.Repository[T]` can run against
  ClickHouse without `database/sql` (which ClickHouse's driver doesn't use). `InsertBatch` fails
  with `gohan.ErrInconsistentOmit`, instead of silently building the wrong batch, when rows
  disagree on which columns they omit.

### Fixed

Found while enabling golangci-lint; see each provider's CHANGELOG for details.

- `provider/httpserver` session store returns decryption errors
  ([#87](https://github.com/oddbit-project/blueprint/issues/87)); `provider/jwtprovider` no longer
  discards derived public-key errors ([#88](https://github.com/oddbit-project/blueprint/issues/88));
  `provider/htpasswd` `Write` reports flush errors; `provider/smtp` rejects an invalid `To` address.
- Samples: `pgsql_migrations` and `ch-migrations` check errors they ignored; the `nextjs-api-demo`
  delete handler returns 404 when the user does not exist instead of always reporting success.

### Changed

- **`log.LogContextKey`** is now a value of an unexported type instead of the string `"logger"`,
  so it cannot collide with other packages' context keys. Code that uses `log.LogContextKey`
  keeps working; code that stored or read the logger with the literal string `"logger"` must use
  `log.LogContextKey`, `log.FromContext` or `(*log.Logger).WithContext` instead.
- **golangci-lint in CI**: a `lint` workflow runs golangci-lint v2.14.0 (standard linters, config
  in `.golangci.yml`) on the core module and every provider module; all existing findings were
  fixed.

- **`make test`/`make test-all` now run `provider/sqlite`'s tests** as part of the provider test
  loop.

### Release order

`provider/clickhouse` (non-test) now imports `dbx`/`gohan`, so releasing it requires a core
version that contains them — `make tag-version VERSION=…` alone is not enough, since it tags
core and every provider at the same commit while each provider's `go.mod` still requires the
prior core version via a `replace`-shadowed `require` (ignored by consumers, not by the tag). The
release order for this change is: **1.** tag `gohan` first, in its own repository, if this
release depends on a new `gohan` version; **2.** tag core (`git tag vX.Y.Z`); **3.** bump the
core `require` in `provider/clickhouse`, `provider/pgsql` and `provider/sqlite`'s `go.mod` to
that version (`go get github.com/oddbit-project/blueprint@vX.Y.Z` in each, or `make update-deps
VERSION=vX.Y.Z`); **4.** tag the providers. `sqlite` is now included in the Makefile's
`PROVIDERS` list, so `tag-version`, `sbom`, `update-deps`, `build-providers` and
`tidy-providers` already cover it. See
[docs/release-process.md](docs/release-process.md#gohandbx-release-order).

## [v0.10.3] - 2026-09-21

### Fixed

- **`threadpool`: `Stop()` no longer discards queued jobs.** It cancelled the
  workers' context and returned, so anything accepted but not yet started was
  dropped with no error and no signal to the caller — who had every reason to
  believe the work was handed over. The documentation already described the
  behaviour this restores ("after they complete their current jobs"). Workers
  now finish the queue before exiting, and run those jobs on a context that is
  still live rather than one already cancelled.

### Added

- **`threadpool.ThreadPool.StopWithContext(ctx)`** — `Stop` with a bound, for a
  shutdown that cannot be open-ended. It drains like `Stop`, and on the
  context's expiry cancels the workers, abandons the queue and returns
  `ctx.Err()` without waiting for a job that ignores its own context.
- **`threadpool.WorkerGroup.Drain()`** — the graceful counterpart to `Stop()`
  at the group level.

### Changed

- **`ThreadPool` guards its worker group with a mutex, and a stop claims it in
  one step.** `Stop` previously cleared the field only after the workers had
  gone, so for the length of a shutdown a dispatch still saw a live pool and was
  accepted into a queue that, on the `StopWithContext` deadline path, nobody
  would read again. `Start`, `Stop`, `StopWithContext` and the accessors now
  agree on one lock. No regression test: with the drain above, a job accepted in
  that window is run anyway, and on the hard-cancel path an accepted job is
  abandoned by contract — so the change is not observable from outside, and a
  test asserting otherwise would be asserting something the contract does not
  promise.

### Documentation

- `docs/threadpool/threadpool.md`: `Stop` semantics, `StopWithContext`, and a
  note that `Dispatch` panics on a stopped pool while `DispatchWithContext`
  reports `ErrPoolNotStarted` — the difference that matters on any path which
  can race a shutdown.

## [v0.10.2] - 2026-09-20

### Security

- **google.golang.org/grpc**: pinned to v1.83.2 instead of v1.84.0. The denial of service via malformed RPC requests
  (CVE-2026-84445) is fixed in 1.82.2 and 1.83.2 but not in the 1.84 line, so v0.10.1 -- which upgraded to v1.84.0 --
  still carried it. Use this release rather than v0.10.1.

### Module Version Updates

Every provider module is patch-released against this core version, so that a consumer pinning a provider alone also
gets the fixed dependencies: `clickhouse` v0.8.4, `etcd` v0.9.1, `franz` v0.8.5, `hmacprovider` v0.8.3, `htpasswd`
v0.8.3, `httpserver` v0.9.4, `jwtprovider` v0.8.3, `kafka` v0.8.4, `metrics` v0.8.2, `mqtt` v0.8.2, `nats` v0.8.3,
`pgsql` v0.8.3, `prometheus` v0.9.3, `redis` v0.8.2, `s3` v0.8.3, `smtp` v0.9.1, `sqlite` v0.8.3.

## [v0.10.1] - 2026-09-20

### Security

- **golang.org/x/crypto**: upgraded from v0.53.0 to v0.57.0, fixing an authentication bypass in
  `golang.org/x/crypto/ssh` where source-address restrictions on an authorized key were not enforced
  (CVE-2026-56854).
- **google.golang.org/grpc**: upgraded from v1.82.1 to v1.84.0, fixing CVE-2026-84304. Pulled in indirectly through
  the etcd client and OpenTelemetry. This does **not** fix CVE-2026-84445, which is not fixed in the 1.84 line; see
  v0.10.2.

Every provider module is upgraded to the same versions; the provider modules are tagged after this release.

## [v0.10.0] - 2026-09-20

### Added

- **`db/migrations`: `Substitute(src, vars)`** wraps any `Source` and replaces `${name}` in each migration as it is read, so a deployment-specific identifier -- an application role, a schema, a tablespace -- can appear in DDL that is otherwise fixed. The recorded `SHA2` stays the template's while `contents` records what actually ran; any unresolved placeholder -- including a name the substitution does not recognise, or one whose value is empty -- is `ErrMissingVar`; `$1` parameters and `$$`-quoted delimiters are untouched. See [Substituted Source](docs/db/migrations.md#substituted-source).

### Fixed

- **Migration managers (`pgsql`, `clickhouse`, `sqlite`)**: `MigrationExists()` failed on every call, making `RunMigration()` and `RegisterMigration()` unusable and `ErrMigrationNameHashMismatch` unreachable; `Run()` ignored the error from listing applied migrations and re-ran every migration when that lookup failed; a migration that ran but could not be registered returned a raw error instead of `ErrRegisterMigration`; and both `pgsql` and `clickhouse` left rows of a pre-module migration table invisible after an upgrade, re-running every historical migration. See the provider changelogs.

### Security

- **Go 1.26.5**: Upgraded from Go 1.26.3, fixing an Encrypted Client Hello privacy leak in `crypto/tls`
  (GO-2026-5856), unescaped input in `net/textproto` errors (GO-2026-5039), quadratic candidate hostname parsing in
  `crypto/x509` (GO-2026-5037), quadratic `WordDecoder.DecodeHeader` in `mime` (GO-2026-5038) and a root escape via
  symlink in `os` (GO-2026-4970). The first three are reachable from provider code paths that perform a TLS handshake
  or verify a certificate.
- **google.golang.org/grpc**: Upgraded from v1.81.1 to v1.82.1, fixing xDS RBAC and HTTP/2 vulnerabilities
  (GHSA-hrxh-6v49-42gf). Pulled in indirectly through the etcd client and OpenTelemetry.
- **golang.org/x/text**: Upgraded from v0.38.0 to v0.40.0, fixing an infinite loop on invalid input (GO-2026-5970).

### Build

- **Provider module dependencies refreshed**: every provider module's `go.mod` had drifted from the graph the
  workspace actually builds; `go mod tidy` brings them in line with core v0.9.0, notably `testcontainers-go` v0.38.0 →
  v0.43.0, `zerolog` v1.34.0 → v1.35.1, `go.step.sm/crypto` v0.73.0 → v0.84.1 and `golang.org/x/crypto` v0.51.0 →
  v0.53.0.
- **`provider/prometheus` builds outside the workspace again**: it required `provider/httpserver` v0.8.5, whose
  `ServerConfig` predates the `ServerName` field the provider reads, so `go build` failed for anyone consuming the
  published module. It now requires core v0.9.0 and `provider/httpserver` v0.9.3.

### Module Version Updates

Provider modules are versioned independently and are tagged after this release, as they depend on it:

- **`provider/pgsql` v0.8.2**, **`provider/sqlite` v0.8.2**, **`provider/clickhouse` v0.8.3**: migration manager fixes
  -- see the fixed entry above and each provider's `CHANGELOG.md`. The ClickHouse release needs a manual repair on an
  installation upgraded by an earlier version; see
  [Repairing a table upgraded before this fix](docs/db/migrations.md#repairing-a-table-upgraded-before-this-fix).
- **`provider/etcd` v0.9.0**: fixes `Lock.TryLock()` reporting a free lock as held; `WithTTL` is no longer needed to
  make it reliable. Requires this release.
- **`provider/prometheus` v0.9.2**: builds outside the workspace again; dependency updates only otherwise.

## [v0.9.0] - 2026-07-27

### Breaking Changes

- **`provider/tls` now honours `TLSInsecureSkipVerify` when no CA, certificate or key is configured.** `TLSConfig()`
  short-circuited to an empty `tls.Config` in that case, so a configuration of `tlsEnable: true` +
  `tlsInsecureSkipVerify: true` with no CA **still verified the server certificate**. That was the bug — self-signed
  servers could not be used without also supplying a CA bundle — but the fix means such a deployment stops verifying
  certificates after upgrading, where it silently verified them before.

  This affects every consumer of `tls.ClientConfig`: `provider/clickhouse`, `provider/etcd`, `provider/franz`,
  `provider/kafka`, `provider/mqtt`, `provider/nats`, `provider/s3` and `provider/smtp`. Audit any deployment that
  sets `tlsInsecureSkipVerify` without a CA; if verification was actually wanted, drop the flag and configure `tlsCa`.

### Fixed

- **Data race in `log`**: `Config.Logger()` wrote the process-wide `zerolog.TimeFieldFormat` and
  `zerolog.CallerSkipFrameCount` as a side effect of building a logger, while every goroutine emitting a log line
  reads them. Building a logger from a `Config` — or calling `Configure()` — while other goroutines were logging was a
  data race, reported by `-race` in the `runner` test suite. Those settings are now applied only by `Configure()`,
  which is documented as startup-only, and the caller skip count uses zerolog's per-logger
  `CallerWithSkipFrameCount` instead of the global. `log.New()` was never affected.

  A logger built from a configuration that is never passed to `Configure()` now formats timestamps with zerolog's
  default layout (RFC3339) rather than the configuration's `TimeFormat`; the caller and level behaviour is unchanged.

- **`caller` field pointed at the logging wrapper**: with `IncludeCaller` enabled, `LogCallerSkipFrames` was one frame
  short, so every entry reported `log/logger.go` instead of the code that called `Info`/`Error`/etc. The default is now
  3. Applications that raised `CallerSkipFrames` to compensate should lower it by one.

### Added

- **`types/duration` package**: a JSON-friendly `duration.Seconds` type (defined `int64` of whole seconds) that serializes as a plain integer, matching the OAuth/OIDC `expires_in` convention. Includes constructors `Minutes`/`Hours`/`Days`/`FromStd`, and `Std()`/`IsPositive()`/`String()` helpers for stdlib interop.

### Build

- **Integration test targets**: `make test-integration`, `test-all`, `test-providers` and `test-db` now pass
  `-tags=integration` (overridable with `INTEGRATION_TAGS`), so the build-tag-gated suites in `db` and `provider/etcd`
  actually run. Adds a `make test-etcd` target.
- **Provider requirements refreshed**: the core module's `require` entries for the provider modules were behind their
  released tags, in one case incompatibly — `provider/prometheus v0.8.0` does not compile against the `httpserver`
  version selected alongside it, so `go build ./...` failed for anyone building the core module outside this
  repository's workspace. Every provider is now required at its latest release, notably `provider/httpserver` v0.8.5 →
  v0.9.3 and `provider/prometheus` v0.8.0 → v0.9.1.
- **Dependencies tidied**: `go.mod`/`go.sum` had drifted from the module's actual imports. Tidying picks up the
  versions the module graph already selects, notably `testcontainers-go` v0.38.0 → v0.43.0 (matching the version the
  workspace unified on), `minio-go/v7` v7.0.95 → v7.2.1, `zerolog` v1.34.0 → v1.35.1, `go.step.sm/crypto` v0.73.0 →
  v0.84.1, `golang.org/x/crypto` v0.51.0 → v0.53.0 and `golang.org/x/net` v0.54.0 → v0.56.0. No dependency moved below
  the versions pinned for the v0.8.7 security fixes.

### Module Version Updates

Provider modules are versioned independently and are tagged after this release, as they depend on it:

- **`provider/smtp`**: TLS configuration support, conversation timeout, and fixes for `From`/`Bcc`, the default
  authentication type, and credentials silently going unused. Requires this release for `types/duration` and for the
  `provider/tls` fix above. Includes breaking changes — see `provider/smtp/CHANGELOG.md`.
- **`provider/kafka`**, **`provider/nats`**: changelog and dependency updates only.

## [v0.8.7]

### Security

- **Go 1.26.3**: Upgraded from Go 1.24.7, fixing 15 stdlib vulnerabilities including XSS in `html/template`, DoS in `net/http` (HTTP/2), panics in `crypto/x509`, and parsing issues in `net/url` and `net/mail`.
- **github.com/jackc/pgx/v5**: Upgraded from v5.7.5/v5.7.6 to v5.9.2.
- **golang.org/x/net**: Upgraded from v0.48.0 to v0.54.0, fixing HTTP/2 infinite loop DoS (GO-2026-4918).
- **github.com/quic-go/quic-go**: Upgraded from v0.54.1 to v0.59.1, fixing HTTP/3 QPACK header expansion DoS (GO-2025-4233).
- **go.opentelemetry.io/otel**: Upgraded from v1.39.0 to v1.43.0, fixing baggage header amplification DoS (CVE-2026-29181).
- **go.opentelemetry.io/otel/sdk**: Upgraded from v1.39.0 to v1.43.0, fixing PATH hijacking on macOS/BSD (CVE-2026-24051, CVE-2026-39883).
- **filippo.io/edwards25519**: Upgraded from v1.1.0 to v1.1.1, fixing incorrect `MultiScalarMult` results (CVE-2026-26958).

### Fixed

- **provider/tls**: Fixed `%q` format verb on `uint16` TLS version values that became a build error under Go 1.26.3 stricter vet checks.

## [v0.8.6]

### Fixed

- **Argon2 config validation in `crypt/hashing`**: invalid Argon2 parameters now return `ErrInvalidConfig` instead of panicking or producing hashes with unsafe zero-value settings.
- **Credential state handling in `crypt/secure`**: updating a credential from empty to non-empty now restores the stored secret correctly instead of leaving the credential permanently marked empty.
- **Credential lifecycle safety in `crypt/secure`**: calling `Update()` after `Clear()` now returns `ErrCredentialCleared` instead of crashing with a nil-pointer panic.
- **Base64 token input validation in `crypt/token`**: negative byte lengths now return `ErrInvalidByteLength` instead of panicking.
- **Shutdown skips destructors on fatal error**: `Shutdown()` now runs registered destructors before calling `log.Fatal()`, ensuring cleanup always executes regardless of shutdown reason.
- **Startup failure bypasses destructor cleanup**: `Container.Run()` now calls `AbortFatal()` instead of `Terminate()` when a `RuntimeFn` returns an error, ensuring destructors registered by earlier startup steps are properly invoked.
- **CSRF protection silent no-op without session**: `CSRFProtection()` middleware now returns 403 instead of passing through when no session is available on unsafe HTTP methods.
- **ServerConfig.Validate() loses default server name**: `Validate()` now writes the default server name back to the config struct instead of a local variable.
- **Integration tests run without Docker**: `db/integration_testcontainers_test.go` now has `//go:build integration` tag to prevent failures during plain `go test ./...`.
- **runner: Stop() goroutine leak on timeout**: `Stop()` no longer resets status before the goroutine exits, preventing concurrent `Start()` from launching a second goroutine while the first is still running.
- **runner: NewUpdater accepts invalid inputs**: `NewUpdater()` now validates interval, function, and logger parameters, returning an error instead of panicking at runtime. Signature changed to `(*PeriodicRunner, error)`.
- **threadpool: worker counter uses mutex on hot path**: `Worker.requestCounter` replaced with `atomic.Uint64`, removing per-job mutex overhead. `WorkerGroup.RequestCount()` simplified to sequential iteration.
- **threadpool: dispatch methods don't check if pool is started**: `Dispatch()` panics, `TryDispatch()`/`DispatchWithTimeout()` return false, and `DispatchWithContext()` returns `ErrPoolNotStarted` when the pool has not been started.
- **Config default validation**: `config/provider/env` and `config/provider/json` now return `config.ErrInvalidDefault` when a `default:` tag cannot be parsed into the target field type instead of silently leaving zero values in place.
- **Nested pointer config loading**: `config/provider/env` now allocates and fills nested `*struct` fields during recursive env loading, including applying nested defaults.
- **Nested pointer JSON defaults**: `config/provider/json` now applies defaults recursively through nested `*struct` fields instead of skipping pointer-backed sub-configs.

### Added

- **Explicit file-or-string helper**: `config.StrOrFileIfExists()` reads any existing regular file path, including plain relative paths, while preserving the original `StrOrFile()` behavior for existing callers.

## [v0.8.5]

### Added
- **runner** (/runner): a simple manager for periodic tasks with configurable intervals and error handling

### Fixed

- **batchwriter**: Fixed flush goroutine race where `Stop()` could return while flush operations were still in progress
- **batchwriter**: Fixed `drainAndStop()` premature exit that could lose buffered records during shutdown
- **types/collections**: Fixed missing `defer` on mutex unlock in `Map` operations that could deadlock on panic
- **runner**: Added panic recovery in `PeriodicRunner` to prevent application crash from user-supplied function panics

## [v0.8.4]

### Changed

- **db.Repository**: Changed ```Insert()``` interface to remove variadic lists; existing code may require migration


### Removed
- **db.Repository**: Removed helper function ```ToAnySlice()```

## [v0.8.3]

### Changed

- **CI/CD**: SBOM generation now triggers on version tags and attaches artifacts to GitHub releases
    - CycloneDX JSON SBOMs for core module and all providers
    - Trivy vulnerability scan report included in release assets

## [v0.8.2]

### Added

- **PIN Generation** (crypt/pin) - Cryptographically secure PIN generation and comparison
    - Numeric PIN generation using `crypto/rand` for secure randomness
    - Alphanumeric PIN generation with uppercase letters and digits
    - Auto-formatting with dashes every 3 characters for readability
    - Constant-time comparison functions to prevent timing attacks
    - Case-insensitive alphanumeric comparison support

## [v0.8.0] - Core Framework + Module Independence

### Module Version Matrix

This release introduces independent module versioning. Initial module versions:

| Module                | Version | Status   | Notes                                   |
|-----------------------|---------|----------|-----------------------------------------|
| provider/kafka        | v0.8.0  | ✅ Stable | Message streaming and processing        |
| provider/nats         | v0.8.0  | ✅ Stable | Lightweight messaging                   |
| provider/mqtt         | v0.8.0  | ✅ Stable | IoT messaging protocol                  |
| provider/redis        | v0.8.0  | ✅ Stable | Caching and key-value storage           |
| provider/s3           | v0.8.0  | ✅ Stable | Object storage with multi-cloud support |
| provider/etcd         | v0.8.1  | ✅ Stable | Distributed coordination                |
| provider/pgsql        | v0.8.0  | ✅ Stable | PostgreSQL database operations          |
| provider/clickhouse   | v0.8.0  | ✅ Stable | Analytics database                      |
| provider/httpserver   | v0.8.1  | ✅ Stable | HTTP server with security features      |
| provider/metrics      | v0.8.0  | ✅ Stable | Application metrics collection          |
| provider/smtp         | v0.8.0  | ✅ Stable | Email functionality                     |
| provider/htpasswd     | v0.8.0  | ✅ Stable | HTTP basic authentication               |
| provider/hmacprovider | v0.8.0  | ✅ Stable | HMAC authentication                     |
| provider/jwtprovider  | v0.8.0  | ✅ Stable | JWT authentication and session tracking |

### Core Framework Changes

### Breaking Changes

- **Modular Architecture**: Blueprint is now organized as a modular framework using Go modules with rewrite rules
    - Each provider is now a separate Go module for independent versioning and reduced dependencies
    - **Backward Compatible**: All existing imports continue to work without changes
    - **New Installation**: Users can now install only the providers they need

### Added

- **Modular Provider System**:
    - 14 independent provider modules: kafka, nats, mqtt, redis, s3, etcd, pgsql, clickhouse, httpserver, metrics, smtp,
      htpasswd, hmacprovider, jwtprovider
    - Go workspace support with `go.work` for development
    - Independent semantic versioning for each provider
    - Selective dependency installation

### Changed

- **Build System**: Updated Makefile with targets for modular builds and testing
- **CI/CD**: Enhanced GitHub Actions workflows for multi-module SBOM generation
- **Documentation**: Updated all documentation to reflect modular architecture and installation methods

### Technical Details

- Uses Go module rewrite rules for seamless backward compatibility
- Zero runtime overhead - redirects happen at build time
- Each provider can be updated independently
- Workspace-based development for contributors

## [v0.7.0]

### Added

- **S3 Provider** (provider/s3) - Complete S3-compatible storage integration
    - Multi-cloud support for AWS S3, MinIO, DigitalOcean Spaces, Backblaze B2
    - Comprehensive bucket and object operations with automatic multipart uploads
    - Advanced features: range downloads, presigned URLs, metadata management
    - Security features: TLS/SSL encryption, secure credential handling
    - Performance optimizations: configurable HTTP connection pooling, concurrent operations, smart timeouts
    - Complete CLI sample application (samples/s3-client) with comprehensive examples
    - Full documentation with integration examples and troubleshooting guide
    - Docker Compose setup for easy MinIO testing and development

- **ThreadPool FuncRunner** (threadpool/FuncRunner) - Function wrapper utility
    - Simple wrapper to convert `func(ctx context.Context)` into Job interface
    - Enables dispatching regular functions to threadpool for concurrent execution
    - Comprehensive test suite with performance benchmarks and integration tests

- **ETCD Client Provider** (provider/etcd) - Distributed coordination and configuration management
    - Complete etcd v3 client implementation with TLS support
    - Distributed locking mechanism with lease management and automatic renewal
    - Configuration storage and retrieval with watch functionality
    - Integration tests with testcontainers for reliable testing
    - Sample application demonstrating etcd usage patterns
    - Comprehensive documentation with usage examples

- **mTLS Support** - Mutual TLS authentication for enhanced security
    - Complete mTLS implementation for HTTP server with client certificate validation
    - Certificate generation utilities and sample applications
    - Comprehensive mTLS documentation with security best practices
    - Sample applications demonstrating client and server mTLS configurations

- **Testcontainers Integration** - Modern test infrastructure
    - Migration from Docker Compose to Testcontainers for all integration tests
    - Enhanced test reliability and isolation across all providers
    - Simplified test setup and teardown procedures
    - Better CI/CD integration with containerized testing

### Enhanced

- **Testing Infrastructure Modernization**
    - Complete migration of integration tests to Testcontainers
    - Improved test isolation and reliability for ClickHouse, Kafka, MQTT, NATS, PostgreSQL
    - Consolidated database integration tests with better organization
    - Enhanced Makefile with streamlined test targets

- **PostgreSQL Migration System** - Improved ALTER TABLE handling
    - Fixed DEFAULT value separation in ALTER TABLE queries for better compatibility
    - Enhanced migration reliability with better SQL generation
    - Improved error handling in schema modification operations

- **Password Hashing Reliability**
    - Improved hasher implementation with better error handling
    - Enhanced test coverage for cryptographic operations
    - More robust password validation and security checks

- **Documentation Improvements**
    - Comprehensive S3 provider documentation with multi-cloud examples
    - Enhanced mTLS security documentation with implementation guides
    - Updated HTTP server security documentation
    - Improved sample application documentation and usage examples

### Removed

- **Docker Infrastructure Cleanup**
    - Removed legacy Dockerfiles and docker-compose.yml
    - Simplified build process with focus on Testcontainers
    - Streamlined development environment setup

### Fixed

- **Hash Provider Stability**
    - Enhanced reliability in cryptographic operations
    - Better error handling in password hashing functions
    - Improved test stability and coverage

- **Integration Test Improvements**
    - Resolved test flakiness through Testcontainers migration
    - Better resource management and cleanup in tests
    - Enhanced test isolation and parallel execution

### Security

- **mTLS Implementation**
    - Mutual TLS authentication for client certificate validation
    - Enhanced security for service-to-service communication
    - Certificate-based authentication with comprehensive validation

## [v0.6.1]

### Added

- **RateLimiter** (provider/ratelimiter) - Generic rate limiter
    - Configurable generic rate-limiter with memory backend
    - Suitable for rate-limiting operations such as login

- **CORS Middleware** (provider/httpserver/security) - Configurable CORS middleware
    - Development mode with dynamic origin

- **Text token generation** (secure/token) - Helper to generate a URL-safe, base64-encoded token with configurable
  entropy

- **Password hasher interface** (secure/hasher/PasswordHasher)
    - Provides a simple, generic interface for password hashing
    - Provides an Argon2 implementation using the existing functions;

### Changed

- **Breaking:** removal of str.Contains() - function does not make sense anymore; use slices.Contains() instead
- **Breaking:** crypt/hashing/Argon2* changes
    - Argon2Config{} is now used as a pointer; relevant methods have been updated
    - Argon2IdCreateHash signature change - cfg now comes first

## [v0.6.0]

### Added

- **SMTP Provider** (provider/smtp) - Complete SMTP email functionality
    - Full SMTP client implementation with TLS support
    - Template-based email composition with HTML and plain text support
    - Attachment handling for email messages
    - Comprehensive test suite with unit tests

- **Session Authentication System** - Complete session-based authentication with multiple providers
    - New session authentication middleware (provider/httpserver/auth/session.go)
    - Session data management with enhanced security features
    - Token list management for session tracking
    - Integration with existing HMAC and JWT providers

- **Enhanced Configuration System**
    - Environment variable provider with struct scanning capabilities
    - Better parsing of configuration keys and default values
    - Improved JSON configuration provider with enhanced validation

- **AES256-GCM Encryption** - New constant-time encryption implementation
    - Secure AES256-GCM encryption with constant timing
    - Comprehensive test suite with benchmark tests
    - Enhanced cryptographic security for sensitive data

- **Sample Applications**
    - HTTP server with session authentication (samples/httpserver-session)
    - Updated HMAC provider examples with improved documentation
    - Enhanced Python HMAC client examples

### Enhanced

- **HMAC Provider Improvements**
    - Multiple key support for enhanced security
    - Renamed userId to keyId for better clarity
    - Enhanced key provider interface
    - Improved integration tests and documentation

- **Migration Manager** - Module-aware migration system
    - Enhanced migration manager with better module support
    - Improved integration test infrastructure across all providers
    - Better error handling and validation in migration processes
    - Expanded test coverage for ClickHouse and PostgreSQL migrations

- **HTTP Server Authentication**
    - Unified authentication middleware supporting JWT, HMAC, and session providers
    - Enhanced token management and validation
    - Improved security response patterns and error handling
    - Better fingerprinting middleware integration

- **Testing Infrastructure**
    - New Docker-based test containers for ClickHouse, Kafka, MQTT, NATS, and PostgreSQL
    - Enhanced Makefile with comprehensive test targets
    - Improved integration test organization and reliability
    - Better test isolation and cleanup procedures

- **Documentation**
    - Comprehensive updates to HMAC provider documentation
    - Enhanced HTTP server authentication and session documentation
    - Updated configuration system documentation
    - Improved sample application documentation

### Fixed

- Integration test stability improvements across all providers
- Enhanced error handling in database repository operations
- Better cleanup procedures in test suites
- Improved migration validation and error reporting
- Various dependency updates for security and compatibility

### Security

- **AES256-GCM Implementation**
    - Constant-time encryption to prevent timing attacks
    - Secure key derivation and nonce generation
    - Enhanced cryptographic security for credential storage

- **Session Security**
    - Enhanced session data protection
    - Improved session token management
    - Better session expiration and cleanup mechanisms

- **Multi-Provider Authentication**
    - Unified security model across HMAC, JWT, and session providers
    - Enhanced validation and error handling
    - Improved DoS protection and input validation

## [v0.5.2]

### Added

- Dummy release to appease goproxy :)

## [v0.5.1]

### Added

- **HMAC Provider** (provider/hmacprovider) - Complete HMAC-SHA256 authentication system with replay attack protection
    - Dual signature methods: basic SHA256Sign/Verify and advanced Sign256/Verify256 with nonce/timestamp
    - Multiple nonce storage backends: memory, Redis, and generic key-value stores
    - Configurable timestamp validation windows and input size limits
    - Automatic nonce expiration and cleanup with configurable eviction policies
    - DoS protection with input size limits and fail-safe error handling
- **HMAC Authentication Middleware** (provider/httpserver/auth/hmac.go) for HTTP request authentication
- **Python HMAC Client Library** (samples/hmac-python-client) with full Blueprint compatibility
    - Complete Python client implementation with context manager support
    - Cross-language HMAC signature compatibility
    - Comprehensive test suite with unit and integration tests
    - Example usage and detailed documentation
- **JWT Provider Enhancements**
    - Token revocation system with pluggable backends
    - User session tracking and session limit enforcement
    - Token rotation with secure refresh functionality
    - Enhanced security: DoS protection, token size limits, parsing timeouts
    - Cryptographically secure JWT IDs with 256 bits of entropy
- **Sample Applications**
    - HTTP server with HMAC authentication (samples/httpserver-hmacprovider)
    - JWT user session tracking example (samples/jwtprovider-user-tracking)
    - Python HMAC client demonstration server
- **Security & DevOps**
    - SBOM (Software Bill of Materials) generation with Trivy security scanning
    - Enhanced logging with proper stack trace reporting
    - Comprehensive documentation for HMAC and JWT providers

### Enhanced

- **JWT Provider Security Features**
    - Mandatory JWT ID for all tokens enabling revocation support
    - Session management with configurable maximum concurrent sessions per user
    - Automatic cleanup of expired revocation entries
    - Enhanced algorithm support verification (HS256/384/512, RS256/384/512, ES256/384/512, EdDSA)
    - Reserved claim protection to prevent header injection attacks
- **Logger Improvements**
    - Fixed stack trace reporting to point to actual relevant code lines
    - Enhanced error context and debugging capabilities
- **HTTP Server Authentication**
    - Unified authentication middleware supporting both JWT and HMAC providers
    - Improved error handling and security response patterns

### Fixed

- JWT provider test failures related to token revocation manager setup
- NATS unit test intermittent failures in integration testing
- Various dependency vulnerabilities through updates
- Logger stack trace accuracy issues
- Memory management and cleanup in JWT revocation system

### Security

- **HMAC Provider Security**
    - Replay attack protection using UUID-based nonces with TTL
    - Timing attack resistance through constant-time comparisons
    - Input validation and size limits to prevent DoS attacks
    - Secure credential storage with encrypted secret keys
- **JWT Provider Security**
    - Token revocation capability to invalidate compromised tokens
    - Session limit enforcement to prevent token accumulation attacks
    - Enhanced validation for issuer and audience claims
    - DoS protection with token size and parsing timeout limits
- **Cross-Language Security**
    - Python client library with same security standards as Go implementation
    - Verified compatibility and security parity between language implementations

## [v0.5.0]

### Added

- New SQL Query Builder (db/qb package) with support for INSERT and UPDATE with complex WHERE conditions
- JWT Provider (provider/jwtprovider) with multiple signing algorithms (RS256, ES256, EdDSA)
- Token revocation system with in-memory storage for enhanced security
- Field metadata mapping system for database operations with struct tag support
- HTPasswd authentication provider for basic HTTP authentication
- Browser fingerprinting middleware for enhanced session security
- Enhanced CSRF protection with improved token handling
- Rate limiting enhancements for HTTP server security
- Generic Map implementation in types/collections package
- Comprehensive documentation for database operations
- HTTP server security and authentication documentation
- Provider-specific documentation (HTPasswd, TLS, secure credentials)

### Changed

- **Breaking:** Session management architecture - JWT functionality moved from session package to dedicated jwtprovider
  package
- **Breaking:** Credentials system interface changes affecting CredentialConfig implementations
- **Breaking:** Session store architecture updated with new middleware interfaces
- Database Repository pattern enhanced with improved error handling and integration with new SQL query builder
- Project structure reorganized - samples moved from `sample/` to `samples/` directory
- Session middleware interfaces updated for better modularity
- Database operation interfaces improved with batch processing capabilities

### Deprecated

- Old JWT implementation in session package (replaced by dedicated jwtprovider package)
- Legacy session JWT integration methods (use new jwtprovider with session middleware)

### Fixed

- Data race conditions in JWT provider tests
- EdDSA key handling issues in JWT provider
- Various database operation edge cases and error handling
- Kafka EOF handling improvements
- Session management stability issues
- Database connection handling in repository pattern

### Security

- Token revocation system implementation for JWT security
- Browser fingerprinting for enhanced session validation
- Secure credential storage improvements with better encryption handling
- CSRF token generation and validation enhancements
- Enhanced authentication flows with improved security headers
- Rate limiting improvements to prevent abuse
