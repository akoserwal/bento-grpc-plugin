PROTOC ?= protoc
GO ?= go
GOPATH_BIN := $(shell $(GO) env GOPATH)/bin
GOLANGCI_LINT ?= $(GOPATH_BIN)/golangci-lint

PROTO_SRC := proto/ingest.proto
PROTO_OUT := pkg/pb

.PHONY: proto build run tidy lint lint-fix proto-tools install-protoc install-protoc-plugins

proto: proto-tools
	PATH=$(GOPATH_BIN):$(PATH) $(PROTOC) --go_out=$(PROTO_OUT) --go_opt=paths=source_relative \
		--go-grpc_out=$(PROTO_OUT) --go-grpc_opt=paths=source_relative \
		$(PROTO_SRC)

tidy:
	$(GO) mod tidy

build: proto tidy
	$(GO) build ./...

run: build
	$(GO) run ./cmd/bento-grpc-plugin


# Linting
$(GOLANGCI_LINT):
	@echo "Installing golangci-lint (pinned)..."
	@GOBIN=$(GOPATH_BIN) GO111MODULE=on $(GO) install github.com/golangci/golangci-lint/cmd/golangci-lint@v1.61.0

lint: $(GOLANGCI_LINT)
	$(GOLANGCI_LINT) run --timeout=5m --out-format=tab 

lint-fix: $(GOLANGCI_LINT)
	$(GOLANGCI_LINT) run --fix --timeout=5m --out-format=tab 

# Protobuf toolchain
proto-tools: install-protoc install-protoc-plugins

install-protoc:
	@if command -v protoc >/dev/null 2>&1; then \
		echo "protoc already installed: $$(protoc --version)"; \
	else \
		if command -v brew >/dev/null 2>&1; then \
			echo "Installing protoc via Homebrew..."; \
			brew install protobuf; \
		else \
			echo "protoc not found and Homebrew not available."; \
			echo "Please install protoc manually: https://grpc.io/docs/protoc-installation/"; \
			exit 1; \
		fi; \
	fi

install-protoc-plugins:
	@echo "Installing protoc plugins..."
	@GOBIN=$(GOPATH_BIN) $(GO) install google.golang.org/protobuf/cmd/protoc-gen-go@latest
	@GOBIN=$(GOPATH_BIN) $(GO) install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest


