package analytics

import (
	"math"
	"sync"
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

type Rolling struct {
	mu     sync.Mutex
	events [WindowSize]Event
	next   int
	count  int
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

func (r *Rolling) Add(event Event) Result {
	r.mu.Lock()
	defer r.mu.Unlock()

	var result Result
	if r.count == WindowSize {
		cpuMean, rpsMean := r.means()
		result.Forecast = &Forecast{CPU: cpuMean, RPS: rpsMean}
		result.Anomaly = r.detect(event, cpuMean, rpsMean)
	}

	r.events[r.next] = event
	r.next = (r.next + 1) % WindowSize
	if r.count < WindowSize {
		r.count++
	}

	result.Average.Count = r.count
	for i := 0; i < r.count; i++ {
		result.Average.CPU += r.events[i].CPU / float64(r.count)
		result.Average.RPS += r.events[i].RPS / float64(r.count)
	}
	return result
}

func (r *Rolling) means() (float64, float64) {
	var cpuMean, rpsMean float64
	for i, previous := range r.events {
		cpuMean += (previous.CPU - cpuMean) / float64(i+1)
		rpsMean += (previous.RPS - rpsMean) / float64(i+1)
	}
	return cpuMean, rpsMean
}

func (r *Rolling) detect(event Event, cpuMean, rpsMean float64) Anomaly {
	var cpuDeviation, rpsDeviation float64
	scale := math.Sqrt(float64(WindowSize))
	for _, previous := range r.events {
		cpuDeviation = math.Hypot(cpuDeviation, (previous.CPU-cpuMean)/scale)
		rpsDeviation = math.Hypot(rpsDeviation, (previous.RPS-rpsMean)/scale)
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
