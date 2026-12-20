# syntax=docker/dockerfile:1
# --------------------------------------------------------------------------
# Stage 1: build a fully static binary
# --------------------------------------------------------------------------
FROM golang:1.25-alpine AS builder

# CGO disabled → pure Go, no libc dependency → can run in scratch
# Pin toolchain to avoid auto-switching issues (e.g. missing "covdata" tool)
ENV CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOTOOLCHAIN=local

WORKDIR /src

# Download deps first for layer caching
COPY go.mod go.sum ./
RUN go mod download && go mod verify

COPY . .

RUN go build -mod=readonly \
    -trimpath \
    -ldflags="-s -w" \
    -o /cxp \
    ./cmd/cxp

# --------------------------------------------------------------------------
# Stage 2: minimal runtime image
# --------------------------------------------------------------------------
FROM gcr.io/distroless/static:nonroot

LABEL org.opencontainers.image.title="container-exporter" \
      org.opencontainers.image.description="Prometheus exporter for Docker container metrics" \
      org.opencontainers.image.licenses="MIT"

# Copy the binary
COPY --from=builder /cxp /cxp

# Non-root (distroless/static:nonroot runs as uid 65532 by default)
USER nonroot:nonroot

EXPOSE 9090

ENTRYPOINT ["/cxp"]
