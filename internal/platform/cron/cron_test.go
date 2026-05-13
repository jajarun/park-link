package cron_test

import (
	"context"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/majh/park-link/internal/platform/cron"
)

func TestSchedulerRunsJobsAndStops(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	s := cron.New(logger)
	var n int64
	s.AddJob("inc", 10*time.Millisecond, func() { atomic.AddInt64(&n, 1) })
	s.AddJob("panicky", 10*time.Millisecond, func() { panic("boom") }) // must not crash

	ctx, cancel := context.WithCancel(context.Background())
	s.Start(ctx)
	time.Sleep(70 * time.Millisecond)
	cancel()
	time.Sleep(30 * time.Millisecond)
	got := atomic.LoadInt64(&n)
	if got < 3 {
		t.Fatalf("expected job to have run several times, got %d", got)
	}
	before := atomic.LoadInt64(&n)
	time.Sleep(40 * time.Millisecond)
	if atomic.LoadInt64(&n) != before {
		t.Fatal("expected jobs to stop after cancel")
	}
}
