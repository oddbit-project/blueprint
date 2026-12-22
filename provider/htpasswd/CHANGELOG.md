# HTPasswd Provider Changelog

All notable changes to the Blueprint HTPasswd provider will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/).

## [Unreleased]

## [v0.12.0] - 2026-12-22

### Security

- `VerifyUser` takes as long for a user that does not exist, or is disabled, as for one that exists, so the response time
  no longer reveals usernames. If a file has hashes of different types or costs, every failed login computes one of
  each.
- Hashes of type `HashTypeCrypt` can no longer be created: `HashCrypt`, `HashPassword` and `AddUserWithHash` return
  `ErrCryptUnsupported`. They were a fast MD5-based construction, not DES crypt. Existing hashes still verify; replace
  them, for example with bcrypt. DES crypt hashes of Apache have never been supported.


## [v0.11.0] - 2026-12-22

### Security

- An unsupported hash (`$6$...`, `{SSHA}...`) or a disabled account (`*`, `!`) is no longer compared as a plaintext
  password. It is detected as the new `HashTypeUnknown` and never matches.
- Passwords are limited to 1024 bytes (`MaxPasswordLength`). Verifying a very long one against an APR1 hash used
  seconds of CPU.

### Breaking changes

- Plaintext passwords that start with `$`, `{`, `*` or `!`, or have 20 characters and start with
  `_`, no longer match, and cannot be created.

## [v0.10.0] - 2026-12-22

### Security

- `ValidateUsername` rejects control characters, leading or trailing whitespace and a leading `#`, and
  `AddUser` rejects line breaks in the hash. A username such as `"\nadmin"` was written as a separate
  `admin` entry, which replaced that user's password when the file was read again.

### Breaking changes

- Requires Go 1.27.5 (was 1.26.5), whose standard library fixes CVE-2026-97044, CVE-2026-97047,
  CVE-2026-97048, CVE-2026-97049, CVE-2026-97050 and CVE-2026-97053.

## [v0.9.0] - 2026-09-27

Requires Blueprint core v0.11.0.

### Fixed

- `Write` returns the error from the final buffer flush (e.g. disk full) instead of reporting
  success after losing data.

## [v0.8.3] - 2026-09-20

### Security

- **golang.org/x/crypto**: upgraded from v0.53.0 to v0.57.0, fixing an authentication bypass in `golang.org/x/crypto/ssh` where source-address restrictions on an authorized key were not enforced (CVE-2026-56854).

## [v0.8.2]

### Security

- Upgraded Go from 1.23.0 to 1.26.3, fixing 15 stdlib vulnerabilities.

## [v0.8.1]

### Added
- Experimental Argon2 support


## [v0.8.0]

### Added
- Initial release of HTPasswd provider as independent module
- HTTP basic authentication support
- HTPasswd file format compatibility
- Multiple password hashing algorithms (bcrypt, MD5, SHA1)
- User management operations (add, update, delete)
- File-based credential storage
- Integration with HTTP server authentication middleware
- Configuration management for auth files
- Password validation and verification
- Secure credential handling
- Sample applications demonstrating usage
- Comprehensive error handling

### Technical Details
- HTPasswd file parser and generator
- Support for Apache-compatible password formats
- Thread-safe user management operations
- File monitoring for credential updates
- Memory caching for performance
- Graceful shutdown handling

### Dependencies
- Compatible with Blueprint core framework v0.8.0+
- Optional integration with HTTP server provider for authentication

### Migration Notes
- No breaking changes from previous Blueprint versions
- All existing imports continue to work unchanged