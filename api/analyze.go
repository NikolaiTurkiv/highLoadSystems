package api

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"stream-service/analytics"
)

type analyzeRequest struct {
	Timestamp time.Time `json:"timestamp"`
	CPU       *float64  `json:"cpu"`
	RPS       *float64  `json:"rps"`
}

type analyzeResponse struct {
	Event   analytics.Event   `json:"event"`
	Average analytics.Average `json:"average"`
	Anomaly analytics.Anomaly `json:"anomaly"`
}

func Analyze(processor *analytics.Processor) http.HandlerFunc {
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
		result := analyzeResponse{Event: event, Average: analysis.Average, Anomaly: analysis.Anomaly}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	}
}
