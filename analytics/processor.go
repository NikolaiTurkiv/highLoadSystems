package analytics

import (
	"context"
	"errors"
)

var ErrStopped = errors.New("processor stopped")

type job struct {
	ctx    context.Context
	event  Event
	result chan Result
}

type Processor struct {
	jobs   chan job
	done   chan struct{}
	cancel context.CancelFunc
}

func NewProcessor() *Processor {
	ctx, cancel := context.WithCancel(context.Background())
	p := &Processor{
		jobs: make(chan job, 256), done: make(chan struct{}), cancel: cancel,
	}
	go func() {
		defer close(p.done)
		var rolling Rolling
		for {
			select {
			case <-ctx.Done():
				return
			case j := <-p.jobs:
				if j.ctx.Err() == nil {
					j.result <- rolling.Add(j.event)
				}
			}
		}
	}()
	return p
}

func (p *Processor) Submit(ctx context.Context, event Event) (Result, error) {
	j := job{ctx: ctx, event: event, result: make(chan Result, 1)}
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
		return result, nil
	}
}

func (p *Processor) Close() {
	p.cancel()
	<-p.done
}
