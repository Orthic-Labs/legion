package audit

import (
	"strings"
	"testing"
)

func TestEvaluateTriggerPathWitnesses(t *testing.T) {
	paths := []string{"src/index.tsx", "db/migrations/001.sql", "README.md"}
	ui := EvaluateTriggerSnapshot("a11y", paths, nil)
	if ui == nil || !ui.Fired || len(ui.EvidencePaths) != 1 || ui.EvidencePaths[0] != "src/index.tsx" {
		t.Fatalf("unexpected a11y evidence: %#v", ui)
	}
	data := EvaluateTriggerSnapshot("data-safety", paths, nil)
	if data == nil || !data.Fired || len(data.EvidencePaths) != 1 {
		t.Fatalf("unexpected data evidence: %#v", data)
	}
	empty := EvaluateTriggerSnapshot("release-readiness", []string{"main.go"}, nil)
	if empty == nil || empty.Fired || !strings.Contains(empty.Reason, "zero hits") || len(empty.ApplicablePaths()) != 0 {
		t.Fatalf("unexpected exclusion: %#v", empty)
	}
}

func TestEvaluateTriggerContentWitnessAndUnavailable(t *testing.T) {
	paths := []string{"src/main.rs", "src/large.rs", "src/missing.ts"}
	contents := map[string][]byte{"src/main.rs": []byte("fn main() { Command::new(\"worker\"); }"), "src/large.rs": []byte(strings.Repeat("x", triggerScanCap+1))}
	got := EvaluateTriggerSnapshot("resilience", paths, contents)
	if got == nil || !got.Fired || len(got.EvidencePaths) != 1 || got.EvidencePaths[0] != "src/main.rs" {
		t.Fatalf("unexpected resilience evidence: %#v", got)
	}
	if len(got.UnavailablePaths) != 2 || len(got.ApplicablePaths()) != 1 || got.ApplicablePaths()[0] != "src/main.rs" {
		t.Fatalf("unavailable paths not retained: %#v", got)
	}
	platform := EvaluateTriggerSnapshot("platform-parity", []string{"src/lib.ts"}, map[string][]byte{"src/lib.ts": []byte("const x = usePlatform();")})
	if platform == nil || !platform.Fired || platform.EvidencePaths[0] != "src/lib.ts" {
		t.Fatalf("unexpected platform evidence: %#v", platform)
	}
}

func TestTriggerSnapshotBindsCheckedPaths(t *testing.T) {
	e := EvaluateTriggerSnapshot("a11y", []string{"b.html"}, nil)
	snapshot, err := e.Snapshot("sha256:inventory", []string{"b.html", "a.go"}, nil)
	if err != nil || snapshot["applicability"] != "triggered" || snapshot["digest"] == "" {
		t.Fatalf("invalid snapshot: %#v, %v", snapshot, err)
	}
	if len(snapshot["mandatoryWitnessPaths"].([]string)) != 1 {
		t.Fatalf("witness binding missing: %#v", snapshot)
	}
}

func TestEvaluateTriggerRejectsUnconditionalAndVariantLens(t *testing.T) {
	if got := EvaluateTriggerSnapshot("correctness", []string{"main.go"}, nil); got != nil {
		t.Fatalf("unconditional lens evaluated: %#v", got)
	}
	if got := EvaluateTriggerSnapshot("variant-analysis", []string{"main.go"}, nil); got != nil {
		t.Fatalf("variant lens evaluated without security verdict: %#v", got)
	}
}

func TestTriggerTruncationPreservesPositiveWitness(t *testing.T) {
	raw := []byte("usePlatform" + strings.Repeat("x", triggerScanCap))
	got := EvaluateTriggerSnapshot("platform-parity", []string{"app.ts"}, map[string][]byte{"app.ts": raw})
	if !got.Fired || len(got.UnavailablePaths) != 0 {
		t.Fatalf("confirmed match lost: %#v", got)
	}
}
