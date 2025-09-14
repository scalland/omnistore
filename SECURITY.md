# Security Policy

## Supported Versions

We take security seriously and provide security updates for the following versions:

| Version | Supported          |
| ------- | ------------------ |
| 0.1.x   | :white_check_mark: |
| < 0.1   | :x:                |

## Reporting a Vulnerability

If you discover a security vulnerability, please report it responsibly:

### Private Reporting (Preferred)

1. **Email**: Send details to security@scalland.com
2. **GitHub Security Advisories**: Use the "Report a vulnerability" option in the Security tab
3. **Include**:
   - Detailed description of the vulnerability
   - Steps to reproduce the issue
   - Potential impact assessment
   - Suggested fix (if any)

### Response Timeline

- **Acknowledgment**: Within 48 hours
- **Initial Assessment**: Within 7 days
- **Fix Development**: Within 30 days (severity dependent)
- **Public Disclosure**: After fix is released (coordinated disclosure)

### What to Expect

1. **Confirmation**: We'll confirm receipt of your report
2. **Assessment**: We'll assess the vulnerability's validity and severity
3. **Fix Development**: We'll develop and test a fix
4. **Release**: We'll release a patched version
5. **Disclosure**: We'll publicly disclose the vulnerability with proper attribution

## Security Best Practices for Users

### Credential Management

- **Never hard-code credentials** in source code
- Use environment variables or secure credential stores
- Rotate credentials regularly
- Use least-privilege access policies
- Monitor credential usage

### Token Security

- **OAuth Tokens**: Store securely, implement refresh logic
- **API Keys**: Use separate keys per environment
- **Scope Limitation**: Request minimal required permissions
- **Expiration**: Use short-lived tokens when possible

### Network Security

- **TLS**: Always use HTTPS/TLS in production
- **Certificate Validation**: Don't skip TLS verification
- **Private Networks**: Use VPNs or private networks when possible
- **Firewall Rules**: Restrict network access appropriately

### Input Validation

The library provides built-in protection against:
- Path traversal attacks (../, absolute paths)
- Control character injection
- Oversized inputs
- Invalid key formats

### Storage Security

- **Encryption at Rest**: Enable encryption for cloud storage
- **Backup Security**: Encrypt backups and test restoration
- **Access Logs**: Monitor storage access patterns
- **Data Classification**: Classify and handle sensitive data appropriately

## Known Security Considerations

### Path Traversal Protection

The library automatically validates all object keys to prevent:
- Relative path traversal (`../`, `./`)
- Absolute path references (`/etc/passwd`)
- Control character injection (`\x00`, `\x1F`)
- Empty or whitespace-only keys

### DSN Security

Data Source Names (DSNs) are validated to prevent:
- Control character injection in URLs
- Malformed URL parsing attacks
- Parameter pollution

### Memory Safety

- Streaming operations minimize memory usage
- Large files are processed in chunks
- Context cancellation prevents memory leaks
- Connection pooling is properly managed

### Concurrent Access

- All operations are thread-safe
- Proper locking prevents race conditions
- Context cancellation is respected
- Resource cleanup is guaranteed

## Security Features

### Built-in Protections

- **Key Validation**: Automatic path traversal prevention
- **Input Sanitization**: Control character filtering
- **Context Support**: Timeout and cancellation handling
- **Error Wrapping**: Safe error message handling
- **Resource Cleanup**: Automatic connection management

### Middleware Security

- **Rate Limiting**: Prevent abuse and DoS attacks
- **Logging**: Secure logging without credential exposure
- **Metrics**: Safe metric collection
- **Caching**: Secure cache key generation

### Driver-Specific Security

#### Filesystem Driver
- Path normalization and validation
- Atomic file operations
- Temporary file cleanup
- Permission validation

#### S3 Driver
- AWS SDK v2 security features
- IAM role support
- Server-side encryption options
- Bucket policy compliance

#### Cloud Provider Drivers
- OAuth 2.0 token management
- API rate limiting compliance
- Secure HTTP client configuration
- Error handling without data leakage

## Compliance

### Standards Adherence

- **OWASP**: Follows OWASP secure coding practices
- **NIST**: Aligns with NIST cybersecurity framework
- **SOC 2**: Supports SOC 2 compliance requirements
- **GDPR**: Provides tools for GDPR compliance

### Audit Features

- Comprehensive logging options
- Detailed error reporting
- Operation tracing support
- Compliance-ready metrics

### Data Handling

- **No Data Storage**: Library doesn't store user data
- **In-Transit Protection**: TLS encryption support
- **At-Rest Options**: Integration with cloud encryption
- **Access Control**: Fine-grained permission support

## Security Testing

### Automated Testing

- Static analysis with gosec
- Fuzz testing for input validation
- Dependency vulnerability scanning
- CI/CD security gates

### Manual Review

- Code review for security issues
- Penetration testing coordination
- Third-party security audits
- Regular security assessments

## Responsible Disclosure

We believe in responsible disclosure and work with security researchers to:

- Acknowledge security contributions
- Provide appropriate attribution
- Coordinate disclosure timelines
- Share security improvements with the community

## Security Updates

Security updates are distributed through:

- GitHub Releases with security labels
- Security advisories for critical issues
- Package manager security notifications
- Community security announcements

## Contact

For security-related questions or concerns:

- **Security Team**: security@scalland.com
- **General Questions**: Use GitHub Issues (for non-sensitive topics)
- **Security Reports**: Use private channels only

Thank you for helping keep omnistore secure!