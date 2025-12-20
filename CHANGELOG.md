# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.0.0] - 2026-01-15

### Added

- Initial release of `container-exporter` — a minimal Prometheus exporter for Docker container metrics.
- Single static Go binary (~10 MB), multi-stage distroless Docker image.
- Exposed metrics: `cxp_container_status`, `cxp_cpu_percentage`, `cxp_memory_percentage`, `cxp_memory_bytes_total`, `cxp_disk_io_read_bytes_total`, `cxp_disk_io_write_bytes_total`, `cxp_network_rx_bytes_total`, `cxp_network_tx_bytes_total`, `cxp_running_containers_total`.
- HTTP routes: `/` (service info JSON), `/healthz` (liveness), `/readyz` (Docker readiness), `/metrics` (OpenMetrics exposition).
- Environment-based configuration (`HOST`, `PORT`, `DOCKER_HOST`, `LOG_LEVEL`, `SCRAPE_TIMEOUT`, `COLLECT_INTERVAL`).
- Worker pool (16 goroutines via `errgroup`) for concurrent container stats collection.
- Automatic stale-metric pruning via `DeleteLabelValues`.
- Graceful shutdown on `SIGINT`/`SIGTERM` with 10 s drain timeout.
- Docker Compose setup with optional Prometheus sidecar (`--profile observability`).
- Table-driven unit tests for all calculation functions (CPU%, mem%, disk I/O, network I/O).
- `Makefile` with `build`, `test`, `cover`, `lint`, `run`, `docker-build`, `docker-up`, `clean` targets.

[1.0.0]: https://github.com/alilotfi23/container-exporter/releases/tag/v1.0.0
