package analytics

import (
	"math"
	"testing"
	"time"
)

func TestSyntheticForecastAccuracyAndFalsePositiveRate(t *testing.T) {
	window := make([]Event, 0, WindowSize)
	var accuracySum float64
	var normalEvents int
	var falsePositives int
	var injectedAnomalies int

	for i := 0; i < 5050; i++ {
		phase := 2 * math.Pi * float64(i%WindowSize) / WindowSize
		event := Event{
			Timestamp: time.Unix(int64(i), 0),
			CPU:       50 + 6*math.Sin(phase),
			RPS:       100 + 8*math.Sin(phase),
		}
		injected := i >= WindowSize && i%250 == 0
		if injected {
			event.CPU += 30
			event.RPS += 50
		}

		result := Analyze(window, event)
		if i >= WindowSize {
			if result.Forecast == nil {
				t.Fatalf("forecast is missing after the window filled at event %d", i)
			}
			if injected {
				injectedAnomalies++
				if !result.Anomaly.Detected {
					t.Errorf("injected anomaly at event %d was not detected", i)
				}
			} else {
				normalEvents++
				if result.Anomaly.Detected {
					falsePositives++
				}
				accuracy := math.Max(0, 1-math.Abs(result.Forecast.RPS-event.RPS)/event.RPS)
				accuracySum += accuracy
			}
		}

		window = append(window, event)
		if len(window) > WindowSize {
			window = window[1:]
		}
	}

	accuracy := accuracySum / float64(normalEvents)
	falsePositiveRate := float64(falsePositives) / float64(normalEvents)
	if accuracy <= 0.70 {
		t.Errorf("forecast accuracy = %.3f, want > 0.70", accuracy)
	}
	if falsePositiveRate >= 0.10 {
		t.Errorf("false positive rate = %.3f, want < 0.10", falsePositiveRate)
	}
	if injectedAnomalies == 0 {
		t.Fatal("synthetic input did not include any anomalies")
	}
}
