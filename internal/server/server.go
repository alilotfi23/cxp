// Package server wires up the HTTP routes and owns the http.Server lifecycle.
package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/docker/docker/client"
)

// Config holds server-level configuration.
type Config struct {
	Addr          string
	ScrapeTimeout time.Duration
}

// New builds an http.Server with all routes registered.
// metricsHandler should be a promhttp.HandlerFor(...) result from the caller.
func New(cfg Config, docker *client.Client, metricsHandler http.Handler, log *slog.Logger) *http.Server {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /", infoHandler())
	mux.HandleFunc("GET /healthz", livenessHandler())
	mux.HandleFunc("GET /readyz", readinessHandler(docker, log))
	mux.Handle("GET /metrics", metricsHandler)

	return &http.Server{
		Addr:         cfg.Addr,
		Handler:      mux,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: cfg.ScrapeTimeout + 2*time.Second,
		IdleTimeout:  60 * time.Second,
	}
}

type infoResponse struct {
	Service string `json:"service"`
	Version string `json:"version"`
	Metrics string `json:"metrics"`
	Healthz string `json:"healthz"`
	Readyz  string `json:"readyz"`
}

func infoHandler() http.HandlerFunc {
	body, _ := json.Marshal(infoResponse{
		Service: "container-exporter",
		Version: "1.0.0",
		Metrics: "/metrics",
		Healthz: "/healthz",
		Readyz:  "/readyz",
	})
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	}
}

func livenessHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}
}

func readinessHandler(docker *client.Client, log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		if _, err := docker.Ping(ctx); err != nil {
			log.Warn("readiness check failed: docker unreachable", "error", err)
			http.Error(w, "docker socket unreachable", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}
}
