.PHONY: lint test cover bench tidy fmt vet release build-cli clean

# Run linters
lint:
	golangci-lint run

# Run tests
test:
	go test -v ./...

# Run tests with coverage
cover:
	go test -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

# Run benchmarks
bench:
	go test -bench=. -benchmem ./...

# Tidy dependencies
tidy:
	go mod tidy

# Format code
fmt:
	go fmt ./...

# Run go vet
vet:
	go vet ./...

# Create a new release tag
release:
	@if [ -z "$(VERSION)" ]; then \
		echo "ERROR: VERSION is required. Usage: make release VERSION=v0.1.0"; \
		exit 1; \
	fi
	@echo "Creating release $(VERSION)..."
	@if git diff --quiet && git diff --cached --quiet; then \
		echo "Working directory is clean"; \
	else \
		echo "ERROR: Working directory is not clean. Please commit your changes first."; \
		exit 1; \
	fi
	@if git tag -l | grep -q "^$(VERSION)$$"; then \
		echo "ERROR: Tag $(VERSION) already exists"; \
		exit 1; \
	fi
	@echo "Running tests..."
	@make test
	@echo "Running lints..."
	@make lint
	@echo "Creating git tag $(VERSION)..."
	@git tag -a $(VERSION) -m "Release $(VERSION)"
	@echo "Tag created successfully. Run 'git push origin $(VERSION)' to push the tag."
	@echo "Release $(VERSION) is ready!"

# Build CLI for multiple platforms
build-cli:
	@echo "Building CLI for multiple platforms..."
	@mkdir -p dist
	@GOOS=linux GOARCH=amd64 go build -o dist/objcli-linux-amd64 ./cmd/objcli
	@GOOS=linux GOARCH=arm64 go build -o dist/objcli-linux-arm64 ./cmd/objcli
	@GOOS=darwin GOARCH=amd64 go build -o dist/objcli-darwin-amd64 ./cmd/objcli
	@GOOS=darwin GOARCH=arm64 go build -o dist/objcli-darwin-arm64 ./cmd/objcli
	@GOOS=windows GOARCH=amd64 go build -o dist/objcli-windows-amd64.exe ./cmd/objcli
	@echo "CLI binaries built in dist/"

# Clean build artifacts
clean:
	@rm -rf dist/
	@rm -f coverage.out coverage.html
	@echo "Cleaned build artifacts"