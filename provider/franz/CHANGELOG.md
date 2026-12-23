# Changelog

All notable changes to the franz Kafka provider will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

## [v0.14.0] - 2026-12-23

### Security

- The client logs a warning when `authType` `plain` is used without `tlsEnable`, because the credentials are then sent in
  plaintext (#174).

### Breaking changes

- `authType` `oauth` requires an `https` `oauthTokenUrl`, and refuses redirects to an `http` URL, because the client secret
  is sent to it. An `http` URL now fails with `ErrOAuthInsecureTokenURL`. **If you used one, change it and rotate the
  client secret** (#173).

## [v0.13.0] - 2026-12-22

Requires Blueprint core v0.19.0.

### Security

- `authType` `oauth` gets an access token from `oauthTokenUrl` with the client credentials grant. It used to send the
  client secret to the broker as the token. **Rotate the client secret if you used it.**

### Breaking changes

- `authType` `oauth` requires `tlsEnable` and `oauthClientId`. An access token set as `oauthSecret` no longer works.

## [v0.12.0] - 2026-12-11

Requires Blueprint core v0.15.0.

### Breaking changes

- Requires Go 1.27.5 (was 1.26.5), whose standard library fixes CVE-2026-97044, CVE-2026-97047,
  CVE-2026-97048, CVE-2026-97049, CVE-2026-97050 and CVE-2026-97053.
- franz-go v1.22.4 (was v1.18.1) treats a deleted and recreated topic as a hard failure on brokers that
  report topic IDs (Kafka 2.8+): buffered records fail with `UNKNOWN_TOPIC_ID`, fetches for it stop, and
  its old offsets cannot be committed. Restart the producer or consumer after recreating a topic.

### Added

- `ProducerConfig` fields `recordDeliveryTimeout` and `produceRequestTimeout` (`duration.Seconds`,
  whole seconds) and `recordRetries`, mapped to franz-go's `RecordDeliveryTimeout`, `RecordRetries` and
  `ProduceRequestTimeout`. Unset (0), franz-go's defaults apply as before: a record is retried until
  delivered, so `Produce` against an unreachable broker waits for the caller's context. Set
  `recordDeliveryTimeout` or `recordRetries` to have it fail with franz-go's error instead
  (`kgo.ErrRecordTimeout` for the timeout); a failed record fails the others buffered for its
  partition, and the timeout counts `linger`. With
  `idempotent`, the record bounds apply only when failing the record is safe, so a record already sent
  and not answered can still outlive them, unless `allowIdempotentProduceCancellation` is set (#147).
- `ProducerConfig.allowIdempotentProduceCancellation`, mapped to franz-go's
  `AllowIdempotentProduceCancellation`. With `idempotent`, `recordDeliveryTimeout` and `recordRetries`
  can then fail a record already sent and not answered, once its produce request is answered or times
  out after `produceRequestTimeout`, so a produce waits roughly the longer of the two timeouts instead of
  indefinitely. Such a record may have been written, and producing it again can duplicate it. No effect
  without `idempotent`; `Validate` rejects it with a `transactionalId`
  (`ErrIdempotentCancellationWithTransaction`). Off by default.

### Changed

- franz-go upgraded to v1.22.4 and kadm to v1.20.1 (were v1.18.1 and v1.15.0). Notable for this provider:
  - an idempotent producer no longer risks acking a record it never wrote when a context,
    `recordDeliveryTimeout` or `recordRetries` fails a batch the broker had already appended;
  - `kgo.ErrRecordTimeout` now wraps the last error seen while waiting for metadata, so `errors.Is` also
    matches the cause (for example a dial error);
  - committing a transaction resends `EndTxn` until the broker answers or the context ends, instead of
    giving up after 30s;
  - a fetched batch that would decompress to more than 1 GiB stops its partition with an
    `kgo.ErrDecompressTooLarge` error instead of being decoded.

  `startOffset` keeps its meaning: `ConsumeResetOffset` still sets the start offset too.

## [v0.11.0] - 2026-10-11

Requires Blueprint core v0.15.0.

### Breaking changes

- With `tlsEnable`, a `tlsCert` without `tlsKey`, a `tlsKey` without `tlsCert`, or a key password
  without both now fails the producer, consumer and admin `Validate()` with
  `tls.ErrTLSIncompleteKeyPair`, when built with a core release that carries the check (v0.15.0
  or later), whether this provider or the application requires it. They used to be ignored silently:
  the client connected without a client certificate, so a server requiring one rejected the
  handshake and a server only requesting one could accept it without the intended identity. Set both
  `tlsCert` and `tlsKey`, or remove the client certificate settings (#115).

## [v0.10.0] - 2026-10-08

Requires Blueprint core v0.14.0.

### Breaking changes

- TLS settings (`tlsCa`, `tlsCert`, `tlsKey`, `tlsInsecureSkipVerify` or a key password) without
  `tlsEnable` now fail `Validate()` for the producer, consumer and admin configs with
  `tls.ErrTLSNotEnabled`. They used to be ignored silently: the client connected in plaintext,
  and with SASL `plain` sent the password in clear. Set `tlsEnable`, or remove the settings
  (#116).

## [v0.9.0] - 2026-09-27

Requires Blueprint core v0.11.0.

### Changed

- Transactions log errors from aborting buffered records and from the abort in the
  panic-recovery path instead of discarding them.

## [v0.8.5] - 2026-09-20

### Security

- **golang.org/x/crypto**: upgraded from v0.53.0 to v0.57.0, fixing an authentication bypass in `golang.org/x/crypto/ssh` where source-address restrictions on an authorized key were not enforced (CVE-2026-56854).
- Requires Blueprint core v0.10.2, which carries the same upgrades.

## [v0.8.4]

### Added

- Test coverage for mark-then-autocommit: unit tests for the offset-mark map construction and a broker integration test verifying marked offsets are committed by the background committer (no redelivery to a fresh group member).

### Changed

- Extracted the offset-mark map construction in `MarkCommitOffsets` into an internal helper (no API change).

## [v0.8.3]

### Added

#### Consumer
- `ConsumerConfig.AutoCommitMarks`: when enabled (with `AutoCommit`), the background committer commits only offsets marked via `MarkCommitOffsets`, instead of all polled offsets.
- `Consumer.MarkCommitOffsets(records)`: marks the highest offset per partition (offset+1) for background commit. Enables mark-then-autocommit — offsets are committed only after their records are durably processed, keeping the commit round-trip off the hot path.

## [v0.8.2]

### Security

- Upgraded Go from 1.24.0 to 1.26.3, fixing 15 stdlib vulnerabilities.

## [v0.8.1]

### Fixed

- Fixed TOCTOU race in consumer `Poll`/`PollRecords`/`CommitOffsets`/`CommitRecord` where client could be closed mid-operation

## [v0.8.0]

### Added

#### Producer
- Synchronous message production with `Produce()` returning detailed results
- Asynchronous message production with `ProduceAsync()` and callbacks
- JSON serialization helpers: `ProduceJSON()` and `ProduceJSONAsync()`
- Fluent record builder with `NewRecord()`, `WithKey()`, `WithTopic()`, `WithPartition()`, `WithTimestamp()`, `WithHeader()`, `WithHeaders()`
- Configurable batching: max records, max bytes, and linger time
- Acknowledgment modes: none, leader, all (ISR)
- Compression support: none, gzip, snappy, lz4, zstd
- Idempotent producer support for exactly-once semantics
- `Flush()` method to wait for buffered records

#### Transactions
- Full transaction support with `BeginTransaction()`, `Commit()`, and `Abort()`
- Convenience method `Transact()` for automatic commit/abort with panic recovery
- Batch transaction helper `TransactRecords()` for producing multiple records atomically

#### Consumer
- Poll-based consumption with `Poll()` and `PollRecords()`
- Multiple consumption patterns:
  - Single record processing with `Consume()`
  - Batch processing by partition with `ConsumeBatches()`
  - Full fetch handling with `ConsumeFetches()` for high-throughput scenarios
  - Channel-based consumption with `ConsumeChannel()`
- Consumer group support with configurable session timeout, rebalance timeout, and heartbeat interval
- Automatic offset commit with configurable interval
- Manual offset commit: `CommitOffsets()`, `CommitRecord()`, `CommitBatch()`
- Pause/resume functionality for topics and partitions
- Configurable start offset: earliest or latest
- Configurable isolation levels: read uncommitted or read committed
- Configurable fetch settings: min bytes, max bytes, max wait time

#### Admin Client
- Topic management:
  - `CreateTopics()` with partition count, replication factor, and custom configs
  - `DeleteTopics()` for topic removal
  - `ListTopics()` and `DescribeTopics()` for topic inspection
  - `TopicExists()` for existence checks
- Broker management:
  - `ListBrokers()` for cluster topology inspection
- Consumer group management:
  - `ListGroups()` and `DescribeGroups()` for group inspection
  - `DeleteGroups()` for group removal

#### Authentication
- Plain text authentication (SASL/PLAIN)
- SCRAM-SHA-256 authentication
- SCRAM-SHA-512 authentication
- AWS MSK IAM authentication with explicit credentials or default credential chain
- OAuth/OIDC OAUTHBEARER authentication

#### Security
- TLS/SSL support via embedded `tlsProvider.ClientConfig`
- Secure credential handling via `secure.DefaultCredentialConfig`
- Automatic credential cleanup from memory after use

#### Configuration
- Sensible defaults for all configuration options
- Connection settings: dial timeout, request timeout, retry backoff, max retries
- Validation methods for all configuration types
- JSON-serializable configuration structures

#### Observability
- Structured logging with `log.Logger` integration
- Specialized loggers for producer, consumer, and admin operations
- Error logging with contextual information (topic, partition, offset)

#### General
- Thread-safe client operations with mutex protection
- Context-aware operations throughout
- Graceful connection state checking with `IsConnected()`
- Access to underlying franz-go client for advanced use cases
