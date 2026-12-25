package hooks

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestACallIsTiedToTheGateRunThatItsOutputNames(t *testing.T) {
	const id, other = "01798222398141027500-3da28f", "01798221268788178500-c015cb"
	home := t.TempDir()
	job := func(name, run string) string {
		dir := filepath.Join(home, "jobs", name)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if run != "" {
			if err := os.WriteFile(filepath.Join(dir, "run"), []byte(run), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return fmt.Sprintf("root build:1 runs, log %s\n", filepath.Join(dir, "01-build-1.log"))
	}
	first, second := job("01798222434635292100-80fc9a", id), job("01798222434635292101-80fc9b", other)
	without, wrong := job("01798222434635292102-80fc9c", ""), job("01798222434635292103-80fc9d", "no id")
	for _, c := range []struct{ command, output, want string }{
		{"gate build . --workspace root", "run " + id + "\nworkspace root: pass\n", id},
		{"gate build .", "run " + id + "\r\nworkspace root: pass\r\n", id},
		{"( export A=b; gate build . 2>&1 ) | tail -5", "run " + id + "\n", id},
		{"gate wait " + id, "run " + id + ": pass (exit 0)  build abc\n", id},
		{"gate build . --json", `{"status": "pass", "run_id": "` + id + `", "workflow_run_id": 12}`, id},
		{"gate build . --detach", id + "\n", id},
		{"gate build . --workspace a", first + first, id},
		{"gate build . --workspace a", "run " + other + "\n" + first, other},
		{"gate status --folder .", id + "\n", ""},
		{"gate wait a b", "run " + id + ": pass\nrun " + other + ": fail\n", ""},
		{"gate build .", first + second, ""},
		{"gate build .", first + without, ""},
		{"gate build .", wrong, ""},
		{"gate build .", "workspace root: pass\n", ""},
		{"gate build .", "log //host.example/share/jobs/01798222434635292100-80fc9a/01-build-1.log\n", ""},
		{"cat gate.txt", "run " + id + "\n", ""},
		{"ssh mac gate build .", "run " + id + "\n", ""},
	} {
		if got := gateRunOf(&Tool{Command: &c.command, Output: &c.output}); got != c.want {
			t.Errorf("%q with %q gives %q, not %q", c.command, c.output, got, c.want)
		}
	}
	if gateRunOf(nil) != "" || gateRunOf(&Tool{}) != "" {
		t.Error("a call without an output is tied to a run")
	}
}
