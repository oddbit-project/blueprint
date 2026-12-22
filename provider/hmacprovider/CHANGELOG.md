# HMAC Provider Changelog

All notable changes to the Blueprint HMAC provider will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/).

## [Unreleased]

## [v0.12.0] - 2026-12-22

Requires Blueprint core v0.19.0 and `provider/redis` v0.13.0.

### Added

- `SignRequest256` and `VerifyRequest256` sign and verify an HTTP request including its method, path and query, which
  `Sign256` does not cover.

## [v0.11.0] - 2026-12-22

Requires Blueprint core v0.18.0 and `provider/redis` v0.12.0.

### Security

- `Verify256` rejects a nonce that contains `:`. The signed input joins timestamp, nonce and content with
  `:`, so the start of a captured request's content could be moved into the nonce, which replayed the
  signature with a nonce the store had not seen. `Sign256` and the Python sample client use UUIDs and are
  not affected; a client that generates its own nonces must not use `:` in them.

### Breaking changes

- Requires Go 1.27.5 (was 1.26.5), whose standard library fixes CVE-2026-97044, CVE-2026-97047,
  CVE-2026-97048, CVE-2026-97049, CVE-2026-97050 and CVE-2026-97053.

## [v0.10.0] - 2026-09-28

Requires Blueprint core v0.12.0 (uses `kv.AtomicSetter`) and `provider/redis` v0.9.0.

### Breaking changes

- **`EvictHalfLife` now evicts nonces that are still valid.** It used to evict only
  already-expired entries, so a full memory store rejected new requests. It now evicts nonces
  past half their TTL, so an evicted nonce could be replayed while its timestamp is still
  accepted. Keep the TTL well above twice the timestamp tolerance (the defaults, 4h TTL and 5m
  tolerance, are safe), or use `EvictNone` to keep rejecting when full.

### Changed

- The KV nonce store (`store.NewKvStore`) uses an atomic `SetNX` when the backend implements
  `kv.AtomicSetter` (memory KV and the Redis client do). Other backends keep the previous
  non-atomic check-then-set.

### Fixed

- The memory nonce store deadlocked (all requests hung) once full when using `EvictAll` or
  `EvictHalfLife`.
- `EvictHalfLife` only evicted already-expired entries; it now evicts nonces past half their TTL
  (see "Breaking changes").

## [v0.9.0] - 2026-09-27

Requires Blueprint core v0.11.0.

### Changed

- Code-quality fixes from enabling golangci-lint (unchecked errors made explicit, staticcheck
  simplifications, dead unexported code removed); no API changes.

## [v0.8.3] - 2026-09-20

### Security

- **golang.org/x/crypto**: upgraded from v0.53.0 to v0.57.0, fixing an authentication bypass in `golang.org/x/crypto/ssh` where source-address restrictions on an authorized key were not enforced (CVE-2026-56854).
- Requires Blueprint core v0.10.2, which carries the same upgrades.

## [v0.8.2]

### Security

- Upgraded Go from 1.23.0 to 1.26.3, fixing 15 stdlib vulnerabilities.

## [v0.8.1]

### Fixed
- Fixed possible race condition in the eviction logic

## [v0.8.0]

### Added
- Initial release of HMAC provider as independent module
- Complete HMAC-SHA256 authentication system
- Replay attack protection with nonce management
- Dual signature methods: basic SHA256Sign/Verify and advanced Sign256/Verify256
- Multiple nonce storage backends (memory, Redis, generic key-value)
- Configurable timestamp validation windows
- Input size limits for DoS protection
- Automatic nonce expiration and cleanup
- Multiple key support for enhanced security
- HTTP authentication middleware integration
- Python client library compatibility
- Configuration management with secure key storage
- Sample applications with cross-language examples
- Comprehensive error handling

### Technical Details
- HMAC-SHA256 implementation with timing attack resistance
- UUID-based nonce generation with TTL
- Constant-time comparison operations
- Key provider interface for flexible key management
- Connection health monitoring for storage backends
- Graceful shutdown handling

### Dependencies
- Compatible with Blueprint core framework v0.8.0+
- Optional Redis integration for distributed nonce storage

### Security Features
- Replay attack protection using UUID-based nonces
- Timing attack resistance through constant-time comparisons
- Input validation and size limits
- Secure credential storage with encrypted keys
- DoS protection with fail-safe error handling

### Migration Notes
- Enhanced key provider interface with keyId support
- Improved integration tests and documentation
- No breaking changes from previous Blueprint versions
- All existing imports continue to work unchanged