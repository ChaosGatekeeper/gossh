BINARY   := gossh
BIN_DIR  := bin
DIST_DIR := dist
VERSION  := $(shell git describe --tags --always --dirty 2>/dev/null || echo "0.2.0")
COMMIT   := $(shell git rev-parse --short HEAD 2>/dev/null || echo "local")
LDFLAGS  := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT)
GOBIN    := $(shell go env GOPATH)/bin

.PHONY: build build-all run install update uninstall test coverage fmt vet clean

build:
	@mkdir -p $(BIN_DIR)
	go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(BINARY) .

build-all:
	@mkdir -p $(DIST_DIR)
	CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(DIST_DIR)/$(BINARY)-darwin-arm64 .
	CGO_ENABLED=0 GOOS=darwin  GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(DIST_DIR)/$(BINARY)-darwin-amd64 .
	CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(DIST_DIR)/$(BINARY)-linux-amd64 .
	CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(DIST_DIR)/$(BINARY)-linux-arm64 .
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(DIST_DIR)/$(BINARY)-windows-amd64.exe .
	CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(DIST_DIR)/$(BINARY)-windows-arm64.exe .
	@ls -lh $(DIST_DIR)/

run:
	go run .

install:
	@sh scripts/install.sh "$(VERSION)" "$(COMMIT)"

update:
	@if git rev-parse --abbrev-ref --symbolic-full-name @{u} >/dev/null 2>&1; then \
		git pull --ff-only; \
	else \
		echo "ℹ Aucun remote suivi — mise à jour depuis la version locale"; \
	fi
	@$(MAKE) --no-print-directory install
	@$(GOBIN)/$(BINARY) --version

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
	rm -rf $(BIN_DIR) $(DIST_DIR)
