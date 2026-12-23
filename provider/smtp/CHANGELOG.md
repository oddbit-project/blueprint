# SMTP Provider Changelog

All notable changes to the Blueprint SMTP provider will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/).

## [Unreleased]

## [v0.12.0] - 2026-12-23

### Breaking changes

- Requires Go 1.27.5 (was 1.26.5), whose standard library fixes CVE-2026-97044, CVE-2026-97047,
  CVE-2026-97048, CVE-2026-97049, CVE-2026-97050 and CVE-2026-97053.

## [v0.11.0] - 2026-10-11

Requires Blueprint core v0.15.0.

### Breaking changes

- With `tlsEnable`, a `tlsCert` without `tlsKey`, a `tlsKey` without `tlsCert`, or a key password
  without both now fails `Validate()` and `NewMailer` with `tls.ErrTLSIncompleteKeyPair`, when built
  with a core release that carries the check (v0.15.0 or later), whether this provider or the
  application requires it. They used to be ignored silently: the client connected without a client
  certificate, so a server requiring one rejected the handshake and a server only requesting one
  could accept it without the intended identity. Set both `tlsCert` and `tlsKey`, or remove the
  client certificate settings (#115).

## [v0.10.1] - 2026-10-08

Requires Blueprint core v0.14.0.

### Changed

- `ErrTLSNotEnabled` is now the core `tls.ErrTLSNotEnabled`, and the check uses the shared
  `tls.ClientConfig.ValidateEnabled()`. The value and the rejected settings are unchanged, so
  `errors.Is(err, smtp.ErrTLSNotEnabled)` matches as before (#116).

## [v0.10.0] - 2026-09-27

Requires Blueprint core v0.11.0.

### Fixed

- An invalid `To` address now fails with `ErrInvalidTo` instead of being silently ignored.

## [v0.9.1] - 2026-09-20

### Security

- **golang.org/x/crypto**: upgraded from v0.53.0 to v0.57.0, fixing an authentication bypass in `golang.org/x/crypto/ssh` where source-address restrictions on an authorized key were not enforced (CVE-2026-56854).
- Requires Blueprint core v0.10.2, which carries the same upgrades.

## [v0.9.0] - 2026-07-27

Requires Blueprint core v0.9.0, for `types/duration` and for the `provider/tls` fix that makes
`tlsInsecureSkipVerify` effective without a CA.

### Added

- **TLS configuration**: the embedded `tls.ClientConfig` is now applied in full — `tlsCa`, `tlsCert`, `tlsKey` and
  `tlsInsecureSkipVerify` are honoured, so private CAs, client certificates and self-signed servers are supported.
  `ServerName` defaults to the configured host, and the minimum TLS version to 1.2.
- **`tlsPolicy`**: STARTTLS policy, one of `mandatory` (default), `opportunistic` or `none`.
- **`sslOnConnect`**: implicit TLS (SMTPS, usually port 465) instead of STARTTLS.
- **`timeout`**: timeout in seconds, defaulting to 15, applied as a deadline over the whole SMTP conversation — the
  connection attempt, the server greeting, STARTTLS and authentication — and renewed before each message is sent.
  `go-mail`'s own timeout only covers establishing the connection, so a server that accepts a connection and then
  stalls would previously hang the caller indefinitely. To set the deadline the provider supplies its own dial
  function, which also performs the TLS handshake when `sslOnConnect` is enabled.
- **`Mailer.SendWithContext(ctx, ...)`**: sends with a caller-supplied context bounding the connection attempt.
  `Send` delegates to it with `context.Background()`.
- **`ErrTLSNotEnabled`**: `Validate()` now rejects a configuration that sets `tlsCa`, `tlsCert`, `tlsKey`,
  `tlsInsecureSkipVerify` or a TLS key password while `tlsEnable` is false, as those settings would otherwise be
  silently ignored. Note that `tlsEnable` does not by itself decide whether the connection is encrypted — that is
  `tlsPolicy`, which requires STARTTLS by default.
- **`ErrCredentialsUnused`**: `Validate()` rejects a `username` configured with `noauth` (or no authentication method
  at all). go-mail performs no authentication for `noauth`, so such a configuration connected and sent mail
  unauthenticated, with the credentials never used.

### Changed

- **`Send` uses a single connection**: messages were previously sent one connection per message; the batch now dials
  once, sends each message in turn and closes the connection at the end.
- **Send error reporting**: every failure used to surface as `ErrMessage`. Connection failures — dial, TLS handshake,
  STARTTLS, authentication, and a connection lost part-way through a batch — now return `ErrSMTPServer` and abort the
  batch; failures while transferring a message return `ErrMessage`. Both wrap the underlying `go-mail` error.
- **`Send` no longer stops at the first failing message**: the remaining messages are still attempted, and the failures
  are joined into a single `ErrMessage`. `go-mail` continues to record the failure on the message itself.
- **Removed `ErrClient`**, which was declared but never returned; client creation failures return `ErrCreatingClient`.
- **`NewConfig()`** no longer spells out zero-valued fields; the defaults it sets are `host`, `port`, `authType`,
  `tlsPolicy`, `timeout` and `from`.
- **Auto-discovered authentication with `sslOnConnect`**: because the provider dials TLS itself, `go-mail` does not
  treat the connection as encrypted when auto-discovering the authentication mechanism, and will only select
  SCRAM-SHA-256, SCRAM-SHA-1 or CRAM-MD5. Configure an explicit `authType` when the server offers only PLAIN or LOGIN.

### Fixed

- Previously, enabling TLS built a `tls.Config` with only `InsecureSkipVerify` set, without `ServerName`; connections
  with certificate verification enabled failed with `tls: either ServerName or InsecureSkipVerify must be specified`.
- Client creation and send errors now wrap the underlying error instead of discarding it.
- A failed send leaked a socket, one per failure: go-mail's `Quit()` returns before closing the connection when the
  QUIT command itself fails, and nothing else closed it. `Send` now closes the connection when the quit fails.
- `Config.Bcc` was validated but never applied; the configured recipients are now added to every message created by
  `NewMessage`, after the message options, so they do not replace a BCC address set on the message itself.
- `Config.From` was never applied; messages built without `WithFrom` had no From header. It is now set on every message
  created by `NewMessage`, before the message options, so `WithFrom` still overrides it, and is validated by
  `Validate()` with the previously unused `ErrInvalidFrom`.
- `NewMailer(NewConfig())` failed with `ErrInvalidAuthType`, as the default configuration left `authType` empty and
  `go-mail` rejects an empty authentication type. An empty `authType` is now treated as `noauth`, and `NewConfig()`
  sets it explicitly.

### Migration Notes

- A configuration that sets `tlsInsecureSkipVerify`, `tlsCa`, `tlsCert` or `tlsKey` without `tlsEnable` used to be
  accepted and the settings ignored; it is now rejected with `ErrTLSNotEnabled`. Set `tlsEnable` to keep the intended
  behaviour, or drop the settings.
- Messages built without `WithFrom` now carry the configured `from` address. Callers that relied on setting the sender
  exclusively through `WithFrom` are unaffected; callers that expected no From header need to clear `Config.From`.
- Send errors are wrapped, so `err == smtp.ErrMessage` no longer matches. Use `errors.Is`.
- Connection failures return `ErrSMTPServer` where they previously surfaced as `ErrMessage`.
- A configuration with a `username` and `authType: "noauth"` used to be accepted and sent mail unauthenticated; it is
  now rejected with `ErrCredentialsUnused`. Set the authentication method the server expects, or drop the credentials.
- The exported `ErrClient` was removed. It was never returned by anything, but code referencing it will fail to
  compile; use `ErrCreatingClient`.

## [v0.8.2]

### Security

- Upgraded Go from 1.24.0 to 1.26.3, fixing 15 stdlib vulnerabilities.

## [v0.8.1]

### Changed
- Updated go-mail to version 0.7.1 to mitigate CVE-2025-59937


## [v0.8.0]

### Added
- Initial release of SMTP provider as independent module
- Complete SMTP email functionality
- Full SMTP client implementation with TLS support
- HTML and plain text email support
- Email attachment handling
- SMTP authentication (PLAIN, LOGIN, CRAM-MD5)
- Configuration management with secure credentials
- Bulk email sending capabilities
- Comprehensive test suite with unit tests
- Comprehensive error handling

### Technical Details
- SMTP client implementation with go-mail
- Support for multiple SMTP servers
- Attachment encoding and MIME handling

### Dependencies
- Compatible with Blueprint core framework v0.8.0+
- Requires SMTP server for email delivery

### Migration Notes
- No breaking changes from previous Blueprint versions
- All existing imports continue to work unchanged
