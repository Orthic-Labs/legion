package audit

import (
	"path/filepath"
	"testing"
)

func TestVerifyLensVerdictRequiresRunAndKey(t *testing.T) {
	if _, err := VerifyLensVerdict(filepath.Join(t.TempDir(), "run"), nil); err == nil {
		t.Fatal("accepted missing epoch key")
	}
}

func TestVerifyLensVerdictRequiresExecutionAndReport(t *testing.T) {
	run := t.TempDir()
	if _, err := VerifyLensVerdict(run, []byte("test-key")); err == nil {
		t.Fatal("accepted absent execution/report")
	}
}
