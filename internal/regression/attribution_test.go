package regression

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func writeObservation(state, mode string) {
	if len(os.Args) != 4 || !filepath.IsAbs(os.Args[3]) || mode == "wrong-phase" || mode == "no-result" {
		return
	}
	id, test := os.Args[1], os.Args[2]
	status, reason := "pass", "1 check passed"
	if state == "bug" {
		status, reason = "fail", "the primary key was lost"
	}
	if state == "crash" || mode == "wrong-reason" {
		status, reason = "fail", "network down"
	}
	switch mode {
	case "different-case":
		id = "R2"
	case "different-test":
		test = "some-other-case"
	case "no-test":
		test = ""
	case "skip":
		status = "skip"
	case "wrong-status":
		status = "pass"
	}
	b, _ := json.Marshal(map[string]any{"schema": 1, "case": id, "test": test, "status": status, "reason": reason})
	if mode == "duplicate" {
		b = append([]byte(`{"case":"someone-else",`), b[1:]...)
	}
	if mode == "trailing" {
		b = append(b, b...)
	}
	if err := os.WriteFile(os.Args[3], b, 0600); err != nil {
		os.Exit(11)
	}
}

// The ordinary command emits matching text even when its named result is absent or invalid.
func TestOnlyMeasuredNamedResultsCount(t *testing.T) {
	for _, mode := range []string{"wrong-phase", "no-result", "different-case", "different-test", "no-test", "wrong-reason", "skip", "wrong-status", "duplicate", "trailing", "source-change", "rewrite-check", "bad-cleanup"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("REGRESSION_VARIANT", mode)
			p := newProject(t, "bug", func(c *Case) {
				if mode == "wrong-phase" {
					c.Check.Setup = []string{c.Check.Command[0], "setup"}
				}
				if mode == "bad-cleanup" {
					c.Check.Cleanup = []string{c.Check.Command[0], "cleanup"}
				}
			})
			if code, out := p.run("replay"); code != 1 || p.report().Direct != 0 {
				t.Fatalf("unearned credit: %d %s", code, out)
			}
		})
	}
}

func TestEditedExecutionReceiptCannotProveAReplay(t *testing.T) {
	p := newProject(t, "bug", nil)
	if code, out := p.run("replay"); code != 0 {
		t.Fatalf("replay %d %s", code, out)
	}
	results, err := loadResults(p.dir)
	if err != nil {
		t.Fatal(err)
	}
	r := results.Cases["R1"].Runs["broken"]
	r.At = "2000-01-01T00:00:00Z"
	results.Cases["R1"].Runs["broken"] = r
	if err := results.save(p.dir); err != nil {
		t.Fatal(err)
	}
	if p.report().Direct != 0 {
		t.Fatal("a different run received credit")
	}
}

func TestDirtyCheckoutAndBlockedAttemptCannotKeepDirectCredit(t *testing.T) {
	p := newProject(t, "bug", nil)
	if code, out := p.run("replay"); code != 0 {
		t.Fatal(out)
	}
	path := filepath.Join(p.repo, "check.txt")
	if err := os.WriteFile(path, []byte("modified"), 0600); err != nil {
		t.Fatal(err)
	}
	if r := p.report(); r.Direct != 0 || r.Counts["blocked"] != 1 {
		t.Fatal("dirty checkout kept credit")
	}
	if code, _ := p.run("replay"); code != 1 {
		t.Fatal("dirty source accepted")
	}
	if err := os.WriteFile(path, []byte("newest"), 0600); err != nil {
		t.Fatal(err)
	}
	if r := p.report(); r.Direct != 0 || r.Counts["blocked"] != 1 {
		t.Fatal("blocked attempt kept stale proof")
	}
}

func TestMissingNameAndUnboundPathAreNotAReplay(t *testing.T) {
	for _, invalid := range []string{"name", "result", "case", "test"} {
		t.Run(invalid, func(t *testing.T) {
			p := newProject(t, "bug", func(c *Case) {
				if invalid == "name" {
					c.Check.Test = ""
					return
				}
				for i, v := range c.Check.Command {
					if v == "{"+invalid+"}" {
						c.Check.Command[i] = "stale"
					}
				}
			})
			if code, _ := p.run("replay"); code != 1 || p.report().Direct != 0 {
				t.Fatal("accepted an unbound command")
			}
		})
	}
}

func TestAmbiguousRegressionInput(t *testing.T) {
	file := filepath.Join(t.TempDir(), "results.json")
	for _, raw := range []string{
		`{"cases":{"R1":{},"R1":{}}}`,
		`{"cases":{"R1":{"runs":{"broken":{"exit":0,"exit":1}}}}}`,
		`{"cases":{"R1":{"runs":{"broken":{"exit":0,"Exit":1}}}}}`,
		`{"cases":{}}]`,
	} {
		if err := os.WriteFile(file, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		var r Results
		if err := decodeStrict(file, &r); err == nil {
			t.Errorf("ambiguous evidence accepted: %s", raw)
		}
	}
}
