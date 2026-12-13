package hooks

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestTrackDispatchWaitsForLateCallbackBeforeCleanup(t *testing.T) {
	ctx, finish := trackDispatch(context.Background())
	started := make(chan struct{})
	release := make(chan struct{})
	go func() {
		_, _ = awaitHandler(ctx, func() (struct{}, error) {
			close(started)
			<-release
			return struct{}{}, nil
		})
	}()
	<-started
	cleaned := make(chan struct{})
	go func() {
		finish(func() error { close(cleaned); return nil })
	}()
	select {
	case <-cleaned:
		t.Fatal("cleanup ran while callback was active")
	case <-time.After(10 * time.Millisecond):
	}
	close(release)
	select {
	case <-cleaned:
	case <-time.After(time.Second):
		t.Fatal("cleanup did not run after callback returned")
	}
}

func TestAwaitHandlerTimeoutReturnsBeforeStuckCallback(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	stuck := make(chan struct{})
	started := make(chan struct{})
	defer close(stuck)
	_, err := awaitHandler(ctx, func() (struct{}, error) {
		close(started)
		<-stuck
		return struct{}{}, errors.New("late")
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
}

func TestTrackDispatchNilContext(t *testing.T) {
	ctx, finish := trackDispatch(nil)
	if ctx == nil {
		t.Fatal("trackDispatch returned nil context")
	}
	called := false
	finish(func() error { called = true; return nil })
	if !called {
		t.Fatal("cleanup was not called")
	}
}

func TestFinishedDispatchRejectsNewCallbacks(t *testing.T) {
	ctx, finish := trackDispatch(context.Background())
	finish(func() error { return nil })
	_, err := awaitHandler(ctx, func() (int, error) { return 1, nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("late handler accepted: %v", err)
	}
}
