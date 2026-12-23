# MQTT Provider Changelog

All notable changes to the Blueprint MQTT provider will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/).

## [Unreleased]

## [v0.12.1] - 2026-12-23

### Security

- `NewClient` logs a warning when a password is used with protocol `tcp` and no `tlsEnable`, because it is then sent in
  plaintext (#174).

## [v0.12.0] - 2026-12-22

Requires Blueprint core v0.15.0 or later.

### Fixed

- `Retain` (`retain`) is applied. Before, every message was published as retained, whatever the setting (#160).

### Breaking changes

- With the default `Retain: false`, the broker no longer keeps the last message of a topic for later subscribers. Set
  `Retain: true` if they rely on it. Messages retained by earlier releases stay on the broker until replaced: to clear
  one, publish an empty message to its topic with `Retain: true`.
- Requires Go 1.27.5 (was 1.26.5), whose standard library fixes CVE-2026-97044, CVE-2026-97047,
  CVE-2026-97048, CVE-2026-97049, CVE-2026-97050 and CVE-2026-97053.

## [v0.11.0] - 2026-10-11

Requires Blueprint core v0.15.0.

### Security

- **golang.org/x/net**: upgraded from v0.58.0 to v0.60.0, fixing CVE-2026-78669 (HTTP/2; rated HIGH).
  It is an indirect dependency.

### Breaking changes

- With `tlsEnable`, a `tlsCert` without `tlsKey`, a `tlsKey` without `tlsCert`, or a key password
  without both now fails `Validate()` with `tls.ErrTLSIncompleteKeyPair`, when built with a core
  release that carries the check (v0.15.0 or later), whether this provider or the application requires
  it. They used to be ignored silently: the client connected without a client certificate, so a
  server requiring one rejected the handshake and a server only requesting one could accept it
  without the intended identity. Set both `tlsCert` and `tlsKey`, or remove the client certificate
  settings (#115).

## [v0.10.0] - 2026-10-08

Requires Blueprint core v0.14.0.

### Breaking changes

- TLS settings (`tlsCa`, `tlsCert`, `tlsKey`, `tlsInsecureSkipVerify` or a key password) without
  `tlsEnable` now fail `Validate()` with `tls.ErrTLSNotEnabled`. They used to be ignored
  silently: with protocol `tcp` the client connected in plaintext, username and password
  included; with protocol `ssl` it used TLS without the CA, client certificate or skip-verify
  setting. Set `tlsEnable`, or remove the settings (#116).

## [v0.9.0] - 2026-09-27

Requires Blueprint core v0.11.0.

### Changed

- Code-quality fixes from enabling golangci-lint (unchecked errors made explicit, staticcheck
  simplifications, dead unexported code removed); no API changes.

## [v0.8.2] - 2026-09-20

### Security

- **golang.org/x/crypto**: upgraded from v0.53.0 to v0.57.0, fixing an authentication bypass in `golang.org/x/crypto/ssh` where source-address restrictions on an authorized key were not enforced (CVE-2026-56854).
- Requires Blueprint core v0.10.2, which carries the same upgrades.

## [v0.8.1]

### Security

- Upgraded Go from 1.23.0 to 1.26.3, fixing 15 stdlib vulnerabilities.
- Upgraded `go.opentelemetry.io/otel/sdk` to v1.43.0, fixing PATH hijacking (CVE-2026-24051, CVE-2026-39883).
- Upgraded `go.opentelemetry.io/otel` to v1.43.0, fixing baggage header DoS (CVE-2026-29181).

## [v0.8.0]

### Added
- Initial release of MQTT provider as independent module
- IoT messaging protocol support (MQTT 3.1.1 and 5.0)
- Publisher and subscriber functionality
- QoS levels support (0, 1, 2)
- Last Will and Testament (LWT) support
- Configuration management with TLS/SSL
- Integration tests with testcontainers
- Comprehensive error handling

### Technical Details
- Full MQTT client implementation
- Support for retained messages
- Connection keep-alive and auto-reconnect
- Topic filtering and wildcards
- Graceful shutdown handling

### Dependencies
- Compatible with Blueprint core framework v0.8.0+
- Requires MQTT broker (Mosquitto, EMQX, etc.)

### Migration Notes
- No breaking changes from previous Blueprint versions
- All existing imports continue to work unchanged