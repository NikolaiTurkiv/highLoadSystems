package analytics

import (
	"math"
	"time"
)

const WindowSize = 50

type Event struct {
	Timestamp time.Time `json:"timestamp"`
	CPU       float64   `json:"cpu"`
	RPS       float64   `json:"rps"`
}

type Average struct {
	CPU   float64 `json:"cpu"`
	RPS   float64 `json:"rps"`
	Count int     `json:"count"`
}

const ZThreshold = 2.0

type Anomaly struct {
	Ready     bool     `json:"ready"`
	Detected  bool     `json:"detected"`
	CPUZScore *float64 `json:"cpu_z_score"`
	RPSZScore *float64 `json:"rps_z_score"`
}

type Forecast struct {
	CPU float64 `json:"cpu"`
	RPS float64 `json:"rps"`
}

type Result struct {
	Average  Average   `json:"average"`
	Anomaly  Anomaly   `json:"anomaly"`
	Forecast *Forecast `json:"forecast"`
}

// Analyze compares the event with the previous window in arrival order.
func Analyze(previous []Event, event Event) Result {
	if len(previous) > WindowSize {
		previous = previous[len(previous)-WindowSize:]
	}
	var result Result
	if len(previous) == WindowSize {
		cpuMean, rpsMean := means(previous)
		result.Forecast = &Forecast{CPU: cpuMean, RPS: rpsMean}
		result.Anomaly = detect(previous, event, cpuMean, rpsMean)
	}
	current := previous
	if len(current) == WindowSize {
		current = current[1:]
	}
	// Compute the new average without changing the caller's slice.
	cpuMean, rpsMean := means(current)
	count := len(current) + 1
	result.Average = Average{
		CPU:   cpuMean + (event.CPU-cpuMean)/float64(count),
		RPS:   rpsMean + (event.RPS-rpsMean)/float64(count),
		Count: count,
	}
	return result
}

func means(events []Event) (float64, float64) {
	var cpuMean, rpsMean float64
	for i, event := range events {
		cpuMean += (event.CPU - cpuMean) / float64(i+1)
		rpsMean += (event.RPS - rpsMean) / float64(i+1)
	}
	return cpuMean, rpsMean
}

func detect(previous []Event, event Event, cpuMean, rpsMean float64) Anomaly {
	var cpuDeviation, rpsDeviation float64
	scale := math.Sqrt(float64(len(previous)))
	for _, item := range previous {
		cpuDeviation = math.Hypot(cpuDeviation, (item.CPU-cpuMean)/scale)
		rpsDeviation = math.Hypot(rpsDeviation, (item.RPS-rpsMean)/scale)
	}
	cpuScore, cpuAnomaly := zScore(event.CPU, cpuMean, cpuDeviation)
	rpsScore, rpsAnomaly := zScore(event.RPS, rpsMean, rpsDeviation)
	return Anomaly{
		Ready: true, Detected: cpuAnomaly || rpsAnomaly,
		CPUZScore: cpuScore, RPSZScore: rpsScore,
	}
}

func zScore(value, mean, deviation float64) (*float64, bool) {
	if deviation == 0 {
		if value == mean {
			score := 0.0
			return &score, false
		}
		return nil, true
	}
	score := (value - mean) / deviation
	if math.IsInf(score, 0) || math.IsNaN(score) {
		return nil, true
	}
	return &score, math.Abs(score) > ZThreshold
}
