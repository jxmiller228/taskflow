.PHONY: run build test test-fast cover lint fmt docker-build

BIN := bin

run:
	go run ./cmd/api

build:
	go build -trimpath -o $(BIN)/api ./cmd/api

# Tests with the race detector (needs CGO; on Windows use WSL2 or CI).
test:
	go test -race -cover ./...

# Same tests without the race detector.
test-fast:
	go test -cover ./...

cover:
	go test -race -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -n 1

lint:
	golangci-lint run

fmt:
	gofmt -w .

docker-build:
	docker build -t taskflow-api --build-arg SERVICE=api .
