# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- Initial implementation of omnistore library

## [0.1.0] - 2024-12-XX

### Added
- Core omnistore interfaces and types
- Driver registration system (database/sql pattern)
- Filesystem driver with path traversal protection
- AWS S3 driver with SDK v2 support
- Google Drive driver (OAuth token-based)
- OneDrive driver (Microsoft Graph API)
- Dropbox driver (HTTP API v2)
- Error model with sentinel errors
- Configuration system with DSN parsing
- Retry and backoff utilities
- Streaming helpers with checksums (SHA256, MD5)
- Logging and metrics middleware
- Rate limiting middleware
- Read-through caching middleware
- Progress callback support for uploads/downloads
- Key normalization and validation
- Cross-backend capability detection
- List pagination with cursor support
- High-level convenience helpers (PutBytes, GetBytes, PutFile, GetFile)
- Pre-signed URL support (S3 only)
- Multipart upload support (S3 only)
- Server-side copy operations
- Context-aware operations with cancellation
- Comprehensive test suite with >70% coverage
- Benchmark suite for performance testing
- Fuzz tests for security validation
- CLI tool (objcli) for manual operations
- Examples and documentation

### Security
- Path traversal protection in all drivers
- Input validation for keys and DSN parameters
- Control character filtering in DSN parsing
- No credential storage - token-in approach for OAuth

### Changed
- N/A (initial release)

### Deprecated
- N/A (initial release)

### Removed
- N/A (initial release)

### Fixed
- N/A (initial release)

## Release Notes

### v0.1.0 - Initial Release

This is the initial release of omnistore, a unified Go library for object storage operations across multiple cloud providers and storage backends.

**Key Features:**
- **Unified Interface**: Single API for filesystem, AWS S3, Google Drive, OneDrive, and Dropbox
- **Security First**: Path traversal protection and comprehensive input validation
- **Performance**: Built-in caching, rate limiting, and progress tracking
- **Production Ready**: Comprehensive test coverage, benchmarks, and fuzz testing
- **Developer Friendly**: Extensive documentation, examples, and CLI tool

**Supported Backends:**
- Filesystem: Local file storage with atomic operations
- AWS S3: Full S3 API support including presigning and multipart uploads
- Google Drive: OAuth-based access to Drive API v3
- OneDrive: Microsoft Graph API integration
- Dropbox: HTTP API v2 support

**Getting Started:**
```bash
go get github.com/scalland/omnistore
```

See the [README.md](README.md) for usage examples and documentation.

**Breaking Changes:** None (initial release)

**Migration Guide:** N/A (initial release)

**Known Issues:**
- Cloud provider drivers require manual OAuth token management
- MinIO integration tests disabled by default in CI
- Some advanced S3 features not yet implemented (SSE, bucket policies)

**Contributors:**
- Initial implementation and design

---

## Version Support Policy

We follow semantic versioning (SemVer):
- **Major version (X.y.z)**: Breaking changes to public APIs
- **Minor version (x.Y.z)**: New features, backwards compatible
- **Patch version (x.y.Z)**: Bug fixes, backwards compatible

### Compatibility Promise

Before reaching v1.0.0:
- Minor versions (0.Y.z) may include breaking changes
- We will document all breaking changes in this changelog
- We will provide migration guides for significant changes

After v1.0.0:
- Major versions will be required for breaking changes
- Minor versions will be backwards compatible
- We will maintain compatibility for at least one major version

### Support Timeline

- **Current major version**: Full support (new features, bug fixes, security updates)
- **Previous major version**: Security updates and critical bug fixes for 12 months
- **Older versions**: Community support only

For enterprise support options, please contact the maintainers.