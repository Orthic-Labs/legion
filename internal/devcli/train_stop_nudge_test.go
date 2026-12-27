package devcli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTrainStopNudgeWritesAModel(t *testing.T) {
	dir := t.TempDir()
	labels, target := filepath.Join(dir, "labels.jsonl"), filepath.Join(dir, "model.bin")
	var lines strings.Builder
	for i := range 20 {
		fmt.Fprintf(&lines, `{"chat":"c%d","user":"do it","final":"Built part %d.\n\nPush it now?","push":true}`+"\n", i, i)
		fmt.Fprintf(&lines, `{"chat":"c%d","user":"do it","final":"Built and pushed part %d.","push":false}`+"\n", i, i)
	}
	if err := os.WriteFile(labels, []byte(lines.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := Run([]string{"train-stop-nudge", labels, "--out", target}, &out, &errOut); code != 0 {
		t.Fatalf("code=%d err=%q", code, errOut.String())
	}
	if info, err := os.Stat(target); err != nil || info.Size() < 1<<18 {
		t.Errorf("model file: %v %v", info, err)
	}
	if got := out.String(); !strings.Contains(got, "40 labelled endings") || !strings.Contains(got, "100% of its pushes are right, and it catches 100%") {
		t.Errorf("report: %s", got)
	}
	if err := os.WriteFile(labels, []byte("{\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := Run([]string{"train-stop-nudge", labels}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "line 1") {
		t.Errorf("a broken file: code=%d err=%q", code, errOut.String())
	}
}
