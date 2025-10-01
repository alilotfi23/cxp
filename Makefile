.PHONY: build test lint run docker-build docker-up clean

BINARY   := cxp
CMD_PATH := ./cmd/cxp
IMAGE    := container-exporter:latest

## Build a local binary (requires Go 1.22+)
build:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o $(BINARY) $(CMD_PATH)

## Run all tests
test:
	go test -v -race ./...

## Run tests with coverage report
cover:
	go test -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report: coverage.html"

## Lint (requires golangci-lint)
lint:
	golangci-lint run ./...

## Run the exporter locally (Docker socket must be accessible)
run:
	go run $(CMD_PATH)

## Build the Docker image
docker-build:
	docker build -t $(IMAGE) .

## Start via Compose
docker-up:
	docker compose up --build

## Start with Prometheus sidecar
docker-up-obs:
	docker compose --profile observability up --build

## Download dependencies
deps:
	go mod download
	go mod tidy

## Remove build artifacts
clean:
	rm -f $(BINARY) coverage.out coverage.html
