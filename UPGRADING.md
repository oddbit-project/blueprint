# Upgrading

What to change in an application when it moves to a new version. For the full list of changes, see the changelog of each
module.

## 2026-12-24

### provider/clickhouse v0.16.0

**Reading `NULL` into a plain field returns an error.** Before, the field stayed empty. The error appears only when a row contains
`NULL`, so tests may not find it: check every struct that reads a `Nullable` column, and every query that can return `NULL`,
such as one with `join_use_nulls`.

```go
// before
type User struct {
    Email string `ch:"email"` // Nullable(String)
}

// after
type User struct {
    Email *string `ch:"email"` // or sql.Null[string]
}
```

To keep the empty value, change the query instead: `SELECT ifNull(email, '') AS email`.

**Placeholders inside quotes and comments are not replaced.** This applies to hand-written SQL in `RawExec`, `Select` and the
`Querier`. No error is returned, and the arguments after it move to the wrong placeholders. Take the placeholder out of
the quotes: write `toIntervalDay(?)` instead of `INTERVAL '?' DAY`.

**A context deadline no longer sets `max_execution_time`.** clickhouse-go used to set it to the deadline plus 5 seconds. The client
still sends a cancel request when the context ends, but the server has no limit of its own. If you need one, set
`max_execution_time` in the `settings` of the client.

**Calls made directly on `Client.Conn` write some values in another way.** The repository and the `Querier` write them as before.

| Type | Before | Now |
|---|---|---|
| `float64`, `float32` | `0.29` | a cast to `Float64` or `Float32`: a `Decimal(38, 2)` column then stores `0.28`. Use `decimal.Decimal` |
| `[]byte` | an array of numbers | a string |
| `time.Duration` | `1h30m0s` | `01:30:00` |
| `*big.Int` | a string | a wide integer, such as `toInt128('1')` |

**Values for `{name:Type}` parameters are sent in another way.** Do not escape strings yourself: clickhouse-go now does it.
`clickhouse.DateNamed` sends the instant, and not the date and time in the zone of the value. Other types than strings are now
accepted, but pass `[]byte` and `time.Duration` as strings in the format that the server expects.

**Mocks need new methods**: `QueryFormat` and `InsertFormat` in `driver.Conn`, and `HasData` in `driver.Rows`.

## 2026-12-23: security release

| Module | Check your code if |
|---|---|
| httpserver v0.15.0 | you open an uploaded file after the handler returns, or store the logged-in user without `SetIdentity` |
| clickhouse v0.15.0 | you pass structs to `InsertAsync`, `RawExec`, `Select` or the `Querier` |
| s3 v0.15.0 | you set HTTP or `x-amz-*` headers through `Metadata` |
| franz v0.14.0 | you use `authType` `oauth` with an `http` token URL |
| nats v0.13.0 | a requester relies on the empty reply after a handler error |
| metrics v0.10.0, smtp v0.12.0 | you build with a Go version older than 1.27.5 |
| kafka v0.12.1, mqtt v0.12.1 | nothing: they only log a warning when a password is sent without TLS |

### provider/httpserver v0.15.0

**Uploaded files are deleted when the request ends.** Normal uploads need no change: a handler that reads an upload, saves
it with `c.SaveUploadedFile` or sends it elsewhere before it returns works as before.

Code that opens the upload after the handler has returned must change. It fails for uploads over 32 MB (the default), which
are kept in a temporary file; smaller ones stay in memory.

```go
// before: process opens the upload when its temporary file is already deleted
func upload(c *gin.Context) {
    file, err := c.FormFile("file")
    // ...
    go process(file)
    c.Status(http.StatusAccepted)
}

// after: save the upload, and process the saved file
func upload(c *gin.Context) {
    file, err := c.FormFile("file")
    // ...
    path := filepath.Join(uploadDir, uuid.NewString())
    if err = c.SaveUploadedFile(file, path); err != nil {
        // ...
    }
    go process(path) // deletes the file when it is done
    c.Status(http.StatusAccepted)
}
```

On a gin router that you create yourself, middleware registered before `HTTPLogMiddleware` or `CSRFProtection` cannot open
the upload after `c.Next()` either.

Earlier versions left the temporary files on disk. Delete the old `multipart-*` files from the temporary directory of the
server.

**Anonymous sessions are limited.** Sessions with an identity (`SetIdentity`) are not affected. A session that holds the user in
a value of its own counts as anonymous: when there are more than 100,000, the least recently used ones are deleted, and
their users are logged out. Use the identity instead:

```go
// before
sess.Set("user_id", user.ID)
loggedIn := sess.Has("user_id")

// after
sess.SetIdentity(user.ID)
loggedIn := sess.HasIdentity()
```

Users who are logged in during the upgrade have no identity yet, and must log in again. If you cannot change the code, set a
higher `MaxAnonymousSessions` in the session `Config`, or a negative value for no limit. A custom `SessionStore` is not
limited, and must set its own limits.

**IPv6 clients share a rate limit per /64 network.** Users of the same IPv6 network, such as an office, now share one limit,
as they already do with IPv4 behind NAT.

### provider/clickhouse v0.15.0

**`InsertAsync` rejects struct values** with `gohan.ErrUnsafeValue`, such as a struct for a `Tuple` column, `clickhouse.Variant`
or `clickhouse.JSON`. Before, ClickHouse normally discarded the row without an error, so check whether rows are missing. Use
`Insert` for these records.

`RawExec`, `Select`, the `Querier` and datasets built with `Prepared(true)` reject structs too. All of them also reject types
that are not strings and implement `error` or `fmt.Formatter`. `time.Time`, and types that implement `fmt.Stringer` or
`driver.Valuer`, still work, unless `Value` returns one of the rejected values.

**Map keys whose type is a string with an `Error` method** are sent as the string itself, not as the text of `Error`.

### provider/s3 v0.15.0

**Uploads and copies reject metadata names that S3 reads as other headers**, with `ErrInvalidMetadata`. Ordinary names, with or
without the `x-amz-meta-` prefix, work as before. Replace the others:

| Name in `Metadata` | Use instead |
|---|---|
| `Content-Type`, `Content-Encoding`, `Content-Disposition`, `Content-Language`, `Cache-Control` | the option with the same name, such as `ContentType` |
| `x-amz-storage-class` | `StorageClass` |
| `x-amz-server-side-encryption*` | `ServerSideEncryption` and the other encryption options |
| `x-amz-object-lock-mode`, `x-amz-object-lock-retain-until-date` | `LockMode` and `RetainUntilDate` |
| `x-amz-acl`, `x-amz-grant-*` | no option: use a bucket policy |
| `Expires`, `x-amz-website-redirect-location`, `x-amz-checksum-*` | no option |

Uploads already rejected most of these names. New for uploads are `x-amz-acl` and `x-amz-grant-*`; copies accepted all of them.

### provider/franz v0.14.0

**`oauthTokenUrl` must use `https`** when `authType` is `oauth`. An `http` URL fails with `ErrOAuthInsecureTokenURL`, and redirects to one are refused. If you
used an `http` URL, change it and rotate the client secret, which was sent in plaintext.

### provider/nats v0.13.0

**`Consumer.Subscribe` sends no reply when the handler returns an error.** The requester now times out, instead of taking an empty
reply for a success. To report a failure at once, publish a reply in the handler.

### provider/metrics v0.10.0 and provider/smtp v0.12.0

Both require Go 1.27.5, whose standard library has security fixes. The earlier versions required Go 1.26.5.
