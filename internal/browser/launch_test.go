package browser

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestNormalEndKillsTheTreeAndDeletesTheProfile(t *testing.T) {
	run := newFakeRun(t, "hold", "")
	var pids map[string]int
	err := Run(context.Background(), run.cfg, func(ctx context.Context, b *Browser) error {
		run.waitReady(t)
		pids = run.pids(t)
		if !processAlive(pids["grandchild"]) || !processAlive(pids["greatgrandchild"]) {
			t.Error("the fake tree was not running while the run was in progress")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	run.assertNothingRemains(t, pids)
}

func TestErrorEndKillsTheTreeAndDeletesTheProfile(t *testing.T) {
	run := newFakeRun(t, "hold", "")
	sentinel := errors.New("capture failed")
	var pids map[string]int
	err := Run(context.Background(), run.cfg, func(ctx context.Context, b *Browser) error {
		run.waitReady(t)
		pids = run.pids(t)
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("the run's own error was lost: %v", err)
	}
	run.assertNothingRemains(t, pids)
}

func TestPanicEndKillsTheTreeAndDeletesTheProfile(t *testing.T) {
	run := newFakeRun(t, "hold", "")
	var pids map[string]int
	func() {
		defer func() {
			if recover() == nil {
				t.Error("the panic was swallowed")
			}
		}()
		Run(context.Background(), run.cfg, func(ctx context.Context, b *Browser) error {
			run.waitReady(t)
			pids = run.pids(t)
			panic("capture panicked")
		})
	}()
	run.assertNothingRemains(t, pids)
}

func TestCancelledContextKillsTheTreeWithoutAnyCloseCall(t *testing.T) {
	run := newFakeRun(t, "hold", "")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	b, err := Launch(ctx, run.cfg)
	if err != nil {
		t.Fatal(err)
	}
	run.waitReady(t)
	pids := run.pids(t)
	cancel()
	select {
	case <-b.Done():
	case <-time.After(30 * time.Second):
		t.Fatal("the browser was not cleaned up after the context was cancelled")
	}
	run.assertNothingRemains(t, pids)
	if err := b.Close(); err != nil {
		t.Fatalf("Close after the cancelled cleanup: %v", err)
	}
}

func TestChildrenLeftBehindByAnExitedBrowserAreKilled(t *testing.T) {
	run := newFakeRun(t, "orphan", "")
	b, err := Launch(context.Background(), run.cfg)
	if err != nil {
		t.Fatal(err)
	}
	run.waitReady(t)
	pids := run.pids(t)
	select {
	case <-b.Exited():
	case <-time.After(20 * time.Second):
		t.Fatal("the fake browser did not exit")
	}
	if !processAlive(pids["grandchild"]) || !processAlive(pids["greatgrandchild"]) {
		t.Fatal("the fake did not leave children behind, so this test proves nothing")
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	run.assertNothingRemains(t, pids)
}

func TestCloseIsSafeToRepeatAndToRace(t *testing.T) {
	run := newFakeRun(t, "hold", "")
	b, err := Launch(context.Background(), run.cfg)
	if err != nil {
		t.Fatal(err)
	}
	run.waitReady(t)
	pids := run.pids(t)
	results := make(chan error, 3)
	for i := 0; i < 3; i++ {
		go func() { results <- b.Close() }()
	}
	for i := 0; i < 3; i++ {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	run.assertNothingRemains(t, pids)
}

func TestLaunchFailureLeavesNoProfile(t *testing.T) {
	root := filepath.Join(t.TempDir(), "profiles")
	_, err := Launch(context.Background(), Config{Exe: filepath.Join(t.TempDir(), "no-such-browser"), ProfileRoot: root})
	if err == nil {
		t.Fatal("a missing browser started")
	}
	entries, readErr := os.ReadDir(root)
	if readErr != nil || len(entries) != 0 {
		t.Fatalf("profile left behind after a failed start: %v %v", entries, readErr)
	}
}

func TestLaunchRefusesAnAlreadyCancelledContext(t *testing.T) {
	run := newFakeRun(t, "hold", "")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Launch(ctx, run.cfg); err == nil {
		t.Fatal("started a browser under a cancelled context")
	}
	if _, err := os.Stat(filepath.Join(run.pidDir, "main.pid")); err == nil {
		t.Fatal("the browser process was started")
	}
}

func TestBrowserStartsOverAPipeWithAThrowawayProfile(t *testing.T) {
	run := newFakeRun(t, "hold", "")
	err := Run(context.Background(), run.cfg, func(ctx context.Context, b *Browser) error {
		run.waitReady(t)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(run.pidDir, "args.txt"))
	if err != nil {
		t.Fatal(err)
	}
	args := strings.Split(string(raw), "\n")
	has := func(want string) bool {
		for _, arg := range args {
			if arg == want || strings.HasPrefix(arg, want) {
				return true
			}
		}
		return false
	}
	for _, want := range []string{"--remote-debugging-pipe", "--headless", "--user-data-dir=" + run.cfg.ProfileRoot} {
		if !has(want) {
			t.Errorf("the browser was not started with %s: %v", want, args)
		}
	}
	for _, arg := range args {
		if strings.HasPrefix(arg, "--remote-debugging-port") || strings.HasPrefix(arg, "--remote-debugging-address") {
			t.Errorf("a debugging port was opened: %s", arg)
		}
	}
	if runtime.GOOS == "windows" && !has("--remote-debugging-io-pipes=") {
		t.Errorf("the Windows pipe handles were not passed: %v", args)
	}
}
