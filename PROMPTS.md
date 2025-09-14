# 0) Initialize repository & tooling

## Prompt for agent:

Create a new Go module github.com/scalland/omnistore. Add basic repo hygiene and tooling.

- Create:
    - go.mod (Go 1.25+)
    - .editorconfig, .gitignore (Go, macOS, Linux, VSCode)
    - Makefile with targets: lint, test, cover, bench, tidy, fmt, vet
    - .golangci.yml with sane defaults (enable errcheck, govet, gosimple, ineffassign, staticcheck)
    - LICENSE (MIT) and CODE_OF_CONDUCT.md
    - CONTRIBUTING.md (short)
- Run go mod tidy.

**Done when:** make lint test passes (empty tests OK).


# 1) Define public API surface (interfaces only)

## Prompt for agent:

Create core interfaces and public types in pkg/omnistore/omnistore.go. Keep zero implementation.

- type Client interface { Put(ctx, bucket, key io.Reader …) … ; Get(ctx, bucket, key) (ReadCloser, meta, error); Delete; Stat; List; Copy; Multipart*; Presign* }
- Define small types:
    - type ObjectMeta struct { Size int64; ETag string; ContentType string; Checksum string; LastModified time.Time; Custom map[string]string }
    
    - type PutOptions struct { ContentType string; Metadata map[string]string; Checksum string; IfNoneMatch bool }

    - type PresignOptions struct { Method string; Expiry time.Duration; ContentType string; Headers map[string]string }
    
    - type ListOptions struct { Prefix string; Delimiter string; Recursive bool; PageSize int }

- Document each method.

**Done when:** go vet passes and docs render via go doc.


# 2) Error model & sentinel errors

## Prompt for agent:

Add pkg/omnistore/errors.go with:

- Sentinel errors: ErrNotFound, ErrAlreadyExists, ErrPreconditionFailed, ErrUnauthorized, ErrForbidden, ErrQuotaExceeded, ErrCanceled, ErrTransient.

- type Error struct { Op, Bucket, Key string; Err error; Temporary bool; RetryAfter time.Duration } and func (e *Error) Error() string, Unwrap() error.

- Helper AsErr(err error) *Error and Is(err, target error) bool.

**Done when:** unit tests in pkg/omnistore/errors_test.go cover wrapping/unwrapping and errors.Is.


# 3) Driver registration (DB/sql-style registry)

## Prompt for agent:

Create a driver registry in pkg/omnistore/registry.go.

- type Driver interface { Name() string; Open(ctx context.Context, cfg any) (Client, error) }

- Package-level Register(d Driver) and Open(ctx, scheme string, cfg any) (Client, error).

- Maintain var drivers = map[string]Driver{} guarded by sync.RWMutex.

- Panic in Register on duplicate.

**Done when:** tests in pkg/omnistore/registry_test.go verify register/open path with a fake driver.


# 4) Config system & DSN parsing

## Prompt for agent:

Add pkg/omnistore/config.go:

- type CommonConfig struct { UserAgent string; RetryMax int; RetryBackoffMin, RetryBackoffMax time.Duration; Logger Logger }

- type Logger interface { Debugf(string, ...any); Infof(...); Warnf(...); Errorf(...) } + NopLogger.

- DSN parser: func ParseDSN(dsn string) (scheme string, cfg map[string]string, error) accepting formats like:

    - s3://access:secret@us-east-1?bucket=myb&endpoint=https://s3.example.com

    - file:///base/path

    - gdrive://token=<…>?folder_id=…

- Return scheme + kv map (don’t bind to structs yet).

**Done when:** tests cover examples and edge cases.

# 5) Retry & backoff utilities

## Prompt for agent:

Create internal/retry/retry.go with Do(ctx, op func() error, opts Options) error, jittered exponential backoff, max attempts, and cancellation awareness. Map ErrTransient to retryable.

**Done when:** deterministic tests with a fake clock pass.


# 6) Streaming helpers & checksum

## Prompt for agent:

Add internal/stream/:

- TeeHash(r io.Reader, algo string) (io.Reader, checksum string, err)

- LimitedReadCloser(rc io.ReadCloser, n int64) io.ReadCloser (enforce size)

- Support SHA256 and MD5.

**Done when:** unit tests verify checksums on small buffers.

# 7) Filesystem driver (baseline)

## Prompt for agent:

Create drivers/filesystem/filesystem.go registering scheme file.

- Config struct: BasePath string.

- Implement Client:

    - Put: create directories, write atomically via temp file + rename.

    - Get: open as ReadCloser plus fill ObjectMeta.

    - Delete, Stat, List (support Prefix, Delimiter, and Recursive), Copy (fs copy).

    - Presign: return unsupported error.

    - Optional simple multipart: treat as single part.

- Normalize keys to avoid path traversal (.., absolute paths).

**Done when:** tests in drivers/filesystem/filesystem_test.go cover Put/Get/Delete/List/Stat and traversal protection.

# 8) S3 driver (AWS SDK v2, MinIO compatible)

## Prompt for agent:
Create drivers/s3/s3.go registering scheme s3.

- Config struct:

    ```go
    type Config struct {
    Region string
    Bucket string
    AccessKeyID string
    SecretAccessKey string
    SessionToken string
    Endpoint string // optional for MinIO/compat
    ForcePathStyle bool
    TLSInsecureSkipVerify bool
    Common omnistore.CommonConfig
    }
    ```

- Use aws-sdk-go-v2 S3 client; support custom endpoint resolver and path-style.

- Implement:

    - Put with ContentType, metadata, IfNoneMatch, optional checksum header (SHA256/MD5).

    - Get, Delete, Stat (HeadObject), List (ListObjectsV2, delimiters), Copy (CopyObject), Presign (using s3/presign), Multipart (Create/Upload/Complete/Abort).

- Map AWS errors to sentinel errors.

**Done when:** unit tests with minio docker (skip in CI if not available) or http recorded tests cover basic ops. Provide drivers/s3/README.md with env vars for local MinIO.


# 9) Example: DSN to Client

# Prompt for agent:
Add pkg/omnistore/open.go: func OpenFromDSN(ctx context.Context, dsn string) (Client, error) that uses ParseDSN and dispatches to registry.Open after converting kv map into driver config structs.

**Done when:** tests cover file:/// and s3:// happy paths.

# 10) Logging hooks & middlewares

## Prompt for agent:
Add pkg/omnistore/middleware.go:

- Define type Middleware func(Client) Client.

- Provide WithLogging(l Logger) Middleware that wraps all calls and logs op, bucket, key, size, latency, and error.

- Provide WithMetrics(provider Provider) (interface only; no impl) emitting counters/timers.

**Done when:** wrapper tested via a fake client.

# 11) Cancellation & timeouts audit

## Prompt for agent:

Ensure every external call honors ctx. Add internal/xctx/withtimeout.go helper WithSoftTimeout(ctx, d) that returns child context and a cancel that converts deadline exceeded to ErrCanceled.

**Done when:** tests validate early cancel behavior on Get/Put via fakes.


# 12) Cross-backend key normalization

## Prompt for agent:
Add pkg/omnistore/keys.go with:

- CleanKey(key string) (string, error) ensuring no leading /, no .., collapse //, forbid control chars.

- Tests with nasty inputs.

**Done when:** all drivers call this before I/O.


# 13) Public examples

## Prompt for agent:
Create examples/basic/main.go:

- Shows: open from DSN, put string, stat, get, list, delete.

- Add examples/presign/main.go for S3.

**Done when:** go run ./examples/basic works against filesystem and a dummy bucket (S3 can be skipped).

# 14) Google Drive driver (token-in, no OAuth flow)

## Prompt for agent:
Create drivers/gdrive/gdrive.go registering gdrive.

- Assume caller passes valid OAuth2 access token and (optionally) refresh token via config; do NOT implement browser flow.

- Use Google Drive v3 REST via googleapis client.

- Model buckets as Drive folders (require FolderID as “bucket”).

- Implement subset: Put, Get, Delete, Stat, List (prefix maps to name startsWith + path traversal under folder), Copy.

- Presign: unsupported.

**Done when:** code compiles and has unit tests using mocked HTTP (no live Google).

# 15) OneDrive driver (token-in, Graph API)

## Prompt for agent:

Create drivers/onedrive/onedrive.go registering onedrive.

- Use Microsoft Graph REST with provided access token and DriveID or Root flags.

- Implement same subset as GDrive.

**Done when:** mocked HTTP tests pass.


# 16) Dropbox driver (short-lived token)

## Prompt for agent:
Create drivers/dropbox/dropbox.go registering dropbox.

- Use Dropbox HTTP API v2 with access token.

- Implement Put/Get/Delete/Stat/List/Copy.

- Presign: unsupported (return error).

**Done when:** mocked tests pass.


# 17) Unified capability flags

## Prompt for agent:
Expose type Capabilities struct { Presign bool; Multipart bool; ServerSideCopy bool; Metadata bool } and func (c Client) Caps() Capabilities via a new small interface CapabilitiesProvider. Drivers implement it; default returns minimal.

**Done when:** used by examples to branch behavior.


# 18) High-level convenience helpers

## Prompt for agent:

Add pkg/omnistore/helpers.go:

- func PutBytes(ctx, c, bucket, key []byte, opt *PutOptions) error

- func GetBytes(ctx, c, bucket, key) ([]byte, ObjectMeta, error)

- func PutFile(ctx, c, bucket, key, path string, opt *PutOptions) error

- func GetFile(ctx, c, bucket, key, outPath string) (ObjectMeta, error)

**Done when:** unit tests with filesystem driver pass.


# 19) ETag & checksum normalization

## Prompt for agent:

Add pkg/omnistore/checksums.go with helpers to normalize ETag quotes and match MD5/SHA256 strings. Ensure S3 multipart ETags are detected and not treated as MD5.

**Done when:** tests for typical S3/MinIO ETags.


# 20) List pagination abstraction

## Prompt for agent:

Return a cursor from List:

```go
type ListPage struct {
  Objects []ObjectMeta // include Key field
  NextCursor string
}
func (c Client) List(ctx, bucket string, opt ListOptions) (ListPage, error)
```

Drivers convert native tokens to NextCursor. Document that empty NextCursor = end.

**Done when:** filesystem simulates pagination via PageSize.



# 21) Copy semantics & across-bucket

## Prompt for agent:

Ensure Copy signature supports same-client bucket->bucket and error out for cross-client copies (or implement stream-copy helper in helpers.go: CopyBetweenClients).

**Done when:** tests cover both paths.


# 22) Presigning options (S3 only)

## Prompt for agent:

Add PresignOptions.Headers support (e.g., x-amz-meta-*) and tests for signed URL generation using AWS presigner with a frozen time.

**Done when:** unit tests assert URL has expected query params.


# 23) Rate limiting middleware

## Prompt for agent:

Add WithRateLimit(rps float64, burst int) middleware using rate.Limiter to wrap client calls.

**Done when:** concurrency test verifies throttling.

# 24) Simple in-memory read-through cache (optional)

## Prompt for agent:

Add optional WithReadCache(maxEntries, maxBytes int) for Get/Stat. Use LRU (e.g., simple custom LRU). Configurable TTL per entry.

**Done when:** tests verify cache hit/miss behavior on filesystem.


# 25) Context-aware progress callbacks

## Prompt for agent:

Introduce type ProgressFn func(transferred int64) and extend PutOptions (and multipart) to support periodic progress updates.

**Done when:** test simulates large writes and counts calls.



# 26) Example CLI (for manual QA)

## Prompt for agent:

Create cmd/objcli with Cobra:

- Commands: put, get, stat, list, delete, presign.

- Flags: --dsn, --bucket, --key, --file, etc.

- Use the library only (no extra logic).

**Done when:** go build ./cmd/objcli works and objcli list --dsn file:///tmp --bucket demo runs.



# 27) Benchmarks

## Prompt for agent:

Add pkg/omnistore/bench_test.go with simple BenchmarkPutGetDelete_File and interface call-overhead benchmark.

**Done when:** go test -bench . ./... runs.



# 28) Fuzz tests (keys & DSN)

## Prompt for agent:

Add fuzzers for CleanKey and ParseDSN ensuring no panics and round-trip invariants.

**Done when:** go test -fuzz=Fuzz -run=^$ ./pkg/omnistore -fuzztime=10s passes.


# 29) Docs: README & godoc examples

## Prompt for agent:

Write a README.md with:

- Overview, features, supported backends

- Quickstart: filesystem and S3 examples

- DSN reference

- Capability matrix table

- Security notes (tokens managed by caller)
  Add inline Example_ functions in pkg/omnistore/examples_test.go.

**Done when:** README renders with code fences and badges (Go Reference, CI).



# 30) CI workflow (GitHub Actions)

## Prompt for agent:

Add .github/workflows/ci.yml:

- Matrix: go: [1.22.x], OS: ubuntu-latest

- Steps: setup-go, checkout, cache, go mod tidy check, lint, test, coverage upload

- Job minio-integration (can be if: false initially) showing how to bring up MinIO with Docker and run S3 tests with env vars.

**Done when:** workflow validates.



# 31) Versioning & changelog

## Prompt for agent:

Add internal/version/version.go and CHANGELOG.md seeded with v0.1.0. Provide make release to tag and push (no publishing automation yet).

**Done when:** make release VERSION=v0.1.0 creates a tag locally (no push).



# 32) Security & compliance notes

## Prompt for agent:

Add SECURITY.md and docs/tokens.md:

- Explain that Google/OneDrive/Dropbox tokens are passed in (no storage).

- Recommend rotating creds and least-privilege IAM for S3.

- Note TLS and endpoint config for S3 compat.

**Done when:** docs added.


# 33) Backward-compatibility guards

## Prompt for agent:

Add pkg/omnistore/internaltest/shims_test.go to ensure interfaces don’t change unexpectedly (compile-time checks using blank identifier assignments).

**Done when:** changing any method signature breaks the build of internaltest.


# 34) Public stability marker

## Prompt for agent:

Add pkg/omnistore/STATUS.md documenting API maturity per method (alpha/beta/stable) and planned changes before v1.0.0.

**Done when:** file exists and referenced from README.


# 35) Example: S3 + MinIO quickstart

## Prompt for agent:

Add hack/minio/docker-compose.yml and hack/minio/README.md for local integration testing. Provide script hack/minio/up.sh and down.sh.

**Done when:** docs show env vars and example DSNs.



# 36) Optional: Server-side encryption knobs (S3)

## Prompt for agent:

Extend S3 PutOptions to accept SSE settings:

```go
type S3PutOptions struct {
  SSE string // "AES256" or "aws:kms"
  SSEKMSKeyID string
  SSEKMSContext map[string]string
}
```

Map to headers when provided.

**Done when:** unit tests assert header wiring.


# 37) Optional: Signed upload/download policies (S3)

## Prompt for agent:
Add helper GeneratePOSTPolicy for browser direct-uploads (policy, signature, form fields). Keep it in drivers/s3/policy.go.

**Done when:** test with fixed time baseline passes.


# 38) Optional: Background multipart manager

## Prompt for agent:
Add pkg/omnistore/multipartmgr/ that can split large streams into parts with concurrency, retries, and progress callbacks. Use only in drivers that opt-in (S3).

**Done when:** benchmark shows improved throughput vs single stream.


# 39) Capability matrix doc generator

## Prompt for agent:
Add cmd/gen-caps that imports all drivers and prints a markdown table of features into docs/capabilities.md.

**Done when:** go run ./cmd/gen-caps > docs/capabilities.md produces a table.


# 40) Final polish pass

## Prompt for agent:
Run make fmt vet lint test cover. Address all lints. Ensure public API has package-level docs and examples. Verify examples/basic works with both file:// and a live MinIO if available.

**Done when:** coverage > 70% (excluding HTTP mocks), golangci-lint green.


# Notes on architecture (for the agent to keep consistent)

- Registry pattern (like database/sql): each backend registers itself; callers open via OpenFromDSN or registry.Open.

- Token-in approach for OAuth backends: the library receives already-acquired access tokens; no browser flows inside the SDK.

- Capabilities advertised per backend to avoid lying about unsupported features.

- Context everywhere, retries only on ErrTransient or transport-layer hints.

- Stable interfaces before v1.0.0 (guarded by compile-time shims).
