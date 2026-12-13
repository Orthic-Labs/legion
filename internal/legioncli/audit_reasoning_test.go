package legioncli

import "testing"

func TestParseReasoningArgsDefaultsAndBounds(t *testing.T) {
	a, err := parseReasoningArgs([]string{"--run", "run", "--strict-no-retry"})
	if err != nil || a.run != "run" || a.maxCalls != 12 || !a.strictNoRetry {
		t.Fatalf("parsed args = %+v, err=%v", a, err)
	}
	if _, err := parseReasoningArgs([]string{"--run", "run", "--max-calls-per-packet", "13"}); err == nil {
		t.Fatal("accepted max call count above Rust bound")
	}
}

func TestParseReasoningArgsRejectsUnknownAndMissingAuthorizationInputs(t *testing.T) {
	for _, args := range [][]string{{"--run"}, {"--run", "run", "--bogus"}, {"--run", "run", "--reasoning-effort", "extreme"}} {
		if _, err := parseReasoningArgs(args); err == nil {
			t.Fatalf("accepted invalid args: %v", args)
		}
	}
}

func TestReasoningRejectsDuplicateHostOptions(t *testing.T) {
	for _, option := range []string{"--model=m", "--claude=c", "--strict-no-retry", "--max-calls-per-packet=1", "--reasoning-effort=high"} {
		if _, err := parseReasoningArgs([]string{"--run", "run", option, option}); err == nil {
			t.Fatalf("accepted repeated %q", option)
		}
	}
}
