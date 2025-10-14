# WiseOldMan Rank-Up Tracker - Makefile
# Simple cross-platform build automation

# Variables
BINARY_NAME=rank-tracker
GO=go
GOFLAGS=
OUTPUT_DIR=.

# Detect OS for binary naming
ifeq ($(OS),Windows_NT)
    BINARY=$(BINARY_NAME).exe
else
    BINARY=$(BINARY_NAME)
endif

# PHONY targets (not actual files)
.PHONY: all build clean test run fmt vet deps install help

# Default target
all: build

# Build the application
build:
	@echo Building $(BINARY)...
	$(GO) build $(GOFLAGS) -o $(OUTPUT_DIR)/$(BINARY) .
	@echo Build complete: $(BINARY)

# Clean build artifacts
clean:
	@echo Cleaning build artifacts...
	$(GO) clean
	@echo Clean complete

# Run tests
test:
	@echo Running tests...
	$(GO) test -v ./...

# Run tests with coverage
test-coverage:
	@echo Running tests with coverage...
	$(GO) test -v -coverprofile=coverage.out ./...
	$(GO) tool cover -html=coverage.out -o coverage.html
	@echo Coverage report generated: coverage.html

# Build and run with example config
run: build
	@echo Running $(BINARY) with config.yaml...
	./$(BINARY) -config config.yaml -dry-run -verbose

# Format code
fmt:
	@echo Formatting code...
	$(GO) fmt ./...

# Run go vet
vet:
	@echo Running go vet...
	$(GO) vet ./...

# Download and tidy dependencies
deps:
	@echo Updating dependencies...
	$(GO) mod download
	$(GO) mod tidy

# Install to GOPATH/bin
install:
	@echo Installing to GOPATH/bin...
	$(GO) install

# Cross-compile for common platforms
build-all:
	@echo Cross-compiling for multiple platforms...
	GOOS=linux GOARCH=amd64 $(GO) build -o build/$(BINARY_NAME)-linux-amd64 .
	GOOS=darwin GOARCH=amd64 $(GO) build -o build/$(BINARY_NAME)-darwin-amd64 .
	GOOS=darwin GOARCH=arm64 $(GO) build -o build/$(BINARY_NAME)-darwin-arm64 .
	GOOS=windows GOARCH=amd64 $(GO) build -o build/$(BINARY_NAME)-windows-amd64.exe .
	@echo Cross-compilation complete in build/

# Show available targets
help:
	@echo WiseOldMan Rank-Up Tracker - Available Make Targets:
	@echo.
	@echo   make build          - Build the application (default)
	@echo   make clean          - Remove build artifacts
	@echo   make test           - Run tests
	@echo   make test-coverage  - Run tests with coverage report
	@echo   make run            - Build and run with config.yaml (dry-run mode)
	@echo   make fmt            - Format code with go fmt
	@echo   make vet            - Run go vet for code analysis
	@echo   make deps           - Update and tidy dependencies
	@echo   make install        - Install to GOPATH/bin
	@echo   make build-all      - Cross-compile for Linux, macOS, Windows
	@echo   make help           - Show this help message
	@echo.
	@echo Examples:
	@echo   make                # Build the application
	@echo   make test           # Run all tests
	@echo   make run            # Build and test run
	@echo   make build-all      # Create binaries for all platforms
