BINARY  := gossh
BIN_DIR := bin
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo "0.2.0")
COMMIT  := $(shell git rev-parse --short HEAD 2>/dev/null || echo "local")
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT)
GOBIN   := $(shell go env GOPATH)/bin

.PHONY: build run install uninstall test fmt vet clean

build:
	@mkdir -p $(BIN_DIR)
	go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(BINARY) .

run:
	go run .

install:
	go install -ldflags "$(LDFLAGS)" .
	@echo "✓ $(BINARY) installé dans $(GOBIN)/$(BINARY)"
	@case ":$$PATH:" in \
		*":$(GOBIN):"*) echo "✓ $(GOBIN) est déjà dans ton PATH — lance simplement '$(BINARY)' !" ;; \
		*) echo "! Ajoute $(GOBIN) à ton PATH dans ~/.zshrc : export PATH=\"\$$PATH:$(GOBIN)\"" ;; \
	esac

uninstall:
	rm -f $(GOBIN)/$(BINARY)
	@echo "✓ $(GOBIN)/$(BINARY) supprimé"

test:
	go test -v ./...

fmt:
	gofmt -w .

vet:
	go vet ./...

clean:
	rm -rf $(BIN_DIR)
