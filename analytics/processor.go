package analytics

import (
	"context"
	"errors"
)

var ErrStopped = errors.New("processor stopped")

// WindowStore atomically returns the previous window and appends the event.
type WindowStore interface {
	AppendEvent(context.Context, Event) ([]Event, error)
}

type outcome struct {
	result Result
	err    error
}

type job struct {
	ctx    context.Context
	event  Event
	result chan outcome
}

type Processor struct {
	jobs   chan job
	done   chan struct{}
	cancel context.CancelFunc
}

func NewProcessor(store WindowStore) *Processor {
	ctx, cancel := context.WithCancel(context.Background())
	p := &Processor{jobs: make(chan job, 256), done: make(chan struct{}), cancel: cancel}
	go func() {
		defer close(p.done)
		for {
			select {
			case <-ctx.Done():
				return
			case j := <-p.jobs:
				if j.ctx.Err() != nil {
					continue
				}
				previous, err := store.AppendEvent(j.ctx, j.event)
				if err != nil {
					j.result <- outcome{err: err}
					continue
				}
				j.result <- outcome{result: Analyze(previous, j.event)}
			}
		}
	}()
	return p
}

func (p *Processor) Submit(ctx context.Context, event Event) (Result, error) {
	j := job{ctx: ctx, event: event, result: make(chan outcome, 1)}
	select {
	case <-ctx.Done():
		return Result{}, ctx.Err()
	case <-p.done:
		return Result{}, ErrStopped
	case p.jobs <- j:
	}
	select {
	case <-ctx.Done():
		return Result{}, ctx.Err()
	case <-p.done:
		return Result{}, ErrStopped
	case result := <-j.result:
		return result.result, result.err
	}
}

func (p *Processor) Close() {
	p.cancel()
	<-p.done
}
