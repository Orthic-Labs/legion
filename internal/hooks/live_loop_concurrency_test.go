package hooks

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"modernc.org/sqlite"

	"github.com/Orthic-Labs/legion/internal/state"
)

// Hooks run as separate processes, each with its own connection. N events that
// arrive together must each be counted: the sequence read and the counter
// update share one immediate write transaction, so no update is lost and none
// fails with SQLITE_BUSY_SNAPSHOT. Every goroutine here has its own handle on
// the one store file, the same shape as N hook processes.
func TestLoopGuardParallelEventsAreAllCounted(t *testing.T) {
	const n = 8
	ctx := context.Background()
	home, project := t.TempDir(), t.TempDir()
	stores := make([]*state.Store, n)
	for i := range stores {
		st, err := state.CreateOrOpenRepo(ctx, &sqlite.Driver{}, state.HostPlatform(), home, project, "")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.Close() })
		stores[i] = st
	}
	if _, err := stores[0].DB.Exec("INSERT INTO turns (session, turn, fp, ts) VALUES ('s1', 1, 'fp', 1)"); err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	start := make(chan struct{})
	errs := make(chan error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := liveLoopGuard(ctx, stores[i].DB, loopEdit(root, fmt.Sprintf("pkg/f%d.go", i)))
			errs <- err
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("a parallel event failed instead of waiting its turn: %v", err)
		}
	}

	var calls, maxSeq, turnCalls int
	db := stores[0].DB
	if err := db.QueryRow("SELECT COUNT(*), COALESCE(MAX(seq),0) FROM loop_calls WHERE session = 's1'").Scan(&calls, &maxSeq); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT turn_calls FROM turns WHERE session = 's1' AND turn = 1").Scan(&turnCalls); err != nil {
		t.Fatal(err)
	}
	if calls != n || maxSeq != n || turnCalls != n {
		t.Fatalf("N=%d parallel events: loop_calls=%d max(seq)=%d turn_calls=%d", n, calls, maxSeq, turnCalls)
	}
}

// The compiled-glob cache is shared by handlers that run on their own
// goroutines (a timed-out handler outlives its dispatch). It is a sync.Map;
// this exercises it from many goroutines at once. Run it with the race
// detector (go test -race) to have the detector check it; without -race it
// still checks every goroutine got a working, identical pattern.
func TestRouterGlobCacheIsSafeUnderConcurrentUse(t *testing.T) {
	patterns := []string{"src/**/*.go", "docs/*.md", "**/testdata/**", "cmd/?/main.go", "internal/hooks/*"}
	cases := map[string][]struct {
		path string
		want bool
	}{
		"src/**/*.go":    {{"src/a/b.go", true}, {"lib/b.go", false}},
		"docs/*.md":      {{"docs/a.md", true}, {"docs/x/a.md", false}},
		"**/testdata/**": {{"a/testdata/b/c", true}, {"a/data/b", false}},
		"cmd/?/main.go":  {{"cmd/x/main.go", true}, {"cmd/xy/main.go", false}},
		"internal/hooks/*": {
			{"internal/hooks/a.go", true}, {"internal/other/a.go", false},
		},
	}
	var wg sync.WaitGroup
	failures := make(chan string, 64)
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				pattern := patterns[(g+i)%len(patterns)]
				rx := hgRouterGlob(pattern)
				for _, c := range cases[pattern] {
					if rx.MatchString(c.path) != c.want {
						select {
						case failures <- fmt.Sprintf("%s vs %s: want %v", pattern, c.path, c.want):
						default:
						}
						return
					}
				}
			}
		}()
	}
	wg.Wait()
	close(failures)
	for msg := range failures {
		t.Error(msg)
	}
}
