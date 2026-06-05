BINARY     := docsctl
INSTALL    := $(HOME)/.local/bin
CMD_DIR    := ./cmd/docsctl
PKG_DIR    := ./pkg/docsctl
VERSION    ?= $(shell git -C . describe --tags --always 2>/dev/null || echo "dev")
LDFLAGS    := -ldflags "-X main.Version=$(VERSION)"

.PHONY: build install test clean fmt vet

## build: compile docsctl binary into ./bin/
build:
	@mkdir -p bin
	cd $(CMD_DIR) && go build $(LDFLAGS) -o ../../bin/$(BINARY) .
	@echo "Built bin/$(BINARY)"

## install: build and install to ~/.local/bin
install: build
	@mkdir -p $(INSTALL)
	cp bin/$(BINARY) $(INSTALL)/$(BINARY)
	@echo "Installed $(INSTALL)/$(BINARY)"

## test: run all tests in both modules
test:
	cd $(PKG_DIR) && go test ./... -v
	cd $(CMD_DIR) && go test ./... -v

## clean: remove build artifacts
clean:
	rm -rf bin/

## fmt: format all Go source files
fmt:
	cd $(PKG_DIR) && go fmt ./...
	cd $(CMD_DIR) && go fmt ./...

## vet: run go vet on all modules
vet:
	cd $(PKG_DIR) && go vet ./...
	cd $(CMD_DIR) && go vet ./...

## help: list available targets
help:
	@grep -E '^## ' Makefile | sed 's/## //'
