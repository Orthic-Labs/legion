package audit

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestRuffInputsRejectTraversalAndNonRegularFiles(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "src"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../source.py", "src", "src/../source.py"} {
		if _, _, err := readRuffInputs(root, PythonScope{Entries: []PythonEntry{{Path: name}}}); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
}

func TestRuffOutputOverflowStaysRejected(t *testing.T) {
	var buf boundedRuffBuffer
	if _, err := buf.Write(make([]byte, ruffOutputLimit+1)); err != nil {
		t.Fatal(err)
	}
	if _, err := buf.Write([]byte("[]")); err != nil {
		t.Fatal(err)
	}
	if !buf.overflow || buf.buf.Len() != 0 {
		t.Fatal("accepted report suffix after oversize output")
	}
}

func TestRunRuffRejectsUnboundInputsBeforeExecution(t *testing.T) {
	if _, err := RunRuff(context.Background(), t.TempDir(), []byte("{}"), "sha256:bad", "ruff"); err == nil {
		t.Fatal("unbound inventory accepted")
	}
	if _, err := RunRuff(context.Background(), t.TempDir(), nil, "", "ruff"); err == nil {
		t.Fatal("missing digest accepted")
	}
}

func TestRunRuffRejectsToolInjection(t *testing.T) {
	if _, err := RunRuff(context.Background(), t.TempDir(), nil, "", "ruff\n--version"); err != ErrRuffTool {
		t.Fatalf("err=%v", err)
	}
}
