BINARY_NAME := destiny
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -ldflags "-X main.version=$(VERSION)"

ARCH := $(or $(GOARCH),$(shell uname -m))
HOST_OS := $(or $(GOOS),$(shell uname -s))

ifneq (,$(filter Darwin darwin,$(HOST_OS)))
	OS := darwin
else ifneq (,$(filter Linux linux,$(HOST_OS)))
	OS := linux
else ifneq (,$(filter windows Windows_NT MINGW% MSYS% CYGWIN%,$(HOST_OS)))
	OS := windows
else
	$(error Unsupported OS: $(HOST_OS))
endif

ifeq ($(ARCH),x86_64)
	ARCH := amd64
else ifeq ($(ARCH),i386)
	ARCH := 386
else ifeq ($(ARCH),aarch64)
	ARCH := arm64
endif

.PHONY: build build_all test clean run

build:
	@echo "Building $(OS) $(ARCH) binary..."
	@GOOS=$(OS) GOARCH=$(ARCH) go build $(LDFLAGS) $(ARGS) -o "bin/$(BINARY_NAME)" ./src

build_all:
	@echo "Building linux amd64 binary..."
	@GOOS=linux GOARCH=amd64 go build $(LDFLAGS) -o "bin/$(BINARY_NAME)-linux-amd64" ./src
	@echo "Building linux arm64 binary..."
	@GOOS=linux GOARCH=arm64 go build $(LDFLAGS) -o "bin/$(BINARY_NAME)-linux-arm64" ./src
	@echo "Building darwin amd64 binary..."
	@GOOS=darwin GOARCH=amd64 go build $(LDFLAGS) -o "bin/$(BINARY_NAME)-darwin-amd64" ./src
	@echo "Building darwin arm64 binary..."
	@GOOS=darwin GOARCH=arm64 go build $(LDFLAGS) -o "bin/$(BINARY_NAME)-darwin-arm64" ./src
	@echo "Building windows amd64 binary..."
	@GOOS=windows GOARCH=amd64 go build $(LDFLAGS) -o "bin/$(BINARY_NAME)-windows-amd64.exe" ./src
	@echo "Building windows arm64 binary..."
	@GOOS=windows GOARCH=arm64 go build $(LDFLAGS) -o "bin/$(BINARY_NAME)-windows-arm64.exe" ./src

test:
	@go vet ./...
	@go test ./...

clean:
	@echo "Cleaning..."
	@go clean
	@rm -rf bin/*

run: build
	@echo "Running..."
	@./bin/$(BINARY_NAME) $(RUN_ARGS)
