package cron

import (
	"context"
	"log/slog"
	"time"
)

type job struct {
	name  string
	every time.Duration
	fn    func()
}

type Scheduler struct {
	logger *slog.Logger
	jobs   []job
}

func New(logger *slog.Logger) *Scheduler { return &Scheduler{logger: logger} }

func (s *Scheduler) AddJob(name string, every time.Duration, fn func()) {
	s.jobs = append(s.jobs, job{name: name, every: every, fn: fn})
}

func (s *Scheduler) Start(ctx context.Context) {
	for _, j := range s.jobs {
		j := j
		go func() {
			t := time.NewTicker(j.every)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					s.runSafely(j)
				}
			}
		}()
	}
}

func (s *Scheduler) runSafely(j job) {
	defer func() {
		if r := recover(); r != nil {
			s.logger.Error("cron job panicked", "job", j.name, "panic", r)
		}
	}()
	j.fn()
}
