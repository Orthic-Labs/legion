package hooks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func stopDeadlineRequest() DispatchRequest {
	return DispatchRequest{Host: HostClaude, Hook: "stop", Input: []byte(`{"session_id":"s1","hook_event_name":"Stop"}`)}
}

// stopDeadlineDeps binds a stop handler and the real arbiter, with the user
// store as the failure recorder. A check named in stuck blocks until the test
// ends and ignores its context, like a check wedged in a subprocess.
func stopDeadlineDeps(t *testing.T, stuck map[string]bool, finished map[string]StopResult) (DispatchDependencies, func() [][2]string) {
	t.Helper()
	user := openOrdersUserStore(t)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	deps := DispatchDependencies{
		ProjectRoot: t.TempDir(),
		Failures:    &FailureRecorder{DB: user.DB},
		Stop: func(_ context.Context, name string, _ Envelope) ([]StopResult, error) {
			if stuck[name] {
				<-release
				return nil, nil
			}
			if result, ok := finished[name]; ok {
				return []StopResult{result}, nil
			}
			return nil, nil
		},
		Arbiter: func(ctx context.Context, env Envelope, results []StopResult) (HookResult, error) {
			return arbitrateConfiguredStop(ctx, nil, env, results)
		},
	}
	rows := func() [][2]string {
		t.Helper()
		found, err := user.DB.Query("SELECT module, outcome FROM hook_errors ORDER BY id")
		if err != nil {
			t.Fatal(err)
		}
		defer found.Close()
		var out [][2]string
		for found.Next() {
			var row [2]string
			if err := found.Scan(&row[0], &row[1]); err != nil {
				t.Fatal(err)
			}
			out = append(out, row)
		}
		return out
	}
	return deps, rows
}

// The audit's evidence: a stop that ran past its deadline was allowed with no
// warning, because the arbiter that renders it had no time left. Driven through
// Dispatch, the real stop entry, with a check that never returns.
func TestStopDeadlineRendersOneWarningNamingTheCheck(t *testing.T) {
	deps, rows := stopDeadlineDeps(t, map[string]bool{"stop_verify": true}, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()

	response, err := Dispatch(ctx, stopDeadlineRequest(), deps)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a check that did not finish must be reported as a timeout: %v", err)
	}
	if response.Result.Decision != "allow" {
		t.Fatalf("a timeout alone never reopens the turn: %+v", response.Result)
	}
	if got := strings.Count(response.Output, "verification did not finish"); got != 1 {
		t.Fatalf("want exactly one visible warning, got %d in %q", got, response.Output)
	}
	if !strings.Contains(response.Output, "stop_verify timed out") || !strings.Contains(response.Output, "allowed unverified") {
		t.Fatalf("the warning must name the check and say the stop is unverified: %q", response.Output)
	}
	var verify [2]string
	for _, row := range rows() {
		if row[0] == "stop_verify" {
			verify = row
		}
	}
	if verify != [2]string{"stop_verify", "unverified"} {
		t.Fatalf("the timed-out check must be recorded as unverified, rows=%v", rows())
	}
}

// A timeout is not a finding, but a finding some other check already confirmed
// still reopens the turn once, and the warning rides with it.
func TestStopDeadlineKeepsAConfirmedReopen(t *testing.T) {
	deps, _ := stopDeadlineDeps(t,
		map[string]bool{"progress": true},
		map[string]StopResult{"stop_verify": {Reopen: true, Reason: "tests were weakened", Kind: "verification"}})
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()

	response, _ := Dispatch(ctx, stopDeadlineRequest(), deps)
	if response.Result.Decision != "deny" || !strings.Contains(response.Result.Reason, "tests were weakened") {
		t.Fatalf("a confirmed finding must still reopen: %+v", response.Result)
	}
	if !strings.Contains(response.Result.UserMessage, "progress timed out") {
		t.Fatalf("the warning must accompany the reopen: %q", response.Result.UserMessage)
	}
	// The host sees only the rendered output: the warning must be in it too.
	var out map[string]any
	if err := json.Unmarshal([]byte(response.Output), &out); err != nil {
		t.Fatalf("stop output: %v %q", err, response.Output)
	}
	if out["decision"] != "block" || !strings.Contains(fmt.Sprint(out["systemMessage"]), "progress timed out") {
		t.Fatalf("the rendered reopen must carry the warning: %q", response.Output)
	}
	for _, host := range []string{HostCodex} {
		got, err := Render(host, "stop", response.Result)
		if err != nil || !strings.Contains(got, "progress timed out") || !strings.Contains(got, `"block"`) {
			t.Fatalf("%s stop render keeps the warning on a reopen: %v %q", host, err, got)
		}
	}
}

// The warning must not depend on the arbiter having time: RunStop adds it.
func TestRunStopWarnsEvenWhenTheArbiterCannotRun(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()
	got, err := RunStop(ctx, Envelope{Hook: "stop", Event: "stop"}, "", func(context.Context, string, Envelope) ([]StopResult, error) {
		<-release
		return nil, nil
	}, func(ctx context.Context, _ Envelope, _ []StopResult) (HookResult, error) {
		<-ctx.Done()
		return HookResult{Decision: "deny"}, ctx.Err()
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
	if got.Decision != "allow" || strings.Count(got.UserMessage, "verification did not finish") != 1 {
		t.Fatalf("got %+v", got)
	}
}

func TestRunStopDoesNotWarnForACancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got, err := RunStop(ctx, Envelope{Hook: "stop", Event: "stop"}, "", func(context.Context, string, Envelope) ([]StopResult, error) {
		return nil, nil
	}, func(context.Context, Envelope, []StopResult) (HookResult, error) { return HookResult{}, nil })
	if !errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || got.UserMessage != "" {
		t.Fatalf("a canceled stop is not a timed-out check: %+v, %v", got, err)
	}
}

func TestFailureRecordUsesOnlyRemainingStopReserve(t *testing.T) {
	now := time.Now()
	caller, cancel := context.WithCancel(context.Background())
	defer cancel()
	long := allocateStopRecordWindow(now.Add(10*time.Second), now)
	short := allocateStopRecordWindow(now.Add(time.Second), now)
	for _, tc := range []struct {
		name   string
		event  string
		window stopRecordWindow
		now    time.Time
		want   time.Duration
	}{
		{"long reserve is capped", "stop", long, now, stopReserve},
		{"early error on short deadline cannot borrow time", "stop", short, now, 250 * time.Millisecond},
		{"remaining reserve is used", "stop", short, now.Add(850 * time.Millisecond), 150 * time.Millisecond},
		{"spent reserve keeps bounded fallback", "stop", short, now.Add(time.Second), failureRecordFallback},
		{"other hooks do not get more time", "pre_tool", long, now, failureRecordFallback},
		{"missing deadline keeps fallback", "stop", stopRecordWindow{}, now, failureRecordFallback},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := failureRecordBudget(tc.event, caller, tc.window, tc.now); got != tc.want {
				t.Fatalf("record budget = %s, want %s", got, tc.want)
			}
		})
	}
	cancel()
	if got := failureRecordBudget("stop", caller, long, now); got != failureRecordFallback {
		t.Fatalf("cancelled caller acquired a larger recording reserve: %s", got)
	}
}

func TestFailureRecordContextLateCancellation(t *testing.T) {
	now := time.Now()
	caller, cancel := context.WithCancel(context.Background())
	defer cancel()
	window := allocateStopRecordWindow(now.Add(10*time.Second), now)
	recordCtx, done := failureRecordContext("stop", caller, window, now)
	defer done()
	if recordCtx.Err() != nil {
		t.Fatal("recording ended before caller cancellation")
	}
	cancel()
	<-recordCtx.Done()
	if !errors.Is(recordCtx.Err(), context.Canceled) {
		t.Fatalf("late cancellation waited for the recording deadline: %v", recordCtx.Err())
	}
}
