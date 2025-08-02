// Package metrics owns all Prometheus metric definitions and the Collect loop.
package metrics

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/prometheus/client_golang/prometheus"
	"golang.org/x/sync/errgroup"

	"github.com/alilotfi23/container-exporter/internal/dockerstats"
)

// maxWorkers caps concurrent Docker stats goroutines to avoid flooding the daemon.
const maxWorkers = 16

// Collector holds all Prometheus descriptors and the Docker client.
type Collector struct {
	docker *client.Client
	log    *slog.Logger

	// per-container gauges — label: container_name
	statusGauge    *prometheus.GaugeVec
	cpuGauge       *prometheus.GaugeVec
	memPctGauge    *prometheus.GaugeVec
	memBytesGauge  *prometheus.GaugeVec
	diskReadGauge  *prometheus.GaugeVec
	diskWriteGauge *prometheus.GaugeVec
	netRxGauge     *prometheus.GaugeVec
	netTxGauge     *prometheus.GaugeVec

	// aggregate — no per-container labels
	runningTotal prometheus.Gauge

	// known tracks containers seen last pass for stale-metric pruning
	mu    sync.Mutex
	known map[string]struct{}
}

// New creates and registers all metrics with the provided registry.
func New(reg prometheus.Registerer, docker *client.Client, log *slog.Logger) (*Collector, error) {
	c := &Collector{
		docker: docker,
		log:    log,
		known:  make(map[string]struct{}),
	}

	c.statusGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "cxp_container_status",
		Help: "Container lifecycle state: 0=down, 1=running, 2=restarting/paused",
	}, []string{"container_name"})

	c.cpuGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "cxp_cpu_percentage",
		Help: "Container CPU usage as a percentage of all available CPUs",
	}, []string{"container_name"})

	c.memPctGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "cxp_memory_percentage",
		Help: "Container working-set memory as a percentage of its limit",
	}, []string{"container_name"})

	c.memBytesGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "cxp_memory_bytes_total",
		Help: "Container working-set memory usage in bytes",
	}, []string{"container_name"})

	c.diskReadGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "cxp_disk_io_read_bytes_total",
		Help: "Cumulative bytes read from block devices",
	}, []string{"container_name"})

	c.diskWriteGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "cxp_disk_io_write_bytes_total",
		Help: "Cumulative bytes written to block devices",
	}, []string{"container_name"})

	c.netRxGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "cxp_network_rx_bytes_total",
		Help: "Cumulative bytes received across all network interfaces",
	}, []string{"container_name"})

	c.netTxGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "cxp_network_tx_bytes_total",
		Help: "Cumulative bytes transmitted across all network interfaces",
	}, []string{"container_name"})

	c.runningTotal = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "cxp_running_containers_total",
		Help: "Number of currently running Docker containers",
	})

	for _, col := range []prometheus.Collector{
		c.statusGauge, c.cpuGauge, c.memPctGauge, c.memBytesGauge,
		c.diskReadGauge, c.diskWriteGauge, c.netRxGauge, c.netTxGauge,
		c.runningTotal,
	} {
		if err := reg.Register(col); err != nil {
			return nil, fmt.Errorf("registering metric: %w", err)
		}
	}
	return c, nil
}

// Collect lists all containers, updates status gauges synchronously (no network
// call needed), then fans out stats fetches concurrently for running containers.
func (c *Collector) Collect(ctx context.Context) error {
	ctrs, err := c.docker.ContainerList(ctx, container.ListOptions{All: true})
	if err != nil {
		return fmt.Errorf("listing containers: %w", err)
	}

	// Build seen set and update status/running-count synchronously — these
	// need no extra Docker call and must not race with the goroutines below.
	seen := make(map[string]struct{}, len(ctrs))
	var running int
	for _, ctr := range ctrs {
		name := containerName(ctr)
		seen[name] = struct{}{}
		c.statusGauge.WithLabelValues(name).Set(statusValue(ctr.State))
		if ctr.State == "running" {
			running++
		}
	}
	c.runningTotal.Set(float64(running))

	// Fan out stats fetches with a bounded worker pool (semaphore pattern).
	sem := make(chan struct{}, maxWorkers)
	g, gctx := errgroup.WithContext(ctx)

	for _, ctr := range ctrs {
		if ctr.State != "running" {
			continue
		}
		ctr := ctr // loop-variable capture for Go < 1.22; harmless in 1.22+
		name := containerName(ctr)

		g.Go(func() error {
			sem <- struct{}{}
			defer func() { <-sem }()

			resp, err := c.docker.ContainerStats(gctx, ctr.ID, false)
			if err != nil {
				c.log.Warn("stats fetch failed", "container", name, "error", err)
				return nil // non-fatal: one container failure shouldn't abort all
			}
			defer resp.Body.Close()

			raw, err := dockerstats.Decode(resp.Body)
			if err != nil {
				c.log.Warn("stats decode failed", "container", name, "error", err)
				return nil
			}

			st := dockerstats.Parse(name, raw)
			c.cpuGauge.WithLabelValues(name).Set(st.CPUPercent)
			c.memPctGauge.WithLabelValues(name).Set(st.MemPercent)
			c.memBytesGauge.WithLabelValues(name).Set(st.MemBytes)
			c.diskReadGauge.WithLabelValues(name).Set(st.DiskReadBytes)
			c.diskWriteGauge.WithLabelValues(name).Set(st.DiskWriteBytes)
			c.netRxGauge.WithLabelValues(name).Set(st.NetRxBytes)
			c.netTxGauge.WithLabelValues(name).Set(st.NetTxBytes)
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return err
	}

	c.pruneStale(seen)
	return nil
}

// pruneStale removes label sets for containers that have disappeared since
// the last collect pass. Must be called after g.Wait() — no concurrent access.
func (c *Collector) pruneStale(seen map[string]struct{}) {
	c.mu.Lock()
	defer c.mu.Unlock()

	for name := range c.known {
		if _, ok := seen[name]; !ok {
			c.log.Info("pruning stale container metrics", "container", name)
			for _, g := range []*prometheus.GaugeVec{
				c.statusGauge, c.cpuGauge, c.memPctGauge, c.memBytesGauge,
				c.diskReadGauge, c.diskWriteGauge, c.netRxGauge, c.netTxGauge,
			} {
				g.DeleteLabelValues(name)
			}
		}
	}
	c.known = seen
}

// RunLoop calls Collect on every interval until ctx is cancelled.
// An initial collect runs immediately so /metrics isn't empty on first scrape.
func (c *Collector) RunLoop(ctx context.Context, interval time.Duration) {
	if err := c.Collect(ctx); err != nil {
		c.log.Error("initial collect failed", "error", err)
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := c.Collect(ctx); err != nil {
				c.log.Error("collect failed", "error", err)
			}
		}
	}
}

// containerName returns the primary display name for a container, with the
// leading "/" stripped. Falls back to the first 12 chars of the ID.
func containerName(ctr types.Container) string {
	if len(ctr.Names) == 0 {
		return ctr.ID[:12]
	}
	name := ctr.Names[0]
	if len(name) > 0 && name[0] == '/' {
		name = name[1:]
	}
	return name
}

// statusValue maps a Docker container state string to a numeric gauge value:
//
//	0 = stopped / exited / dead / created
//	1 = running
//	2 = restarting / paused
func statusValue(state string) float64 {
	switch state {
	case "running":
		return 1
	case "restarting", "paused":
		return 2
	default:
		return 0
	}
}
