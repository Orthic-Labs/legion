package hooks

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestDispatchTrackerReportsCleanupFailureOnce(t *testing.T) {
	var reported []error
	_, finish := trackDispatchWithCleanupReporter(context.Background(), func(err error) {
		reported = append(reported, err)
	})
	want := errors.New("close failed")
	if got := finish(func() error { return want }); !errors.Is(got, want) {
		t.Fatalf("finish error = %v", got)
	}
	if got := finish(func() error { return errors.New("duplicate") }); got != nil {
		t.Fatalf("second finish error = %v", got)
	}
	if len(reported) != 1 || !errors.Is(reported[0], want) {
		t.Fatalf("reported = %#v", reported)
	}
}

func TestDispatchTrackerReportsLateCleanupFailure(t *testing.T) {
	reported := make(chan error, 1)
	ctx, finish := trackDispatchWithCleanupReporter(context.Background(), func(err error) { reported <- err })
	started := make(chan struct{})
	release := make(chan struct{})
	go func() {
		_, _ = awaitHandler(ctx, func() (struct{}, error) {
			close(started)
			<-release
			return struct{}{}, nil
		})
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		close(release)
		t.Fatal("callback did not start")
	}
	if err := finish(func() error { return errors.New("late close failed") }); err != nil {
		t.Fatalf("finish while active = %v", err)
	}
	close(release)
	select {
	case err := <-reported:
		if err == nil || err.Error() != "late close failed" {
			t.Fatalf("reported late cleanup error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("missing cleanup report")
	}
}
