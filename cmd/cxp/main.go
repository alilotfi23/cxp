package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/docker/docker/client"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/alilotfi23/container-exporter/internal/config"
	"github.com/alilotfi23/container-exporter/internal/metrics"
	"github.com/alilotfi23/container-exporter/internal/server"
)

func main() {
	cfg := config.Load()

	// Structured logger
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: cfg.LogLevel,
	}))
	slog.SetDefault(log)

	// Docker client
	docker, err := client.NewClientWithOpts(
		client.WithHost(cfg.DockerHost),
		client.WithAPIVersionNegotiation(),
	)
	if err != nil {
		log.Error("failed to create Docker client", "error", err)
		os.Exit(1)
	}
	defer docker.Close()

	// Prometheus registry — isolated (not DefaultRegisterer) so tests don't clash
	reg := prometheus.NewRegistry()
	reg.MustRegister(prometheus.NewGoCollector())
	reg.MustRegister(prometheus.NewProcessCollector(prometheus.ProcessCollectorOpts{}))

	collector, err := metrics.New(reg, docker, log)
	if err != nil {
		log.Error("failed to register metrics", "error", err)
		os.Exit(1)
	}

	metricsHandler := promhttp.HandlerFor(reg, promhttp.HandlerOpts{
		Timeout:           cfg.ScrapeTimeout,
		EnableOpenMetrics: true,
	})

	// HTTP server
	srv := server.New(server.Config{
		Addr:          cfg.Addr(),
		ScrapeTimeout: cfg.ScrapeTimeout,
	}, docker, metricsHandler, log)

	// Collect loop — cancelled on shutdown signal
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go collector.RunLoop(ctx, cfg.CollectInterval)

	// Start HTTP server
	go func() {
		log.Info("starting container-exporter",
			"addr", cfg.Addr(),
			"docker_host", cfg.DockerHost,
			"collect_interval", cfg.CollectInterval,
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("http server error", "error", err)
			cancel()
		}
	}()

	// Block until SIGINT or SIGTERM
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Info("shutting down gracefully...")
	cancel()

	shutCtx, shutCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutCancel()

	if err := srv.Shutdown(shutCtx); err != nil {
		log.Error("server shutdown error", "error", err)
		os.Exit(1)
	}
	log.Info("shutdown complete")
}
