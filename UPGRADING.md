# Upgrading

What to change in an application when it moves to a new version. For the full list of changes, see the changelog of each
module.

## 2026-12-23: security release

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

**Anonymous sessions are limited.** Sessions with an identity (`SetIdentity`) are not affected. If the application stores the
user in a session value of its own, and can have more than 100,000 sessions, use `SetIdentity` or set a higher
`MaxAnonymousSessions`. Otherwise the least recently used sessions are deleted.

**IPv6 clients share a rate limit per /64 network.** Users of the same IPv6 network, such as an office, now share one limit,
as they already do with IPv4 behind NAT.

### provider/clickhouse v0.15.0

**`InsertAsync` rejects struct values** with `gohan.ErrUnsafeValue`, including `clickhouse.Variant` and `clickhouse.JSON`, and
types that are not strings and implement `error` or `fmt.Formatter`. Use `Insert` for these records. `RawExec`, `Select` and the
`Querier` reject them too. `time.Time`, and types that implement `fmt.Stringer` or `driver.Valuer`, still work.

**Map keys whose type is a string with an `Error` method** are sent as the string itself, not as the text of `Error`.

### provider/s3 v0.15.0

**Uploads and copies reject metadata names that S3 reads as other headers** with `ErrInvalidMetadata`, such as `Content-Type` or
`x-amz-acl`. If a copy sets `Metadata["Content-Type"]`, use the `ContentType` option. There is no option for ACLs or website
redirects: use a bucket policy instead of `x-amz-acl` and `x-amz-grant-*`.

### provider/franz v0.14.0

**`oauthTokenUrl` must use `https`.** An `http` URL fails with `ErrOAuthInsecureTokenURL`, and redirects to one are refused. If you
used an `http` URL, change it and rotate the client secret, which was sent in plaintext.

### provider/nats v0.13.0

**`Consumer.Subscribe` sends no reply when the handler returns an error.** The requester now times out, instead of taking an empty
reply for a success. To report a failure at once, publish a reply in the handler.

### provider/metrics v0.10.0 and provider/smtp v0.12.0

Both require Go 1.27.5.
