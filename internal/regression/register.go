// Package regression measures how many of a project's known, reproducible past
// failures its checks catch: a check counts for a case only when it rejects
// the broken revision for the recorded reason and accepts the fixed and
// current ones.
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
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Check is the command that has to catch one case.
type Check struct {
	Test    string   `json:"test,omitempty"`
	Command []string `json:"command,omitempty"`
	Files   []string `json:"files,omitempty"`
	Setup   []string `json:"setup,omitempty"`
	Cleanup []string `json:"cleanup,omitempty"`
	Failure string   `json:"failure"`
	Passed  string   `json:"passed"`
	Timeout int      `json:"timeout_seconds,omitempty"`
}

// Case is one known failure that can be reproduced.
type Case struct {
	ID         string   `json:"id"`
	Cause      string   `json:"cause"`
	Platform   string   `json:"platform"`
	Trigger    string   `json:"trigger"`
	Expected   string   `json:"expected"`
	Observed   string   `json:"observed"`
	Entry      string   `json:"entry"`
	Broken     string   `json:"broken"`
	Fixed      string   `json:"fixed"`
	Impact     string   `json:"impact"`
	Recurrence int      `json:"recurrence"`
	Sources    []string `json:"sources"`
	Check      *Check   `json:"check,omitempty"`
}

// Aside is an incident kept outside the denominator, with the reason.
type Aside struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// Register is the frozen list of cases. Frozen covers everything except the
// checks, so a check can be added without changing the denominator.
type Register struct {
	Schema   int     `json:"schema"`
	Project  string  `json:"project"`
	Version  string  `json:"version"`
	Frozen   string  `json:"frozen"`
	Cases    []Case  `json:"cases"`
	Excluded []Aside `json:"excluded"`
	Unknown  []Aside `json:"unknown"`
}

var (
	idRE       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
	revisionRE = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
	impacts    = []string{"high", "medium", "low"}
	platforms  = map[string]string{"any": "", "windows": "windows", "macos": "darwin", "linux": "linux"}
)

// encoding/json accepts repeated keys, including differently cased aliases of
// a tagged field. A receipt with two answers cannot identify one observation.
func uniqueFields(d *json.Decoder) error {
	token, err := d.Token()
	if err != nil {
		return err
	}
	switch token {
	case json.Delim('{'):
		names := map[string]bool{}
		for d.More() {
			tok, err := d.Token()
			if err != nil {
				return err
			}
			key, ok := tok.(string)
			if !ok {
				return errors.New("invalid JSON field")
			}
			key = strings.ToLower(key)
			if names[key] {
				return errors.New("duplicate JSON field")
			}
			names[key] = true
			if err := uniqueFields(d); err != nil {
				return err
			}
		}
	case json.Delim('['):
		for d.More() {
			if err := uniqueFields(d); err != nil {
				return err
			}
		}
	default:
		return nil
	}
	_, err = d.Token()
	return err
}

func decodeStrict(path string, into any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !utf8.Valid(raw) {
		return fmt.Errorf("%s: invalid UTF-8", path)
	}
	doc := json.NewDecoder(bytes.NewReader(raw))
	doc.UseNumber()
	if err := uniqueFields(doc); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if _, err := doc.Token(); err != io.EOF {
		return fmt.Errorf("%s: trailing content", path)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func digest(value any) string {
	raw, err := json.Marshal(value)
	if err != nil {
		panic(err) // plain strings and numbers always encode
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// denominator names the version and the exact cases it counts.
func (r Register) denominator() string {
	version := r.Version
	r.Version, r.Frozen = "", ""
	r.Cases = slices.Clone(r.Cases)
	for i := range r.Cases {
		r.Cases[i].Check = nil
	}
	return version + " " + digest(r)
}

func (r Register) find(id string) (Case, bool) {
	i := slices.IndexFunc(r.Cases, func(c Case) bool { return c.ID == id })
	if i < 0 {
		return Case{}, false
	}
	return r.Cases[i], true
}

func loadRegister(path string) (Register, error) {
	var r Register
	if err := decodeStrict(path, &r); err != nil {
		return r, err
	}
	if problems := r.problems(); len(problems) > 0 {
		return r, fmt.Errorf("%s:\n  %s", path, strings.Join(problems, "\n  "))
	}
	return r, nil
}

// loadFrozen also requires that the cases are the ones that were frozen.
func loadFrozen(path string) (Register, error) {
	r, err := loadRegister(path)
	if err != nil {
		return r, err
	}
	if r.Frozen == "" {
		return r, errors.New("the register is not frozen: run `legion regression freeze` first")
	}
	if r.Frozen != r.denominator() {
		return r, fmt.Errorf("the cases changed after version %s was frozen: give the register a new version and freeze it", r.Version)
	}
	return r, nil
}

func (r Register) problems() []string {
	var out []string
	add := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	if r.Schema != 1 {
		add("schema is %d, want 1", r.Schema)
	}
	if strings.TrimSpace(r.Project) == "" || strings.TrimSpace(r.Version) == "" {
		add("project and version are required")
	}
	ids, causes := map[string]bool{}, map[string]string{}
	claim := func(id string) {
		if !idRE.MatchString(id) {
			add("invalid ID %q", id)
		} else if ids[strings.ToLower(id)] {
			add("%s: duplicate ID", id)
		}
		ids[strings.ToLower(id)] = true
	}
	for _, c := range r.Cases {
		claim(c.ID)
		for name, value := range map[string]string{"cause": c.Cause, "trigger": c.Trigger, "expected": c.Expected, "observed": c.Observed, "entry": c.Entry} {
			if strings.TrimSpace(value) == "" {
				add("%s: %s is required", c.ID, name)
			}
		}
		if _, ok := platforms[c.Platform]; !ok {
			add("%s: platform is any, windows, macos or linux", c.ID)
		}
		if !revisionRE.MatchString(c.Broken) || !revisionRE.MatchString(c.Fixed) || c.Broken == c.Fixed {
			add("%s: broken and fixed must be two different full commit IDs", c.ID)
		}
		if !slices.Contains(impacts, c.Impact) || c.Recurrence < 1 {
			add("%s: impact is high, medium or low, and recurrence at least 1", c.ID)
		}
		if len(c.Sources) == 0 {
			add("%s: name at least one source", c.ID)
		}
		key := c.Platform + "\x00" + strings.ToLower(strings.TrimSpace(c.Cause))
		if first := causes[key]; first != "" {
			add("%s: same cause and platform as %s", c.ID, first)
		} else {
			causes[key] = c.ID
		}
		if c.Check != nil {
			out = append(out, c.Check.problems(c.ID)...)
		}
	}
	for _, a := range slices.Concat(r.Excluded, r.Unknown) {
		claim(a.ID)
		if strings.TrimSpace(a.Reason) == "" {
			add("%s: a reason is required", a.ID)
		}
	}
	slices.Sort(out)
	return out
}

func (c Check) problems(id string) []string {
	var out []string
	if strings.TrimSpace(c.Failure) == "" || strings.TrimSpace(c.Passed) == "" {
		out = append(out, id+": the check needs exact failure and pass reason codes")
	}
	if c.Timeout < 0 || c.Timeout > 3600 {
		out = append(out, id+": timeout_seconds is 1 to 3600")
	}
	for _, f := range c.Files {
		if !filepath.IsLocal(filepath.FromSlash(f)) {
			out = append(out, fmt.Sprintf("%s: %q is not a path inside the repository", id, f))
		}
	}
	return out
}
