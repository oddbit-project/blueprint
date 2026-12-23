# HTTP Server Provider Changelog

All notable changes to the Blueprint HTTP Server provider will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/).

## [Unreleased]

## [v0.15.0] - 2026-12-23

A security release. Works with the same versions of core, hmacprovider, htpasswd and jwtprovider as v0.14.0. Read
[UPGRADING.md](../../UPGRADING.md) first.

### Security

- The temporary files of multipart uploads are deleted when the request ends. Before, they stayed on disk, also when
  `CSRFProtection` rejected the request, so a client without an account could fill the disk. Delete the files that
  earlier versions left in the temporary directory (`multipart-*`).
- Requests without a session cookie can no longer fill the memory with sessions. The store keeps up to 10,000
  sessions without values, and up to `MaxAnonymousSessions` (100,000 by default) with values but no identity, and deletes
  the least recently used ones when there are more.
  Sessions with an identity (`SetIdentity`) are not limited.
- A stored session no longer keeps the whole `Cookie` header of a request in memory.
- `RateLimitMiddleware` and `ClientRateLimiter.GetLimiter` use one limit for all the IPv6 addresses of a /64 network.
  Before, an IPv6 client could get a new limit by changing its address.

### Added

- `MaxAnonymousSessions` in the session `Config`.
- `request.RemoveMultipartFiles`, for gin routers that do not use `NewServer` or `NewRouter`.

### Breaking changes

- Code that opens an uploaded file after the handler has returned, such as a goroutine started by the handler, now fails
  for uploads over 32 MB (the default). Uploads that the handler reads, saves with `SaveUploadedFile` or sends elsewhere
  before it returns work as before. See [UPGRADING.md](../../UPGRADING.md).
- An application that identifies users with its own session values, and not with `SetIdentity`, can lose the least
  recently used sessions when there are more than `MaxAnonymousSessions`. Use `SetIdentity`, or set a higher limit.

## [v0.14.0] - 2026-12-22

Requires Blueprint core v0.20.0, `provider/htpasswd` v0.12.0 and `provider/jwtprovider` v0.13.0, which carry security
fixes.

### Security

- `ValidateJSON` limits the request body to 10 MiB and responds with status 413 if it is larger. Change the limit with
  the new `ServerConfig.MaxJSONBodySize` (`maxJsonBodySize`), or for some routes with the new middleware
  `MaxJSONBodySize`; a negative size disables it.
- With session authentication, `AuthIdentity.ID` no longer holds the session ID, which is a credential.
- The non-strict device fingerprint comparison no longer accepts every device in the same subnet: the user agent and,
  if configured, the timezone and location must match too. A request without an
  `X-Timezone` header is still accepted from the same subnet (or address, if subnets are not used).

### Breaking changes

- With session authentication, `AuthIdentity.ID` is empty unless the stored identity implements the new
  `auth.SessionIdentifier` (`GetID() string`).
- A session with device fingerprinting now fails the non-strict comparison after the browser's user agent changes, for
  example after an update, or if the timezone changes.

### Added

- `response.Http413`.


## [v0.13.0] - 2026-12-22

Requires Blueprint core v0.19.0 (uses `kv.AtomicSwapper`), `provider/hmacprovider` v0.12.0 (uses
`SignRequest256`), `provider/htpasswd` v0.11.0 and `provider/jwtprovider` v0.12.0, which carry security fixes.

### Security

- HMAC authentication can cover the method, path and query. A signature captured in transit was valid for any route.
  Clients sign with `SignRequest256` and send `X-HMAC-Version: 2`; the old scheme is still accepted until the server
  passes the new `auth.WithRequireSignedRequest()`. **Set it once all clients are updated**; until then old signatures
  remain usable on any route.
- HMAC authentication reads the request body only after checking the key, timestamp and hash format, and no further
  than the provider's maximum input size. It used to read all of it first.
- Saving a session keeps the changes of concurrent requests. A request still running could restore an identity
  removed with `DeleteIdentity`, and `Regenerate` could restore a deleted session. The save is atomic with KV backends that implement `kv.AtomicSwapper`.
- Session cookies that do not have the format of a session ID are ignored, and `Clear` and `Regenerate` delete the
  session that was loaded, not the key named by the cookie. A client could delete unrelated keys of a shared KV.
- `Validate()` methods with a pointer receiver are called on every nested value. They were skipped in structs two or
  more levels deep, arrays, map values and interfaces.

### Breaking changes

- `session.Store.Get` and `Delete` accept only IDs with the format of `GenerateSessionID`.
- Requests that were accepted because a nested `Validate()` was skipped are now rejected.

## [v0.12.0] - 2026-12-22

Requires Blueprint core v0.18.0 (uses `kv.AtomicUpdater`). Requires `provider/hmacprovider` v0.11.0 and
`provider/htpasswd` v0.10.0, which carry security fixes, and `provider/jwtprovider` v0.9.0.

### Security

- An empty `trustedProxies` (the default) now trusts no proxy. It used to leave gin's default, which trusts
  every peer, so any client could set its own `ClientIP()` with `X-Forwarded-For` or `X-Real-IP`, bypass the
  per-IP rate limiter and forge the address in the logs. **Behind a reverse proxy, set `trustedProxies` to
  the proxy's addresses**; otherwise `ClientIP()` is the proxy's address, and all its clients share one rate
  limit.
- A request still running when its session was deleted no longer restores the session. The middleware and
  `Store.Get` wrote the session back unconditionally, so an old cookie could work again after `Clear` or
  `Regenerate`. They now use the new `Store.Update`, which saves only a session that still exists. The check
  is atomic with the in-memory store and with a `provider/redis` client that has `SetXX`; with other KV
  backends, implement `kv.AtomicUpdater` to close the remaining short window. A custom `SessionStore` is
  protected only if it implements the new optional `SessionUpdater` interface.

### Fixed

- The `Server.Start` doc comment's example passed the application context to `Shutdown` in a destructor.
  That context is already cancelled when the destructors run on a signal, so the server dropped requests
  in flight. The example now uses `context.WithTimeout(context.Background(), …)`; with core that has
  `blueprint.ShutdownContext()`, use that instead (#145).

### Breaking changes

- **Services behind a reverse proxy must set `trustedProxies`** to the proxy's addresses. An empty list now
  trusts no proxy, so `ClientIP()` returns the proxy's address, and the per-IP rate limiter counts all
  clients as one (see Security above).
- Requires Go 1.27.5 (was 1.26.5), whose standard library fixes CVE-2026-97044, CVE-2026-97047,
  CVE-2026-97048, CVE-2026-97049, CVE-2026-97050 and CVE-2026-97053.

## [v0.11.0] - 2026-10-11

Requires Blueprint core v0.15.0. Requires `provider/jwtprovider` v0.9.0, `provider/hmacprovider` v0.9.0 and `provider/htpasswd` v0.9.0.

### Security

- **golang.org/x/net**: upgraded from v0.58.0 to v0.60.0, fixing CVE-2026-78669 (HTTP/2; rated HIGH).
  It is an indirect dependency.

### Breaking changes

- With `tlsEnable`, a `tlsCert` without `tlsKey`, a `tlsKey` without `tlsCert`, or a key password
  without both now fails `ServerConfig.Validate()`, and so `NewServer`, with
  `tls.ErrTLSIncompleteKeyPair`. The server used to be built without a certificate and failed only
  at `Start()`, with `open : no such file or directory`. Set both `tlsCert` and `tlsKey`, or remove
  the certificate settings. Requires a core release with `tls.ServerConfig.ValidateKeyPair` (v0.15.0
  or later) (#128).

### Added

- `ErrInvalidPort`, returned by `ServerConfig.Validate()` (and so `NewServer`) for a port outside
  0-65535. The text is unchanged ("port must be between 0 and 65535"); it used to be an ad-hoc
  error that could only be matched by its text, and can now be matched with `errors.Is` (#141).

### Changed

- With `tlsEnable` and no server certificate (no complete `tlsCert`/`tlsKey` pair, and none set on
  `Server.TLSConfig` after `NewServer`), `Start()` now returns the new `ErrTLSNoCertificate`
  ("tlsEnable requires tlsCert and tlsKey, or a certificate set on Server.TLSConfig") instead of
  `open : no such file or directory`, which named no setting. It still fails at `Start()`, not
  `Validate()`, so a certificate supplied on `Server.TLSConfig` (`Certificates`, `GetCertificate`
  or `GetConfigForClient`) keeps working. Set `tlsCert` and `tlsKey` if you see it (#135).

## [v0.10.1] - 2026-09-28

Requires Blueprint core v0.11.0. Requires `provider/jwtprovider` v0.9.0, `provider/hmacprovider` v0.9.0 and `provider/htpasswd` v0.9.0.

### Fixed

- `session.Store.StartCleanup` doc comment described it as a no-op.
- The session middleware logged nothing when it discarded a session it could not read (decryption
  failure after tampering or an `EncryptionKey` mismatch, corrupt data, backend read error) and
  started a new one, so tampering and key mismatches were invisible. It now logs a warning with the
  error ("Failed to read session, starting a new one"; the message never contains the session ID,
  but a custom backend must not put the key in its error text). Unknown and expired
  sessions are still not logged. A custom `SessionStore` must return `ErrSessionNotFound` /
  `ErrSessionExpired` from `Get` for those cases, or every unknown cookie is logged. With the Redis
  backend on a shared database, use a `KeyPrefix` that only sessions use, or a client can trigger
  warnings with cookies that name other keys.

## [v0.10.0] - 2026-09-27

Requires Blueprint core v0.11.0. Requires `provider/jwtprovider` v0.9.0, `provider/hmacprovider` v0.9.0 and `provider/htpasswd` v0.9.0.

### Fixed

- **Session store**: `Store.Get` returns the decryption error (e.g. `secure.ErrAuthenticationFailed`
  for a tampered or wrong-key session) instead of a misleading unmarshal error
  ([#87](https://github.com/oddbit-project/blueprint/issues/87)).
- `Regenerate` logs a failure to store the regenerated session instead of ignoring it.

## [v0.9.4] - 2026-09-20

### Security

- **golang.org/x/crypto**: upgraded from v0.53.0 to v0.57.0, fixing an authentication bypass in `golang.org/x/crypto/ssh` where source-address restrictions on an authorized key were not enforced (CVE-2026-56854).
- Requires Blueprint core v0.10.2, which carries the same upgrades.

## [v0.9.3]

### Security

- Upgraded Go from 1.24.0 to 1.26.3, fixing 15 stdlib vulnerabilities.
- Upgraded `github.com/jackc/pgx/v5` from v5.7.6 to v5.9.2.
- Upgraded `golang.org/x/net` from v0.48.0 to v0.54.0, fixing HTTP/2 DoS (GO-2026-4918).
- Upgraded `github.com/quic-go/quic-go` from v0.54.1 to v0.59.1, fixing HTTP/3 QPACK header expansion DoS (GO-2025-4233).

## [v0.9.2]

### Fixed

- **Session fixation via regeneration bypass**: `Regenerate()` now tracks the new session ID in context so the middleware's post-request save writes to the correct ID instead of resurrecting the old session.
- **CORS middleware blocks same-origin traffic**: `CORSMiddleware` no longer enforces the `AllowMethods` restriction on requests without an `Origin` header or with a disallowed origin. Method enforcement now only applies to actual cross-origin requests.
- **JSON detection misses common headers**: `IsJSONRequest()` now uses substring matching instead of exact equality, correctly detecting headers like `application/json; charset=utf-8` and `application/json, text/plain, */*`.
- **Panic in `GetSessionIdentity`**: replaced bare type assertion with comma-ok form to prevent panics when the context value has an unexpected type.
- **Basic Auth missing `WWW-Authenticate` challenge**: `BasicAuthProvider.CanAccess()` now sets the `WWW-Authenticate` header on all rejection paths, including missing or empty credentials, per RFC 7235.
- **JWT Bearer scheme case-sensitive**: `GetJWTToken()` now uses case-insensitive comparison for the `Bearer` scheme prefix per RFC 7235.
- **Session config never validated**: `NewStore()` now calls `Config.Validate()`, rejecting invalid expiration, idle timeout, cleanup interval, and SameSite values at setup instead of panicking or misbehaving at runtime.
- **CORS config never validated**: `CORSMiddleware()` now calls `CorsConfig.Validate()` at initialization, panicking on invalid configurations (e.g. wildcard origins with credentials) instead of silently misbehaving.
- **Negative port accepted by `ServerConfig.Validate()`**: port validation now rejects negative values alongside ports above 65535.

### Security

- Session fixation protection now correctly invalidates old session IDs after regeneration
- CSRF/auth flows that depend on `GetSessionIdentity` no longer panic on unexpected context state
- Basic Auth endpoints now always issue proper authentication challenges

## [v0.9.1]

### Added

- `FieldValidationError(c, field, message)` helper to build and send a single-field validation error response matching the same format as `ValidateJSON` failures.

### Fixed

- **HMAC type assertion panic**: `GetHMACIdentity()` and `GetHMACDetails()` now use comma-ok type assertions instead of bare casts, preventing panics on unexpected context value types.
- **CSRF token not seeded on first request**: `CSRFProtection()` now generates and stores a `_csrf` token in the session on GET/HEAD/OPTIONS if one does not exist, so the first POST can succeed.
- **Double abort in AuthMiddleware**: removed redundant `c.Abort()` call after `response.Http401()` which already calls `c.AbortWithStatusJSON()`.
- **Fingerprint not stored on first visit**: `FingerprintMiddleware` now generates and stores a fingerprint when none exists, instead of being a no-op until someone else stores one.
- **Rate limiter exceeds maxClients**: when evicting expired entries frees no space, the oldest entry is now evicted to stay within the configured cap.
- **Session save error silently ignored**: post-request `m.store.Set()` errors in session middleware are now logged.
- **auth/session.go MustGet panic**: replaced `c.MustGet()` with safe `c.Get()` + type assertion in `authSession.CanAccess()`.
- **Port validation error message**: corrected from "less than 65535" to "at most 65535".
- **Deprecated Feature-Policy header**: `SecurityMiddleware` now only sets `Permissions-Policy`, no longer emits the deprecated `Feature-Policy` header.
- **JSON marshaller comments**: fixed copy-paste comments on `jsonMarshaller` methods that incorrectly said "use gob".

## [v0.9.0]

### Breaking Changes

- **`ServerConfig.Options` field removed** along with `GetOption()` method and `OptAuthTokenHeader`, `OptAuthTokenSecret`, `OptDefaultSecurityHeaders`, `OptHMACSecret` constants. Use `ServerConfig.ServerName` for server name, and `WithAuthToken()`/`WithDefaultSecurityHeaders()` via `ProcessOptions()` for middleware setup.
- **`RateLimitMiddleware()` return type changed** from `gin.HandlerFunc` to `(gin.HandlerFunc, *ClientRateLimiter)` for lifecycle management.
- **`SecurityConfig.EnableRateLimit` and `SecurityConfig.RateLimit` fields removed**. These were never read by `SecurityMiddleware`; rate limiting is handled independently by `RateLimitMiddleware`.
- **Default server timeouts changed** from 600s to 30s read / 60s write.
- **`init()` functions removed** from `validation.go`, `session/marshaller.go`, and `fingerprint/middleware.go`. Registration is now lazy via `sync.Once`. Only affects code that imports packages purely for side effects without calling their API.

### Added

- `AuthIdentity` struct and `GetAuthIdentity()` for unified identity retrieval across all auth providers (JWT, HMAC, basic auth, session, token). All providers now store identity in context under `ContextAuthIdentity`.
- `WithAuthToken(headerName, secret)` and `WithDefaultSecurityHeaders()` typed `OptionsFunc` constructors replacing string-based options.
- `ServerConfig.ServerName` field replacing `Options["serverName"]`.
- `SessionStore` interface in session package, enabling custom session store implementations (Redis, SQL, etc.). `ManagerWithStore()` now accepts `SessionStore` instead of `*Store`; existing `*Store` satisfies the interface.
- `FingerprintStore` interface and `FingerprintMiddleware()` for storage-agnostic fingerprint validation. `SessionFingerprintStore` provided as default implementation.
- `RegisterGobTypes()` exported functions in session and fingerprint packages for explicit gob type registration.
- `registerValidators()` lazy registration for Gin custom validators via `sync.Once`.
- `UseRateLimiting()` now returns `*security.ClientRateLimiter` for lifecycle management (call `Stop()` on shutdown).
- Context key constants: `log.ContextTraceID`, `log.ContextRequestID`, `security.ContextCSPNonce`, replacing bare string literals.

### Fixed

- Rate limiter IP spoofing: replaced manual `X-Forwarded-For` parsing with `c.ClientIP()` which respects Gin's trusted proxies configuration.
- Rate limiter unbounded memory growth: added `clientEntry` tracking with `lastAccess`, selective eviction, `DefaultMaxClients` cap (10000), and `Stop()` method.
- Session cookie `SameSite` attribute: replaced string concatenation with `c.SetSameSite()` called before `c.SetCookie()`.
- Session `NewManager` nil-config bug: fixed assignment to local variable instead of `manager.config`.
- Fingerprint `GetFingerprint` now reads from session data instead of gin context.
- Fingerprint `Generate()` now uses the configured `geoResolver` instead of hardcoded `getCountryFromIP`.
- Logger middleware now captures return value of immutable builder chain (`WithTraceID`/`WithField`).
- `validateNested` no longer double-calls `Validate()` on structs with pointer-receiver methods.
- `getCountryFromIP` rewritten to use `net.IP.IsPrivate()`/`IsLoopback()`/`IsLinkLocalUnicast()`/`IsLinkLocalMulticast()` covering all RFC private ranges.
- `CorsConfig` struct tag typo fixed (`json:"corsEnabled""` to `json:"corsEnabled"`).

## [v0.8.6]

### Fixed

- Fixed CSRF token comparison to use constant-time comparison (`crypto/subtle`) preventing timing attacks
- CSP nonce generation now uses `crypto/rand` instead of UUID for proper opaque nonces per W3C spec
- Fixed potential deadlock in session `StopCleanup()` when cleanup goroutine is mid-operation
- Fixed swallowed encryption error in session `Set()` that could silently store unencrypted session data

### Security

- CSRF token validation hardened against timing attacks
- CSP nonce generation improved to use cryptographically random bytes
- Session encryption errors now fail explicitly instead of falling back to plaintext storage

## [v0.8.5]

### Changed
- Fixed issue with `ValidateJSON` where json fields were being named using the struct name, instead of the json tag name


## [v0.8.4]

### Added
- `BasicAuthProvider` basic auth provider wih pluggable backend
- `HtpasswdBackend` htpasswd backend for basic auth provider

### Changed
- Refactored `authToken` to use subtle.ConstantTimeCompare()
- Refactored `authTokenList` to use subtle.ConstantTimeCompare()
- Behavior change - to disable auth in authTokenList, an explicit empty string `""` is required as key; 

## [v0.8.3]

### Added
- `Validator` interface for custom validation logic on request structs
- `NewFieldError` helper function for creating field-specific validation errors
- Two-stage validation system: binding validation followed by recursive custom validation
- Support for nested struct validation with full field path reporting (e.g., `address.zip_code`)
- Support for validating slice, array, and map elements
- Comprehensive validation test suite with 1000+ lines covering all validation scenarios

### Changed
- Refactored `ValidateJSON` to support recursive validation of nested structures
- Refactored `ValidateQuery` to support two-stage validation (binding + custom) with recursive nested validation
- Improved validation error handling with better field path context
- Moved from global validator instance to Gin's binding validator
- Enhanced error messages for nested validation failures


## [v0.8.2]

### Added
- TrustedProxies config parameter
- ServerConfig GetUrl() helper

### Changed 
- Fingerprint ip detection changed from custom function to gin-tonic function

## [v0.8.1]

### Added
- Marshaller interface for httpserver.session
- Updated documentation

## [v0.8.0]

### Added
- Initial release of HTTP Server provider as independent module
- Complete HTTP server implementation with security features
- Unified authentication middleware (JWT, HMAC, session)
- mTLS support with client certificate validation
- CORS middleware with configurable policies
- CSRF protection with enhanced token handling
- Rate limiting for DoS protection
- Browser fingerprinting middleware
- Security headers middleware
- Request logging and metrics integration
- Configuration management with TLS/SSL
- Sample applications with authentication examples
- Comprehensive error handling

### Technical Details
- HTTP server implementation with graceful shutdown
- Middleware chain architecture
- Session management with multiple backends
- Certificate-based authentication
- Connection pooling and keep-alive support
- Request timeout and size limit handling

### Dependencies
- Compatible with Blueprint core framework v0.8.0+
- Optional integration with JWT, HMAC, and session providers

### Migration Notes
- Enhanced security response patterns
- Improved middleware integration
- No breaking changes from previous Blueprint versions
- All existing imports continue to work unchanged