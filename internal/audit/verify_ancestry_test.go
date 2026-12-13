package audit

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRuntimeFollowupBindingRejectsUnverifiedChild(t *testing.T) {
	parent := t.TempDir()
	child := filepath.Join(parent, "followup")
	if err := os.Mkdir(child, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, "plan.json"), []byte(`{"seal":{"digest":"sha256:0000000000000000000000000000000000000000000000000000000000000000"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(child, "plan.json"), []byte(`{"followupOf":{"parentPlanDigest":"sha256:0000000000000000000000000000000000000000000000000000000000000000"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runtimeFollowupBinding(parent, child); err == nil {
		t.Fatal("runtimeFollowupBinding accepted an unverified child")
	}
}

func TestRuntimeAccountingRootRejectsFollowupOutsideFixedDirectory(t *testing.T) {
	run := t.TempDir()
	if err := os.WriteFile(filepath.Join(run, "plan.json"), []byte(`{"followupOf":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runtimeAccountingRoot(run); err == nil {
		t.Fatal("runtimeAccountingRoot accepted follow-up binding outside fixed directory")
	}
}
