package metrics

import (
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

var (
	AnalyzedEvents = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "stream_analyzed_events_total",
		Help: "Number of processed metric events.",
	})
	Anomalies = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "stream_anomalies_total",
		Help: "Number of events with a CPU or RPS anomaly.",
	})
	ForecastAccuracy = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "stream_forecast_accuracy_ratio",
		Help:    "RPS forecast accuracy, calculated as max(0, 1 - relative error).",
		Buckets: []float64{0, 0.1, 0.2, 0.3, 0.4, 0.5, 0.6, 0.7, 0.8, 0.9, 1},
	})
	CacheOperations = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "stream_cache_operations_total",
		Help: "Redis operations by outcome.",
	}, []string{"operation", "outcome"})
	CacheDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "stream_cache_duration_seconds",
		Help:    "Redis operation duration in seconds.",
		Buckets: prometheus.DefBuckets,
	}, []string{"operation"})

	TotalRequests = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "http_requests_total",
		Help: "Total number of HTTP requests handled by the service.",
	}, []string{"method", "endpoint", "status"})

	RequestErrors = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "http_request_errors_total",
		Help: "Total number of HTTP requests that returned an error status.",
	}, []string{"method", "endpoint", "status"})

	RequestDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "http_request_duration_seconds",
		Help:    "HTTP request duration in seconds.",
		Buckets: prometheus.DefBuckets,
	}, []string{"method", "endpoint"})
)

func init() {
	prometheus.MustRegister(TotalRequests, RequestErrors, RequestDuration,
		AnalyzedEvents, Anomalies, ForecastAccuracy, CacheOperations, CacheDuration)
}

func RecordAnalysis(anomaly bool, predictedRPS *float64, actualRPS float64) {
	AnalyzedEvents.Inc()
	if anomaly {
		Anomalies.Inc()
	}
	if predictedRPS != nil {
		accuracy := 0.0
		if actualRPS == 0 {
			if *predictedRPS == 0 {
				accuracy = 1
			}
		} else {
			accuracy = math.Max(0, 1-math.Abs(*predictedRPS-actualRPS)/actualRPS)
		}
		ForecastAccuracy.Observe(accuracy)
	}
}

func RecordCache(operation, outcome string, duration time.Duration) {
	CacheOperations.WithLabelValues(operation, outcome).Inc()
	CacheDuration.WithLabelValues(operation).Observe(duration.Seconds())
}

func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/metrics" {
			next.ServeHTTP(w, r)
			return
		}

		start := time.Now()
		statusWriter := &responseWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(statusWriter, r)

		endpoint := endpointName(r.URL.Path)
		status := strconv.Itoa(statusWriter.status)
		TotalRequests.WithLabelValues(r.Method, endpoint, status).Inc()
		RequestDuration.WithLabelValues(r.Method, endpoint).Observe(time.Since(start).Seconds())
		if statusWriter.status >= http.StatusBadRequest {
			RequestErrors.WithLabelValues(r.Method, endpoint, status).Inc()
		}
	})
}

func endpointName(path string) string {
	switch path {
	case "/healthz", "/metrics", "/analyze", "/analyze/latest":
		return path
	default:
		return "unmatched"
	}
}

type responseWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (w *responseWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.status = status
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *responseWriter) Write(data []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(data)
}
