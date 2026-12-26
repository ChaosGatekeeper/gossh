BINARY := gossh
BIN_DIR := bin

.PHONY: build run install test fmt vet clean

build:
	@mkdir -p $(BIN_DIR)
	go build -o $(BIN_DIR)/$(BINARY) .

run:
	go run .

install:
	go install .

test:
	go test -v ./...

fmt:
	gofmt -w .

vet:
	go vet ./...

clean:
	rm -rf $(BIN_DIR)
