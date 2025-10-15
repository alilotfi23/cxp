# container-exporter

A minimal, resource-friendly Prometheus exporter for Docker container metrics.
Written in Go — single static binary, distroless image, ~10MB.

## Metrics exposed

| Metric | Labels | Description |
|--------|--------|-------------|
| `cxp_container_status` | `container_name` | 0=down · 1=running · 2=restarting/paused |
| `cxp_cpu_percentage` | `container_name` | CPU usage % (matches `docker stats` formula) |
| `cxp_memory_percentage` | `container_name` | Working-set memory as % of limit |
| `cxp_memory_bytes_total` | `container_name` | Working-set memory in bytes |
| `cxp_disk_io_read_bytes_total` | `container_name` | Cumulative block-device read bytes |
| `cxp_disk_io_write_bytes_total` | `container_name` | Cumulative block-device write bytes |
| `cxp_network_rx_bytes_total` | `container_name` | Cumulative rx bytes (all interfaces) |
| `cxp_network_tx_bytes_total` | `container_name` | Cumulative tx bytes (all interfaces) |
| `cxp_running_containers_total` | — | Count of currently running containers |

Stale metrics (containers that disappear) are automatically pruned via `DeleteLabelValues`.

## Routes

| Path | Description |
|------|-------------|
| `GET /` | JSON service info |
| `GET /healthz` | Liveness — returns 200 if the process is alive |
| `GET /readyz` | Readiness — returns 503 if Docker socket is unreachable |
| `GET /metrics` | Prometheus exposition format (OpenMetrics compatible) |

## Configuration (environment variables)

| Variable | Default | Description |
|----------|---------|-------------|
| `HOST` | `0.0.0.0` | Listen address |
| `PORT` | `9090` | Listen port |
| `DOCKER_HOST` | `unix:///var/run/docker.sock` | Docker daemon endpoint |
| `LOG_LEVEL` | `info` | `debug` · `info` · `warn` · `error` |
| `SCRAPE_TIMEOUT` | `10s` | Prometheus scrape timeout (passed to handler) |
| `COLLECT_INTERVAL` | `15s` | How often stats are collected from Docker |

## Quick start

### Docker Compose (recommended)

```bash
docker compose up --build
```

Metrics at http://localhost:9090/metrics.

With a local Prometheus:

```bash
docker compose --profile observability up --build
```

Prometheus UI at http://localhost:9091.

### Run locally (requires Docker socket access)

```bash
go run ./cmd/cxp
```

### Build static binary

```bash
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o cxp ./cmd/cxp
./cxp
```

## Running tests

```bash
go test ./...
```

The `internal/dockerstats` package has table-driven unit tests for every
calculation function (CPU%, mem%, disk I/O, network I/O) driven by
constructed fixture data — no Docker daemon required.

## Project structure

```
.
├── cmd/cxp/
│   └── main.go              # Entrypoint: wiring, graceful shutdown
├── internal/
│   ├── config/
│   │   └── config.go        # Env-based configuration
│   ├── dockerstats/
│   │   ├── stats.go         # Pure calculation functions
│   │   └── stats_test.go    # Table-driven unit tests
│   ├── metrics/
│   │   └── collector.go     # Prometheus gauges + collect loop
│   └── server/
│       └── server.go        # HTTP route wiring
├── Dockerfile               # Multi-stage → distroless/static
├── docker-compose.yml
└── prometheus.yml           # Scrape config for local dev
```

## Design notes

- **Worker pool**: container stats are fetched concurrently via goroutines + `errgroup`,
  bounded at 16 workers so we don't flood the Docker daemon.
- **Stale pruning**: `pruneStale` runs after every collect pass and calls
  `DeleteLabelValues` for any container that disappeared since the last pass.
- **CPU formula**: matches Docker's own `docker stats` — delta of container CPU
  ticks / delta of system CPU ticks × num CPUs × 100.
- **Memory**: working-set = `usage - cache`, avoiding inflated numbers from page cache.
- **Graceful shutdown**: `SIGINT`/`SIGTERM` cancels the collect context and waits
  up to 10 s for in-flight scrapes to complete before exiting.
