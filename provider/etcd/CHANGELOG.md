# ETCD Provider Changelog

All notable changes to the Blueprint ETCD provider will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/).

## [Unreleased]

## [v0.14.1] - 2026-12-22

Requires Blueprint core v0.20.0.

### Fixed

- `CompareAndSwap` works with encryption enabled. Before, it always returned `false` without an error (#168).

## [v0.14.0] - 2026-12-22

Requires Blueprint core v0.20.0 (uses `AES256GCM.EncryptWithAAD`).

### Security

- Encrypted values are now bound to their key. Before, someone with write access to etcd could copy an encrypted value
  to another key, and the client accepted it. This does not prevent restoring an older value of the same key.
- `Validate()` and `NewClient` return `ErrMissingEncryptionKey` if encryption is enabled with an empty key. Before, the
  client stored plaintext without an error.

### Breaking changes

- Encrypted values have a new format that earlier releases cannot read: upgrade all clients that share encrypted keys
  together. Values in the old format can still be read, and get the new format when written again. They are not bound to
  their key; after writing all values again, set the new `RequireKeyBinding` (`requireKeyBinding`) to reject the old
  format.
- `DecodeValue` returns `ErrValueBoundToKey` for values in the new format. Use `DecodeKeyValue`, for example for watch
  events, and `PrepareKeyValue` instead of `PrepareValue`, for example in transactions. `PrepareValue` and `DecodeValue`
  are deprecated.


## [v0.13.0] - 2026-12-22

Requires Blueprint core v0.19.0.

### Security

- **github.com/grpc-ecosystem/grpc-gateway/v2**: upgraded from v2.27.3 to v2.29.0, fixing CVE-2026-37236 (access
  control bypass via the X-HTTP-Method-Override header; rated CRITICAL). It is an indirect dependency, used only for
  the API definitions of the etcd client.

### Breaking changes

- Requires Go 1.27.5 (was 1.26.5), whose standard library fixes CVE-2026-97044, CVE-2026-97047,
  CVE-2026-97048, CVE-2026-97049, CVE-2026-97050 and CVE-2026-97053.

## [v0.12.0] - 2026-10-11

Requires Blueprint core v0.15.0.

### Security

- **golang.org/x/net**: upgraded from v0.58.0 to v0.60.0, fixing CVE-2026-78669 (HTTP/2; rated HIGH).
  It is an indirect dependency.

### Breaking changes

- With `tlsEnable`, a `tlsCert` without `tlsKey`, a `tlsKey` without `tlsCert`, or a key password
  without both now fails `Validate()` and both `NewClient` functions (including a config built with
  `WithTLS`) with `tls.ErrTLSIncompleteKeyPair`, when built with a core release that carries the
  check (v0.15.0 or later), whether this provider or the application requires it. They used to be
  ignored silently: the client connected without a client certificate, so a server requiring one
  rejected the handshake and a server only requesting one could accept it without the intended
  identity. Set both `tlsCert` and `tlsKey`, or remove the client certificate settings (#115).

## [v0.11.0] - 2026-10-08

Requires Blueprint core v0.14.0.

### Breaking changes

- TLS settings (`tlsCa`, `tlsCert`, `tlsKey`, `tlsInsecureSkipVerify` or a key password) without
  `tlsEnable` now fail `Validate()` and the package-level `NewClient` with
  `tls.ErrTLSNotEnabled`. They used to be ignored silently: with bare `host:port` endpoints the
  client connected in plaintext, username and password included; with `https://` endpoints it
  used TLS on the system roots, without the CA, client certificate or skip-verify setting. Set
  `tlsEnable`, or remove the settings (#116).

## [v0.10.0] - 2026-09-27

Requires Blueprint core v0.11.0.

### Changed

- Code-quality fixes from enabling golangci-lint (unchecked errors made explicit, staticcheck
  simplifications, dead unexported code removed); no API changes.

## [v0.9.1] - 2026-09-20

### Security

- **golang.org/x/crypto**: upgraded from v0.53.0 to v0.57.0, fixing an authentication bypass in `golang.org/x/crypto/ssh` where source-address restrictions on an authorized key were not enforced (CVE-2026-56854).
- **google.golang.org/grpc**: upgraded from v1.82.1 to v1.83.2, fixing a denial of service via malformed RPC requests (CVE-2026-84445) and CVE-2026-84304.
- Requires Blueprint core v0.10.2, which carries the same upgrades.

## [v0.9.0] - 2026-07-27

Requires Blueprint core v0.9.0.

### Security

- Upgraded Go from 1.26.3 to 1.26.5, fixing stdlib vulnerabilities reachable from the client's TLS handshake and
  certificate verification paths (GO-2026-5856, GO-2026-5039, GO-2026-5037).
- Upgraded `google.golang.org/grpc` from v1.79.3 to v1.82.1, fixing xDS RBAC and HTTP/2 vulnerabilities
  (GHSA-hrxh-6v49-42gf).
- Upgraded `golang.org/x/text` from v0.38.0 to v0.40.0, fixing an infinite loop on invalid input (GO-2026-5970).

### Fixed

- **`Lock.TryLock()` reported a free lock as held**: it emulated a non-blocking attempt by calling the blocking
  `Lock()` under a 1ms timeout, so any round-trip slower than that — routine on a loaded or containerized host —
  returned `false, nil` as if another session held the lock. It now uses etcd's own `Mutex.TryLock()`, which detects
  contention server-side, and `WithTTL` is no longer required to make it reliable: it now only bounds how long the
  attempt may take, and defaults to the context's own deadline.

## [v0.8.4]

### Security

- Upgraded Go from 1.24.0 to 1.26.3, fixing 15 stdlib vulnerabilities.
- Upgraded `go.opentelemetry.io/otel` to v1.43.0, fixing baggage header DoS (CVE-2026-29181).
- Upgraded `filippo.io/edwards25519` from v1.1.0 to v1.1.1, fixing incorrect `MultiScalarMult` results (CVE-2026-26958).

## [v0.8.3]

### Changed
- Changed `Lease()` signature to require explicit context


## [v0.8.2]

### Added
- Helper functions for encryption and decryption

## [v0.8.1]

### Added
- Made configuration timeouts explicitly in seconds; 

## [v0.8.0]

### Added
- Initial release of ETCD provider as independent module
- Distributed coordination and configuration management
- Complete etcd v3 client implementation with TLS support
- Distributed locking mechanism with lease management
- Automatic lease renewal for long-running locks
- Configuration storage and retrieval
- Watch functionality for real-time updates
- Transaction support for atomic operations
- Configuration management with secure connections
- Integration tests with testcontainers
- Sample application demonstrating usage patterns
- Comprehensive error handling

### Technical Details
- etcd v3 client implementation
- Support for clustering and high availability
- Lease-based distributed locking
- Watch streams for configuration changes
- Connection health monitoring
- Graceful shutdown handling

### Dependencies
- Compatible with Blueprint core framework v0.8.0+
- Requires etcd cluster version 3.4+

### Migration Notes
- No breaking changes from previous Blueprint versions
- All existing imports continue to work unchanged