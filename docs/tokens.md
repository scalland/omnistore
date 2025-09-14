# Token Management Guide

This document explains how to securely manage authentication tokens for cloud storage providers when using omnistore.

## Overview

Omnistore follows a **token-in** approach for cloud provider authentication:
- The library does NOT handle OAuth flows or token acquisition
- You must provide valid access tokens obtained through your own authentication process
- Tokens are passed via DSN (Data Source Name) strings or configuration

## Supported Authentication Methods

### Google Drive

**Token Type**: OAuth 2.0 Access Token + Refresh Token

```go
// Basic access token
dsn := "gdrive://token=ya29.EXAMPLE_ACCESS_TOKEN?folder_id=root"

// With refresh token (recommended)
dsn := "gdrive://token=ya29.ACCESS_TOKEN&refresh_token=1//REFRESH_TOKEN?folder_id=root"
```

**Obtaining Tokens**:
1. Create a project in Google Cloud Console
2. Enable the Google Drive API
3. Create OAuth 2.0 credentials
4. Implement OAuth flow in your application
5. Exchange authorization code for tokens

**Required Scopes**:
- `https://www.googleapis.com/auth/drive.file` (recommended)
- `https://www.googleapis.com/auth/drive` (full access)

### OneDrive

**Token Type**: OAuth 2.0 Access Token

```go
dsn := "onedrive://token=EwBIA8l6AAAU...&drive_id=b!EXAMPLE_DRIVE_ID"
```

**Obtaining Tokens**:
1. Register app in Azure AD
2. Configure Microsoft Graph permissions
3. Implement OAuth 2.0 authorization code flow
4. Request tokens from Microsoft identity platform

**Required Permissions**:
- `Files.ReadWrite` (recommended)
- `Files.ReadWrite.All` (broader access)

### Dropbox

**Token Type**: OAuth 2.0 Access Token

```go
dsn := "dropbox://token=sl.EXAMPLE_ACCESS_TOKEN"
```

**Obtaining Tokens**:
1. Create app in Dropbox App Console
2. Configure OAuth 2.0 settings
3. Implement authorization flow
4. Exchange authorization code for access token

**Required Scopes**:
- `files.content.write` and `files.content.read`

### AWS S3

**Token Type**: Access Key + Secret Key (or IAM Role)

```go
// Access key credentials
dsn := "s3://AKIAIOSFODNN7EXAMPLE:wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY@us-west-2"

// With session token (STS)
dsn := "s3://access_key:secret_key@region?session_token=TOKEN"
```

**Best Practices**:
- Use IAM roles when running on AWS infrastructure
- Use temporary credentials (STS) when possible
- Implement least-privilege access policies

## Security Best Practices

### Token Storage

**❌ DON'T DO**:
```go
// Never hard-code tokens
client, err := omnistore.OpenFromDSN(ctx, "gdrive://token=ya29.hardcoded_token")
```

**✅ DO**:
```go
// Use environment variables
token := os.Getenv("GDRIVE_TOKEN")
dsn := fmt.Sprintf("gdrive://token=%s?folder_id=root", token)
client, err := omnistore.OpenFromDSN(ctx, dsn)
```

**✅ BETTER**:
```go
// Use secure credential stores
import "github.com/aws/aws-sdk-go-v2/config"

// For cloud environments
creds, err := config.LoadDefaultConfig(context.TODO())

// For local development
vault := NewHashiCorpVault()
token, err := vault.GetSecret("google-drive-token")
```

### Token Rotation

**Implement Automatic Refresh**:
```go
type TokenManager struct {
    refreshToken string
    accessToken  string
    expiresAt    time.Time
    mu           sync.RWMutex
}

func (tm *TokenManager) GetValidToken() (string, error) {
    tm.mu.RLock()
    if time.Now().Before(tm.expiresAt.Add(-5*time.Minute)) {
        token := tm.accessToken
        tm.mu.RUnlock()
        return token, nil
    }
    tm.mu.RUnlock()

    // Refresh token
    return tm.refreshAccessToken()
}
```

### Environment-Specific Configuration

```bash
# Development
export GDRIVE_TOKEN="ya29.dev_token"
export GDRIVE_FOLDER_ID="dev_folder"

# Staging
export GDRIVE_TOKEN="ya29.staging_token"
export GDRIVE_FOLDER_ID="staging_folder"

# Production
export GDRIVE_TOKEN="ya29.prod_token"
export GDRIVE_FOLDER_ID="prod_folder"
```

## Token Acquisition Examples

### Google Drive OAuth Flow

```go
package main

import (
    "context"
    "encoding/json"
    "fmt"
    "net/http"

    "golang.org/x/oauth2"
    "golang.org/x/oauth2/google"
)

func getGoogleDriveToken() (*oauth2.Token, error) {
    config := &oauth2.Config{
        ClientID:     "your-client-id.googleusercontent.com",
        ClientSecret: "your-client-secret",
        RedirectURL:  "http://localhost:8080/callback",
        Scopes:       []string{"https://www.googleapis.com/auth/drive.file"},
        Endpoint:     google.Endpoint,
    }

    // Step 1: Get authorization URL
    authURL := config.AuthCodeURL("state", oauth2.AccessTypeOffline)
    fmt.Printf("Visit this URL: %s\n", authURL)

    // Step 2: Handle callback and exchange code for token
    // (Implementation depends on your application type)

    return token, nil
}
```

### Microsoft OneDrive OAuth Flow

```go
func getOneDriveToken() (*oauth2.Token, error) {
    config := &oauth2.Config{
        ClientID:     "your-application-id",
        ClientSecret: "your-client-secret",
        RedirectURL:  "http://localhost:8080/callback",
        Scopes:       []string{"https://graph.microsoft.com/Files.ReadWrite"},
        Endpoint: oauth2.Endpoint{
            AuthURL:  "https://login.microsoftonline.com/common/oauth2/v2.0/authorize",
            TokenURL: "https://login.microsoftonline.com/common/oauth2/v2.0/token",
        },
    }

    // Similar OAuth flow as Google Drive
    return token, nil
}
```

### Dropbox OAuth Flow

```go
func getDropboxToken() (*oauth2.Token, error) {
    config := &oauth2.Config{
        ClientID:     "your-app-key",
        ClientSecret: "your-app-secret",
        RedirectURL:  "http://localhost:8080/callback",
        Scopes:       []string{"files.content.write", "files.content.read"},
        Endpoint: oauth2.Endpoint{
            AuthURL:  "https://www.dropbox.com/oauth2/authorize",
            TokenURL: "https://www.dropbox.com/oauth2/token",
        },
    }

    // OAuth flow implementation
    return token, nil
}
```

## Production Deployment

### Container Environments

```dockerfile
# Dockerfile
FROM golang:1.22-alpine AS builder
WORKDIR /app
COPY . .
RUN go build -o myapp .

FROM alpine:latest
RUN apk --no-cache add ca-certificates
WORKDIR /root/
COPY --from=builder /app/myapp .

# Don't include tokens in image
# Use runtime secrets instead
CMD ["./myapp"]
```

```yaml
# Kubernetes Deployment
apiVersion: apps/v1
kind: Deployment
metadata:
  name: myapp
spec:
  template:
    spec:
      containers:
      - name: myapp
        image: myapp:latest
        env:
        - name: GDRIVE_TOKEN
          valueFrom:
            secretKeyRef:
              name: cloud-tokens
              key: gdrive-token
```

### Secret Management Services

**AWS Secrets Manager**:
```go
import "github.com/aws/aws-sdk-go-v2/service/secretsmanager"

func getTokenFromAWS(secretName string) (string, error) {
    cfg, err := config.LoadDefaultConfig(context.TODO())
    if err != nil {
        return "", err
    }

    client := secretsmanager.NewFromConfig(cfg)
    result, err := client.GetSecretValue(context.TODO(), &secretsmanager.GetSecretValueInput{
        SecretId: aws.String(secretName),
    })
    if err != nil {
        return "", err
    }

    return *result.SecretString, nil
}
```

**HashiCorp Vault**:
```go
import "github.com/hashicorp/vault/api"

func getTokenFromVault(path string) (string, error) {
    client, err := api.NewClient(api.DefaultConfig())
    if err != nil {
        return "", err
    }

    secret, err := client.Logical().Read(path)
    if err != nil {
        return "", err
    }

    return secret.Data["token"].(string), nil
}
```

## Monitoring and Alerting

### Token Expiration Monitoring

```go
func monitorTokenExpiry(token *oauth2.Token) {
    if token.Expiry.IsZero() {
        return // Token doesn't expire
    }

    timeUntilExpiry := time.Until(token.Expiry)
    if timeUntilExpiry < 24*time.Hour {
        // Alert: Token expires soon
        log.Warn("Token expires in %v", timeUntilExpiry)
    }
}
```

### Usage Metrics

```go
// Track token usage
metrics.Counter("omnistore.token.usage").With(
    "provider", "gdrive",
    "operation", "put",
).Increment()

// Track token refresh
metrics.Counter("omnistore.token.refresh").With(
    "provider", "gdrive",
    "success", "true",
).Increment()
```

## Troubleshooting

### Common Issues

**Invalid Token**:
- Check token format and encoding
- Verify token hasn't expired
- Ensure correct scopes/permissions

**Permission Denied**:
- Review OAuth scopes
- Check folder/drive permissions
- Verify token is for correct account

**Rate Limiting**:
- Implement exponential backoff
- Monitor API quotas
- Use rate limiting middleware

### Debug Logging

```go
import "log/slog"

// Enable debug logging
logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
    Level: slog.LevelDebug,
}))

client := omnistore.WithLogging(logger)(baseClient)
```

## Compliance Considerations

### Data Residency

- Verify where tokens are stored and processed
- Ensure compliance with data protection regulations
- Document token handling procedures

### Audit Requirements

- Log token acquisition and usage
- Monitor token access patterns
- Implement token lifecycle tracking

### Access Control

- Implement principle of least privilege
- Regular access reviews
- Automated token rotation

## References

- [Google Drive API Authentication](https://developers.google.com/drive/api/guides/auth)
- [Microsoft Graph Authentication](https://docs.microsoft.com/en-us/graph/auth/)
- [Dropbox OAuth Guide](https://developers.dropbox.com/oauth-guide)
- [AWS IAM Best Practices](https://docs.aws.amazon.com/IAM/latest/UserGuide/best-practices.html)
- [OAuth 2.0 Security Best Practices](https://datatracker.ietf.org/doc/html/draft-ietf-oauth-security-topics)