package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"stream-service/analytics"
	"stream-service/api"
	"stream-service/cache"
	"stream-service/metrics"
	"stream-service/utils"
)

func main() {
	slog.SetDefault(utils.NewLogger())
	if os.Getenv("ENABLE_PPROF") == "true" {
		profileMux := http.NewServeMux()
		profileMux.HandleFunc("GET /debug/pprof/", pprof.Index)
		profileMux.HandleFunc("GET /debug/pprof/cmdline", pprof.Cmdline)
		profileMux.HandleFunc("GET /debug/pprof/profile", pprof.Profile)
		profileMux.HandleFunc("GET /debug/pprof/symbol", pprof.Symbol)
		profileMux.HandleFunc("GET /debug/pprof/trace", pprof.Trace)
		profileServer := &http.Server{Addr: "127.0.0.1:6060", Handler: profileMux, ReadHeaderTimeout: 5 * time.Second}
		defer profileServer.Close()
		go func() {
			if err := profileServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				slog.Error("profiling server stopped", "error", err)
			}
		}()
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	mux := http.NewServeMux()
	redisAddr := os.Getenv("REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "localhost:6379"
	}
	store := cache.NewRedis(redisAddr, os.Getenv("REDIS_PASSWORD"), 5*time.Minute)
	defer store.Close()
	processor := analytics.NewProcessor(store)
	defer processor.Close()
	mux.HandleFunc("POST /analyze", api.Analyze(processor, store))
	mux.HandleFunc("GET /analyze/latest", api.Latest(store))
	mux.Handle("GET /metrics", promhttp.Handler())
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           metrics.Middleware(mux),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			slog.Error("shutdown failed", "error", err)
		}
	}()
	slog.Info("starting HTTP server", "port", port)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("HTTP server stopped", "error", err)
		os.Exit(1)
	}
	<-shutdownDone
}
