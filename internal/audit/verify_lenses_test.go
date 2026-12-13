package audit

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestLensReceiptPartBounds(t *testing.T) {
	for _, tc := range []struct {
		number, total string
		ok            bool
	}{
		{"1", "1", true}, {"2", "3", true}, {"0", "2", false}, {"3", "2", false},
		{"1", "4294967296", false}, {"1.5", "2", false}, {"-1", "1", false},
	} {
		_, _, err := lensPartNumbers(map[string]any{"number": json.Number(tc.number), "total": json.Number(tc.total)})
		if (err == nil) != tc.ok {
			t.Errorf("part %s of %s: %v", tc.number, tc.total, err)
		}
	}
	if n, total, err := lensPartNumbers(nil); n != 0 || total != 0 || err != nil {
		t.Fatal("whole-lens packet treated as partitioned")
	}
}

func TestVerifyLensVerdictRequiresRunAndKey(t *testing.T) {
	if _, err := VerifyLensVerdict(filepath.Join(t.TempDir(), "run"), nil, nil); err == nil {
		t.Fatal("accepted missing epoch key")
	}
}

func TestVerifyLensVerdictRequiresExecutionAndReport(t *testing.T) {
	run := t.TempDir()
	key := []byte("test-key")
	plan := marshalRuntimeJSON(map[string]any{"epoch": map[string]any{"digest": domainDigest("legion-audit-epoch:v1", key)}})
	if _, err := VerifyLensVerdict(run, key, plan); err == nil {
		t.Fatal("accepted absent execution/report")
	}
}
