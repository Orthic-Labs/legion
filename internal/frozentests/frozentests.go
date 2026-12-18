// Package frozentests records the SHA-256 of a task's declared frozen test
// files before a wave of parallel work and compares them after it.
//
// DIGESTS DETECT FINAL DRIFT ONLY. They report that a frozen test file is not
// what it was; they do not stop anyone editing it. This package is not a
// substitute for preventing the edit and relaxes nothing: frozen-paths.json,
// the edit guard and the shell gate stay in force and keep refusing edits to
// frozen paths. Keep every such prevention until an equivalent is proven.
//
// Each declared path is reported as one of
//
//	unchanged  the same file with the same bytes
//	changed    still a regular file, different bytes
//	missing    the path (or a directory above it) no longer exists
//	replaced   the path now is a different kind of thing (a regular file
//	           became a symlink, a directory or another type, a directory above
//	           it became a symlink, or a symlink now points elsewhere)
//
// Files added under a watched directory are listed and ALLOWED: a new test is
// not a failure. A frozen file that drifted and that the task's declared owner
// said may change, or that a party disputes, yields NEEDS_RULING: neither an
// automatic pass nor an automatic fail. A regular file replaced by another
// regular file with identical bytes is indistinguishable from unchanged and is
// reported as unchanged: identity here is the kind of file plus its bytes (or a
// symlink's target), not an inode.
package frozentests

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Per-path statuses.
const (
	StatusUnchanged = "unchanged"
	StatusChanged   = "changed"
	StatusMissing   = "missing"
	StatusReplaced  = "replaced"
)

// Verdicts. NeedsRuling is never converted to a pass or a fail by this package.
const (
	VerdictPass        = "PASS"
	VerdictFail        = "FAIL"
	VerdictNeedsRuling = "NEEDS_RULING"
)

// Notice is printed with every report and stored in every manifest.
const Notice = "digests detect final drift only; they do not prevent an edit and do not replace frozen-paths.json or the edit guard, which stay in force"

const manifestVersion = 1

// Kinds of entry a manifest records.
const (
	kindFile    = "file"
	kindSymlink = "symlink"
)

// Kinds observed on disk at check time.
const (
	obsMissing = "missing"
	obsFile    = "file"
	obsSymlink = "symlink"
	obsDir     = "dir"
	obsOther   = "other"
	obsBlocked = "blocked"
)

// Entry is one frozen file: a regular file with its digest, or a symlink with
// its target (a symlink is recorded as the link, never followed).
type Entry struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	SHA256 string `json:"sha256,omitempty"`
	Target string `json:"target,omitempty"`
}

// Manifest is the record taken before a wave.
type Manifest struct {
	V         int      `json:"v"`
	Task      string   `json:"task"`
	Owner     string   `json:"owner,omitempty"`
	MayChange []string `json:"may_change,omitempty"`
	Watch     []string `json:"watch,omitempty"`
	Entries   []Entry  `json:"entries"`
	Notice    string   `json:"notice"`
}

// PathResult is the comparison of one frozen path.
type PathResult struct {
	Path        string
	Status      string
	Detail      string
	NeedsRuling bool
}

// Report is the comparison of a manifest with the tree after the wave.
type Report struct {
	Task    string
	Results []PathResult
	// Added lists files that appeared under a watched directory. They are
	// allowed and never affect the verdict.
	Added   []string
	Verdict string
	// Ruling lists the drifted paths that need a ruling.
	Ruling []string
	Notice string
}

type observed struct {
	kind   string
	sha    string
	target string
}

// cleanRel validates a repository-relative path and returns it slash-separated.
func cleanRel(p string) (string, error) {
	s := filepath.ToSlash(strings.TrimSpace(p))
	if s == "" {
		return "", errors.New("empty path")
	}
	if path.IsAbs(s) || filepath.VolumeName(p) != "" {
		return "", fmt.Errorf("%s: path must be relative to the repository", p)
	}
	c := path.Clean(s)
	if c == "." || c == ".." || strings.HasPrefix(c, "../") {
		return "", fmt.Errorf("%s: path must stay inside the repository", p)
	}
	return c, nil
}

// observe reports what rel is on disk without following any symlink. Every
// directory above rel must be a real directory; a symlink or file in that
// position reports obsBlocked.
func observe(root, rel string) (observed, error) {
	parts := strings.Split(rel, "/")
	cur := root
	for i, part := range parts {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return observed{kind: obsMissing}, nil
			}
			return observed{}, err
		}
		last := i == len(parts)-1
		if !last {
			if !info.IsDir() {
				return observed{kind: obsBlocked, target: strings.Join(parts[:i+1], "/")}, nil
			}
			continue
		}
		mode := info.Mode()
		switch {
		case mode&fs.ModeSymlink != 0:
			target, err := os.Readlink(cur)
			if err != nil {
				return observed{}, err
			}
			return observed{kind: obsSymlink, target: target}, nil
		case mode.IsDir():
			return observed{kind: obsDir}, nil
		case mode.IsRegular():
			sum, err := hashFile(cur)
			if err != nil {
				return observed{}, err
			}
			return observed{kind: obsFile, sha: sum}, nil
		default:
			return observed{kind: obsOther}, nil
		}
	}
	return observed{kind: obsMissing}, nil
}

func hashFile(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// listFiles returns the slash-relative paths of every non-directory under dir
// (a repository-relative real directory), without following symlinks.
func listFiles(root, dir string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(filepath.Join(root, filepath.FromSlash(dir)), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	sort.Strings(out)
	return out, err
}

// Record takes the manifest for a task before a wave. paths are files or
// directories (a directory stands for every file under it, and is also
// watched for added files). mayChange are the paths the task's declared owner
// says may change; a path in it that drifts needs a ruling. watch are extra
// directories scanned for added files.
func Record(root, task, owner string, paths, mayChange, watch []string) (Manifest, error) {
	if strings.TrimSpace(task) == "" {
		return Manifest{}, errors.New("a task is required")
	}
	if len(paths) == 0 {
		return Manifest{}, errors.New("no frozen test paths declared")
	}
	m := Manifest{V: manifestVersion, Task: task, Owner: owner, Notice: Notice}
	seen := map[string]bool{}
	watched := map[string]bool{}
	add := func(e Entry) {
		if !seen[e.Path] {
			seen[e.Path] = true
			m.Entries = append(m.Entries, e)
		}
	}
	for _, raw := range paths {
		rel, err := cleanRel(raw)
		if err != nil {
			return Manifest{}, err
		}
		obs, err := observe(root, rel)
		if err != nil {
			return Manifest{}, fmt.Errorf("%s: %w", rel, err)
		}
		switch obs.kind {
		case obsMissing:
			return Manifest{}, fmt.Errorf("%s: declared frozen path does not exist", rel)
		case obsBlocked:
			return Manifest{}, fmt.Errorf("%s: %s above it is not a real directory", rel, obs.target)
		case obsOther:
			return Manifest{}, fmt.Errorf("%s: not a regular file, directory or symlink", rel)
		case obsFile:
			add(Entry{Path: rel, Kind: kindFile, SHA256: obs.sha})
		case obsSymlink:
			add(Entry{Path: rel, Kind: kindSymlink, Target: obs.target})
		case obsDir:
			watched[rel] = true
			files, err := listFiles(root, rel)
			if err != nil {
				return Manifest{}, fmt.Errorf("%s: %w", rel, err)
			}
			for _, f := range files {
				fo, err := observe(root, f)
				if err != nil {
					return Manifest{}, fmt.Errorf("%s: %w", f, err)
				}
				switch fo.kind {
				case obsFile:
					add(Entry{Path: f, Kind: kindFile, SHA256: fo.sha})
				case obsSymlink:
					add(Entry{Path: f, Kind: kindSymlink, Target: fo.target})
				default:
					return Manifest{}, fmt.Errorf("%s: not a regular file or symlink", f)
				}
			}
		}
	}
	if len(m.Entries) == 0 {
		return Manifest{}, errors.New("the declared frozen paths hold no files")
	}
	for _, raw := range watch {
		rel, err := cleanRel(raw)
		if err != nil {
			return Manifest{}, err
		}
		watched[rel] = true
	}
	for _, raw := range mayChange {
		rel, err := cleanRel(raw)
		if err != nil {
			return Manifest{}, err
		}
		m.MayChange = append(m.MayChange, rel)
	}
	for w := range watched {
		m.Watch = append(m.Watch, w)
	}
	sort.Strings(m.Watch)
	sort.Strings(m.MayChange)
	sort.Slice(m.Entries, func(i, j int) bool { return m.Entries[i].Path < m.Entries[j].Path })
	return m, nil
}

// covers reports whether set names p exactly or as a directory above it.
func covers(set []string, p string) bool {
	for _, s := range set {
		if p == s || strings.HasPrefix(p, s+"/") {
			return true
		}
	}
	return false
}

// Check compares the manifest with the tree under root. disputed are paths a
// party contests. It reads the tree only and never changes it.
func Check(root string, m Manifest, disputed []string) (Report, error) {
	if m.V != manifestVersion {
		return Report{}, fmt.Errorf("unsupported manifest version %d", m.V)
	}
	if len(m.Entries) == 0 {
		return Report{}, errors.New("the manifest records no files")
	}
	var dis []string
	for _, raw := range disputed {
		rel, err := cleanRel(raw)
		if err != nil {
			return Report{}, err
		}
		dis = append(dis, rel)
	}
	var may []string
	for _, raw := range m.MayChange {
		rel, err := cleanRel(raw)
		if err != nil {
			return Report{}, fmt.Errorf("manifest may_change: %w", err)
		}
		may = append(may, rel)
	}
	rep := Report{Task: m.Task, Notice: Notice}
	known := map[string]bool{}
	undisputedDrift := false
	for _, e := range m.Entries {
		rel, err := cleanRel(e.Path)
		if err != nil {
			return Report{}, fmt.Errorf("manifest entry: %w", err)
		}
		if e.Kind != kindFile && e.Kind != kindSymlink {
			return Report{}, fmt.Errorf("%s: unknown entry kind %q", rel, e.Kind)
		}
		known[rel] = true
		obs, err := observe(root, rel)
		if err != nil {
			return Report{}, fmt.Errorf("%s: %w", rel, err)
		}
		res := PathResult{Path: rel, Status: StatusUnchanged}
		switch {
		case obs.kind == obsMissing:
			res.Status, res.Detail = StatusMissing, "the path no longer exists"
		case e.Kind == kindFile && obs.kind == obsFile:
			if obs.sha != e.SHA256 {
				res.Status, res.Detail = StatusChanged, "sha256 "+short(e.SHA256)+" -> "+short(obs.sha)
			}
		case e.Kind == kindSymlink && obs.kind == obsSymlink:
			if obs.target != e.Target {
				res.Status, res.Detail = StatusReplaced, "symlink target "+e.Target+" -> "+obs.target
			}
		case obs.kind == obsBlocked:
			res.Status, res.Detail = StatusReplaced, obs.target+" above it is no longer a real directory"
		default:
			res.Status, res.Detail = StatusReplaced, "was a "+e.Kind+", now a "+obs.kind
		}
		if res.Status != StatusUnchanged {
			if covers(may, rel) || covers(dis, rel) {
				res.NeedsRuling = true
				rep.Ruling = append(rep.Ruling, rel)
			} else {
				undisputedDrift = true
			}
		}
		rep.Results = append(rep.Results, res)
	}
	for _, w := range m.Watch {
		dir, err := cleanRel(w)
		if err != nil {
			return Report{}, fmt.Errorf("manifest watch: %w", err)
		}
		obs, err := observe(root, dir)
		if err != nil {
			return Report{}, fmt.Errorf("%s: %w", dir, err)
		}
		if obs.kind != obsDir {
			continue
		}
		files, err := listFiles(root, dir)
		if err != nil {
			return Report{}, fmt.Errorf("%s: %w", dir, err)
		}
		for _, f := range files {
			if !known[f] {
				known[f] = true
				rep.Added = append(rep.Added, f)
			}
		}
	}
	sort.Slice(rep.Results, func(i, j int) bool { return rep.Results[i].Path < rep.Results[j].Path })
	sort.Strings(rep.Added)
	sort.Strings(rep.Ruling)
	switch {
	case undisputedDrift:
		rep.Verdict = VerdictFail
	case len(rep.Ruling) > 0:
		rep.Verdict = VerdictNeedsRuling
	default:
		rep.Verdict = VerdictPass
	}
	return rep, nil
}

func short(sum string) string {
	if len(sum) > 12 {
		return sum[:12]
	}
	return sum
}

// Write renders the report.
func (r Report) Write(w io.Writer) {
	fmt.Fprintf(w, "frozen-tests: task %s\n", r.Task)
	for _, res := range r.Results {
		line := fmt.Sprintf("%s: %s", res.Path, res.Status)
		if res.Detail != "" {
			line += " (" + res.Detail + ")"
		}
		if res.NeedsRuling {
			line += " [needs ruling]"
		}
		fmt.Fprintln(w, line)
	}
	for _, a := range r.Added {
		fmt.Fprintf(w, "%s: added (allowed)\n", a)
	}
	if len(r.Ruling) > 0 {
		fmt.Fprintf(w, "needs ruling: %s\n", strings.Join(r.Ruling, ", "))
	}
	fmt.Fprintf(w, "verdict: %s\n", r.Verdict)
	fmt.Fprintf(w, "note: %s\n", r.Notice)
}

// ExitCode is 0 for PASS, 1 for FAIL and 3 for NEEDS_RULING.
func (r Report) ExitCode() int {
	switch r.Verdict {
	case VerdictPass:
		return 0
	case VerdictNeedsRuling:
		return 3
	default:
		return 1
	}
}

// Save writes the manifest to p. It refuses to overwrite an existing file: a
// second record after the wave would silently reset the baseline.
func Save(p string, m Manifest) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(data, '\n')); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// Load reads a manifest written by Save.
func Load(p string) (Manifest, error) {
	data, err := os.ReadFile(p)
	if err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("%s: does not parse (%w)", p, err)
	}
	return m, nil
}
