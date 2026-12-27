package regression

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Orthic-Labs/legion/internal/delivery"
)

// maxLog is how much of a run's output is kept as evidence: its end.
const maxLog = 4 << 20

var (
	runNames   = []string{"broken", "fixed", "current"}
	markStates = []string{"rollback", "partial", "blocked"}
)

// Run is one execution of a check at one revision.
type Run struct {
	Revision string  `json:"revision"`
	Check    string  `json:"check"`
	Exit     int     `json:"exit"`
	Stopped  string  `json:"stopped,omitempty"`
	Evidence string  `json:"evidence"`
	SHA256   string  `json:"sha256"`
	Seconds  float64 `json:"seconds,omitempty"`
	At       string  `json:"at"`
}

// Result is what is known about one case.
type Result struct {
	State string         `json:"state,omitempty"`
	Note  string         `json:"note,omitempty"`
	Runs  map[string]Run `json:"runs,omitempty"`
}

// Results is the local evidence for one register.
type Results struct {
	Schema int               `json:"schema"`
	Cases  map[string]Result `json:"cases"`
}

func resultsPath(dir string) string { return filepath.Join(dir, "results.json") }

func loadResults(dir string) (Results, error) {
	r := Results{Schema: 1}
	err := decodeStrict(resultsPath(dir), &r)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return r, err
	}
	if r.Schema != 1 {
		return r, fmt.Errorf("%s: schema is %d, want 1", resultsPath(dir), r.Schema)
	}
	if r.Cases == nil {
		r.Cases = map[string]Result{}
	}
	return r, nil
}

func writeJSON(path string, value any) error {
	var raw bytes.Buffer
	enc := json.NewEncoder(&raw)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(value); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw.Bytes(), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (r Results) save(dir string) error { return writeJSON(resultsPath(dir), r) }

// setRun replaces one run of a case and writes the results.
func (r Results) setRun(dir, id, name string, run Run) error {
	result := r.Cases[id]
	if result.Runs == nil {
		result.Runs = map[string]Run{}
	}
	result.Runs[name] = run
	r.Cases[id] = result
	return r.save(dir)
}

// keepLog stores the end of a log without the secrets it may hold.
func keepLog(dir, id, name string, log *os.File) (rel, sum string, err error) {
	size, err := log.Seek(0, io.SeekEnd)
	if err != nil {
		return "", "", err
	}
	if _, err = log.Seek(max(0, size-maxLog), io.SeekStart); err != nil {
		return "", "", err
	}
	raw, err := io.ReadAll(io.LimitReader(log, maxLog))
	if err != nil {
		return "", "", err
	}
	text := []byte(delivery.RedactSecrets(strings.ToValidUTF8(string(raw), "?")))
	rel = "evidence/" + id + "-" + name + ".log"
	hash := sha256.Sum256(text)
	return rel, hex.EncodeToString(hash[:]), os.WriteFile(filepath.Join(dir, filepath.FromSlash(rel)), text, 0o600)
}

// judge reads a run's evidence and says why it does not prove what it should,
// or returns "".
func judge(dir string, c Case, name string, run Run, revision string) string {
	if c.Check == nil {
		return "the register has no check for it"
	}
	if run.Check != digest(c.Check) {
		return name + ": the check changed after this run"
	}
	if run.Revision != revision {
		return name + ": the run is of another revision"
	}
	if run.Stopped != "" {
		return name + ": " + run.Stopped
	}
	rel := filepath.FromSlash(run.Evidence)
	if !filepath.IsLocal(rel) {
		return name + ": the evidence is outside the results folder"
	}
	raw, err := os.ReadFile(filepath.Join(dir, rel))
	if err != nil || len(raw) == 0 {
		return name + ": the evidence is missing"
	}
	if sum := sha256.Sum256(raw); hex.EncodeToString(sum[:]) != run.SHA256 {
		return name + ": the evidence changed after the run"
	}
	failed := strings.Contains(string(raw), c.Check.Failure)
	switch {
	case name == "broken" && run.Exit == 0:
		return "broken: the check passed, so it does not catch this failure"
	case name == "broken" && !failed:
		return "broken: it failed for another reason"
	case name != "broken" && (run.Exit != 0 || failed):
		return fmt.Sprintf("%s: the check failed (exit %d)", name, run.Exit)
	case name != "broken" && !strings.Contains(string(raw), c.Check.Passed):
		return name + ": exit 0, but the log does not show that the check ran"
	}
	return ""
}

func revisionOf(c Case, name, current string) string {
	switch name {
	case "broken":
		return c.Broken
	case "fixed":
		return c.Fixed
	}
	return current
}

// states are the groups of the report. Only direct counts towards the target.
var states = []string{"direct", "rejected", "partial", "rollback", "blocked", "untested"}

// classify puts a case in one group and says why.
func classify(dir string, c Case, result Result, current string) (state, why string) {
	if len(result.Runs) > 0 {
		for _, name := range runNames {
			run, ok := result.Runs[name]
			if !ok {
				why = name + ": not run"
			} else {
				why = judge(dir, c, name, run, revisionOf(c, name, current))
			}
			if why != "" {
				break
			}
		}
		if why == "" {
			return "direct", ""
		}
	}
	if slices.Contains(markStates, result.State) {
		if why != "" {
			return result.State, result.Note + " (" + why + ")"
		}
		return result.State, result.Note
	}
	if why != "" {
		return "rejected", why
	}
	if c.Check == nil {
		return "untested", "no check"
	}
	return "untested", "the check was not run"
}
