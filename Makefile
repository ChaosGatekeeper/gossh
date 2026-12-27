BINARY  := gossh
BIN_DIR := bin
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo "0.2.0")
COMMIT  := $(shell git rev-parse --short HEAD 2>/dev/null || echo "local")
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT)
GOBIN   := $(shell go env GOPATH)/bin

.PHONY: build run install uninstall test coverage fmt vet clean

build:
	@mkdir -p $(BIN_DIR)
	go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(BINARY) .

run:
	go run .

install:
	@sh scripts/install.sh "$(VERSION)" "$(COMMIT)"

uninstall:
	rm -f $(GOBIN)/$(BINARY)
	@echo "✓ $(GOBIN)/$(BINARY) supprimé"

test:
	go test -v ./...

coverage:
	go test -coverprofile=coverage.out ./...
	@go tool cover -func=coverage.out | tail -n 1
	@rm -f coverage.out

fmt:
	gofmt -w .

vet:
	go vet ./...

clean:
	rm -rf $(BIN_DIR)
