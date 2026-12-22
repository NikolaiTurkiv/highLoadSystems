package analytics

import (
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

func (r *Rolling) Add(event Event) Average {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.events[r.next] = event
	r.next = (r.next + 1) % WindowSize
	if r.count < WindowSize {
		r.count++
	}

	var avg Average
	avg.Count = r.count
	for i := 0; i < r.count; i++ {
		avg.CPU += r.events[i].CPU / float64(r.count)
		avg.RPS += r.events[i].RPS / float64(r.count)
	}
	return avg
}
