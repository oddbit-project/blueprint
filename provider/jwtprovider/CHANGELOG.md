# JWT Provider Changelog

All notable changes to the Blueprint JWT provider will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/).

## [Unreleased]

## [v0.13.0] - 2026-12-22

Requires Blueprint core v0.11.0 or later.

### Security

- Concurrent logins can no longer exceed `MaxUserSessions`: the token is counted and tracked in one step, before it is
  signed. With a custom backend shared by several processes, implement the new `SessionLimitBackend`; otherwise the
  limit is exact only within a `RevocationManager`.
- Concurrent `Refresh` calls can no longer turn one token into several: only one succeeds, the others return
  `ErrTokenAlreadyRevoked`.

### Breaking changes

- `RevocationBackend.RevokeToken` must check and revoke in one atomic operation and return `ErrTokenAlreadyRevoked` for a
  token that is already revoked. `MemoryRevocationBackend` now does. With a backend that does not, a token can be
  refreshed more than once if processes share the backend.


## [v0.12.0] - 2026-12-22

Requires Blueprint core v0.11.0 or later.

### Security

- `RevokeAllUserTokens` revokes every token issued to the user until now. It covered only tracked tokens, and did
  nothing with `TrackUserTokens` off, the default. Custom revocation backends get this by implementing the new optional
  `UserRevocationBackend` interface. Tokens carry a new `iat_ns` claim.
- Token tracking and `MaxUserSessions` work with every revocation backend. They were silently skipped for all but
  `MemoryRevocationBackend`.

### Breaking changes

- `RevokeAllUserTokens` returns `ErrUserRevocationUnsupported` if it would have no effect: a backend without
  `UserRevocationBackend`, and `TrackUserTokens` off.
- Requires Go 1.27.5 (was 1.27.4), whose standard library fixes CVE-2026-97050 (`encoding/json`
  excessive memory consumption).

## [v0.11.0] - 2026-12-07

Requires Go 1.27.4 and Blueprint core v0.11.0 or later. v0.10.0 is the last release on Go 1.26.5.

### Added

- ML-DSA-44, ML-DSA-65 and ML-DSA-87 signing algorithms (FIPS 204, registered for JOSE by
  RFC 9964): pure ML-DSA, empty context, hedged signing, via Go's `crypto/mldsa`. Keys are PEM
  seed-only PKCS#8 and PKIX; keys written by OpenSSL's default (seed and expanded) format must be
  converted with `openssl pkey -provparam ml-dsa.output_formats=seed-only`. Works with
  `VerifyOnly`, and the key-pair and parameter-set checks apply.

### Breaking changes

- The module requires Go 1.27.4 (was 1.26.5).

## [v0.10.0] - 2026-12-07

Requires Go 1.26.5 and Blueprint core v0.11.0 or later. Configurations that validated before can now fail.

### Added

- `VerifyOnly`: an asymmetric config with only a public key builds a provider that parses and
  revokes tokens; `GenerateToken` and `Refresh` return `ErrSigningKeyUnavailable`. Setting a private
  key, or an HMAC algorithm, on a verify-only config fails validation. Intended for verifying tokens
  from a retired key during key or algorithm rotation.

### Breaking changes

- `Validate()` (and so `NewProvider()`) now rejects HMAC secrets shorter than the hash output
  (32/48/64 bytes for HS256/HS384/HS512, RFC 7518 §3.2) and RSA keys under 2048 bits (RFC 7518
  §3.3) with `ErrWeakKey`. Set `AllowWeakKeys` to accept them during a migration; it skips only
  these two size checks.
- `Validate()` now rejects an ECDSA key whose curve does not match the algorithm
  (`ErrKeyAlgorithmMismatch`) and a private key that does not match the configured public key
  (`ErrKeyPairMismatch`), for RSA, ECDSA and EdDSA. Both used to build a provider that failed at the
  first `GenerateToken` or on every verification.

### Fixed

- `Refresh` no longer panics on a token generated with nil or empty data; it now revokes the old token and returns a rotated one as for any other.

## [v0.9.0] - 2026-09-27

Requires Blueprint core v0.11.0.

### Fixed

- `requireECDSA`/`requireEdDSA` no longer discard the error from creating the derived public-key
  credential; configuration now fails instead of leaving the provider without a public key
  ([#88](https://github.com/oddbit-project/blueprint/issues/88)).

## [v0.8.3] - 2026-09-20

### Security

- Requires Blueprint core v0.10.2, which upgrades `golang.org/x/crypto` to v0.57.0 (CVE-2026-56854) and `google.golang.org/grpc` to v1.83.2 (CVE-2026-84445, CVE-2026-84304).

## [v0.8.2]

### Security

- Upgraded Go from 1.23.0 to 1.26.3, fixing 15 stdlib vulnerabilities.

## [v0.8.1]

### Fixed

- Fixed RWMutex lock promotion race in `IsTokenRevoked()` that could cause data races under concurrent access
- Fixed potential deadlock in `MemoryRevocationBackend.Close()` when cleanup goroutine is active

## [v0.8.0]

### Added
- Initial release of JWT provider as independent module
- Complete JWT implementation with multiple signing algorithms
- Support for RS256, ES256, EdDSA, HS256/384/512 algorithms
- Token revocation system with pluggable backends
- User session tracking and session limit enforcement
- Token rotation with secure refresh functionality
- Cryptographically secure JWT IDs with 256 bits of entropy
- In-memory revocation storage backend
- Configuration management with algorithm validation
- Integration with HTTP server authentication middleware
- Sample applications demonstrating JWT usage patterns
- Comprehensive error handling

### Security Features
- Mandatory JWT ID for all tokens enabling revocation support
- Session management with configurable maximum concurrent sessions per user
- Automatic cleanup of expired revocation entries
- Enhanced algorithm support verification
- Reserved claim protection to prevent header injection attacks
- DoS protection with token size limits and parsing timeouts
- Enhanced validation for issuer and audience claims

### Technical Details
- JWT implementation using golang-jwt/jwt/v5
- Support for multiple key types (RSA, ECDSA, EdDSA, HMAC)
- Thread-safe token revocation management
- Configurable token expiration and refresh intervals
- Memory-efficient session tracking
- Graceful shutdown handling

### Dependencies
- Compatible with Blueprint core framework v0.8.0+
- Optional integration with HTTP server provider for authentication

### Migration Notes
- Moved from core session package to dedicated provider module
- Enhanced JWT functionality with revocation and session management
- No breaking changes from previous Blueprint versions
- All existing imports continue to work unchanged