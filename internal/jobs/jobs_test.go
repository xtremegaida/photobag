package jobs

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"photobag/internal/events"
)

// Ctrl+C ends the context the manager was made with: running jobs must see
// it, and queued ones must not start.
func TestStoppingEndsRunningJobs(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	m := NewManager(ctx, events.New(), slog.New(slog.DiscardHandler))
	started, ended := make(chan struct{}), make(chan error, 1)
	m.Submit("test", "Runs until stopped", func(ctx context.Context, report func(any, string)) (any, error) {
		close(started)
		<-ctx.Done()
		ended <- ctx.Err()
		return nil, ctx.Err()
	})
	queued := make(chan struct{})
	m.Submit("test", "Waits its turn", func(ctx context.Context, report func(any, string)) (any, error) {
		close(queued)
		return nil, nil
	})
	<-started
	stop()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the running job was not told to stop")
	}
	select {
	case <-queued:
		t.Error("a queued job was started while stopping")
	case <-time.After(100 * time.Millisecond):
	}
}
