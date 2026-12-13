package hooks

import (
	"encoding/json"
	"testing"
)

func TestLiveEditGuardPathPolicy(t *testing.T) {
	for _, tc := range []struct {
		path, freeze string
		want         bool
	}{
		{".legion/state.db", "", true},
		{"internal/hooks/live.go", "internal", true},
		{"cmd/main.go", "internal", false},
	} {
		if got := liveProtectedPath(tc.path) || (tc.freeze != "" && liveUnder(tc.path, tc.freeze)); got != tc.want {
			t.Errorf("path policy (%q, %q) = %v, want %v", tc.path, tc.freeze, got, tc.want)
		}
	}
}

func TestLiveEditGuardScopeGlobs(t *testing.T) {
	if !liveInScope("internal/hooks/live.go", []string{"internal/hooks/*"}) {
		t.Fatal("scope glob rejected matching path")
	}
	if liveInScope("cmd/main.go", []string{"internal/hooks/*"}) {
		t.Fatal("scope glob accepted outside path")
	}
}

func TestLiveEditGuardDetectsWeakenedAssertions(t *testing.T) {
	old, _ := json.Marshal("func TestX(t *testing.T) { t.Fatal(\"old\") }")
	newText, _ := json.Marshal("func TestX(t *testing.T) {}")
	env := Envelope{Tool: &Tool{Kind: "edit", Input: map[string]json.RawMessage{"old": old, "new": newText}}}
	if got := liveWeakened(env, "tests/example_test.go"); got == "" {
		t.Fatal("assertion removal was not detected")
	}
}
