package regression

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Measurement is produced only by replay. Logs are diagnostic, never a verdict.
type Measurement struct {
	Case       string  `json:"case"`
	Test       string  `json:"test"`
	Member     string  `json:"member"`
	Definition string  `json:"definition"`
	Current    string  `json:"current"`
	Host       string  `json:"host"`
	Source     string  `json:"source"`
	Checked    string  `json:"checked"`
	Closure    string  `json:"closure"`
	Status     string  `json:"status"`
	Reason     string  `json:"reason_sha256"`
	Phases     []Phase `json:"phases"`
}

type Phase struct {
	Name       string  `json:"name"`
	Invocation string  `json:"invocation"`
	Tool       string  `json:"tool"`
	Output     string  `json:"output"`
	SHA256     string  `json:"sha256"`
	Seconds    float64 `json:"seconds"`
	Exit       int     `json:"exit"`
}

func hostID() string {
	hostname, err := os.Hostname()
	if err != nil || hostname == "" {
		return ""
	}
	return digest([]string{hostname, runtime.GOOS, runtime.GOARCH, runtime.Version()})
}

func fileDigest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("not a regular input")
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Snapshot actual bytes on this host, including overlays, dependency locks and
// setup output. External links cannot be attributed to the checked revision.
type inventory map[string]string

func measureFiles(root string) (inventory, error) {
	out := inventory{}
	canonical, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		var sum string
		if info.Mode()&os.ModeSymlink != 0 {
			target, e := filepath.EvalSymlinks(path)
			if e != nil {
				return e
			}
			local, e := filepath.Rel(canonical, target)
			if e != nil || !filepath.IsLocal(local) {
				return errors.New("input outside the measured tree")
			}
			sum = digest(filepath.ToSlash(local))
		} else if info.Mode().IsRegular() {
			sum, err = fileDigest(path)
			if err != nil {
				return err
			}
		} else {
			return errors.New("unsupported replay input")
		}
		out[filepath.ToSlash(rel)] = fmt.Sprintf("%o:%s", info.Mode(), sum)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, errors.New("empty replay tree")
	}
	return out, nil
}

func (before inventory) retained(after inventory) bool {
	for path, value := range before {
		if after[path] != value {
			return false
		}
	}
	return true
}

func resolveTool(name, root string) (string, string, error) {
	program := name
	if strings.ContainsAny(program, `/\`) && !filepath.IsAbs(program) {
		if !filepath.IsLocal(filepath.FromSlash(program)) {
			return "", "", errors.New("invalid command path")
		}
		program = filepath.Join(root, filepath.FromSlash(program))
	}
	program, err := exec.LookPath(program)
	if err != nil {
		return "", "", err
	}
	program, err = filepath.Abs(program)
	if err != nil {
		return "", "", err
	}
	sum, err := fileDigest(program)
	if err != nil {
		return "", "", err
	}
	identity := program
	if local, e := filepath.Rel(root, program); root != "" && e == nil && filepath.IsLocal(local) {
		identity = "{tree}/" + filepath.ToSlash(local)
	}
	return program, digest([]string{identity, sum}), nil
}

func commands(c Case) []struct {
	name string
	argv []string
} {
	return []struct {
		name string
		argv []string
	}{{"setup", c.Check.Setup}, {"check", c.Check.Command}, {"cleanup", c.Check.Cleanup}}
}

func checkPhases(dir string, c Case, member string, run Run) string {
	idx := 0
	for _, step := range commands(c) {
		if len(step.argv) == 0 {
			continue
		}
		if idx >= len(run.Measured.Phases) {
			return "missing phase"
		}
		phase := run.Measured.Phases[idx]
		idx++
		if phase.Name != step.name || phase.Invocation != digest(step.argv) || phase.Tool == "" || phase.Seconds < 0 {
			return "wrong phase or command"
		}
		if step.name == "check" {
			if phase.Exit != run.Exit || phase.Output != run.Evidence || phase.SHA256 != run.SHA256 {
				return "changed check observation"
			}
		} else if phase.Exit != 0 {
			return "setup or cleanup failed"
		}
		if phase.Output != phasePath(c.ID, member, phase.Name) {
			return "wrong evidence path"
		}
		if sum, err := fileDigest(filepath.Join(dir, filepath.FromSlash(phase.Output))); err != nil {
			return "the evidence is missing"
		} else if sum != phase.SHA256 {
			return "the evidence changed after the run"
		}
		cmd := step.argv[0]
		if filepath.IsAbs(cmd) || !strings.ContainsAny(cmd, `/\`) {
			if _, id, err := resolveTool(cmd, ""); err != nil || id != phase.Tool {
				return "the resolved tool changed after the run"
			}
		}
	}
	if idx != len(run.Measured.Phases) {
		return "unexpected phase"
	}
	return ""
}

func phasePath(id, member, phase string) string {
	if phase != "check" {
		member += "-" + phase
	}
	return "evidence/" + id + "-" + member + ".log"
}

func (r Run) fingerprint() string {
	r.Receipt = ""
	return digest(r)
}
