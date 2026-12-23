package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"stream-service/analytics"
	"stream-service/cache"
	"stream-service/metrics"
)

type analyzeRequest struct {
	Timestamp time.Time `json:"timestamp"`
	CPU       *float64  `json:"cpu"`
	RPS       *float64  `json:"rps"`
}

type analyzeResponse struct {
	Event    analytics.Event     `json:"event"`
	Average  analytics.Average   `json:"average"`
	Anomaly  analytics.Anomaly   `json:"anomaly"`
	Forecast *analytics.Forecast `json:"forecast"`
}

func Analyze(processor *analytics.Processor, store *cache.Redis) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req analyzeRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		if err := decoder.Decode(&struct{}{}); err != io.EOF {
			http.Error(w, "expected one JSON object", http.StatusBadRequest)
			return
		}
		if req.Timestamp.IsZero() || req.CPU == nil || req.RPS == nil {
			http.Error(w, "timestamp, cpu and rps are required", http.StatusBadRequest)
			return
		}
		if *req.CPU < 0 || *req.CPU > 100 || *req.RPS < 0 {
			http.Error(w, "cpu must be between 0 and 100 and rps must be nonnegative", http.StatusBadRequest)
			return
		}

		event := analytics.Event{Timestamp: req.Timestamp, CPU: *req.CPU, RPS: *req.RPS}
		analysis, err := processor.Submit(r.Context(), event)
		if err != nil {
			http.Error(w, "processing unavailable", http.StatusServiceUnavailable)
			return
		}
		var predictedRPS *float64
		if analysis.Forecast != nil {
			predictedRPS = &analysis.Forecast.RPS
		}
		metrics.RecordAnalysis(analysis.Anomaly.Detected, predictedRPS, event.RPS)
		result := analyzeResponse{
			Event: event, Average: analysis.Average,
			Anomaly: analysis.Anomaly, Forecast: analysis.Forecast,
		}
		data, err := json.Marshal(result)
		if err != nil {
			http.Error(w, "could not encode result", http.StatusInternalServerError)
			return
		}
		cacheCtx, cancel := context.WithTimeout(r.Context(), 200*time.Millisecond)
		err = store.SetLatest(cacheCtx, data)
		cancel()
		if err != nil {
			slog.Warn("could not cache analysis", "error", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(data)
	}
}

func Latest(store *cache.Redis) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 200*time.Millisecond)
		defer cancel()
		data, err := store.Latest(ctx)
		if errors.Is(err, cache.ErrMiss) {
			http.Error(w, "no cached analysis", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "cache unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(data)
	}
}
