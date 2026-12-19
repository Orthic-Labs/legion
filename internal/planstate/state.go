package planstate

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

const (
	KeySlices = "plan_slices"

	Proven  = "proven"
	Ready   = "ready"
	Waiting = "waiting"

	walkLimit = 5000
)

var ConfigInputs = []string{
	"go.mod", "go.sum", "Cargo.toml", "Cargo.lock", "rust-toolchain", "rust-toolchain.toml",
	"package.json", "package-lock.json", "pnpm-lock.yaml",
}

type Proof struct {
	Result     string
	CommandSHA string
	InputsSHA  string
	Stale      bool
}

type Proofs map[string]Proof

type SliceState struct {
	ID       string   `json:"id"`
	State    string   `json:"state"`
	Reason   string   `json:"reason"`
	Missing  []string `json:"missing,omitempty"`
	Deferred []string `json:"deferred,omitempty"`
}

func LoadDoc(raw string) (Doc, bool) {
	var doc Doc
	if strings.TrimSpace(raw) == "" || json.Unmarshal([]byte(raw), &doc) != nil || doc.Schema != 1 || len(doc.Slices) == 0 {
		return Doc{}, false
	}
	return doc, true
}

func CommandSHA(s Slice) string {
	text := strings.TrimSpace(s.Verify)
	if s.Manual {
		text = "manual"
	}
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func (d Doc) Slice(id string) (Slice, bool) {
	for _, s := range d.Slices {
		if s.ID == id {
			return s, true
		}
	}
	return Slice{}, false
}

func repoFiles(proj string) ([]string, bool) {
	raw, err := exec.Command("git", "-C", proj, "ls-files", "-co", "--exclude-standard", "-z").Output()
	if err != nil {
		return nil, false
	}
	return strings.Split(strings.TrimRight(string(raw), "\x00"), "\x00"), true
}

func listedFiles(listing, patterns []string) []string {
	seen := map[string]bool{}
	for _, pattern := range patterns {
		if pat, dir := splitDirPattern(pattern); !dir && !strings.ContainsAny(pat, "*?[") && pat != "" {
			seen[pat] = true
		}
	}
	for _, rel := range listing {
		if rel == "" || seen[rel] {
			continue
		}
		for _, pattern := range patterns {
			if PathCovers(pattern, rel) {
				seen[rel] = true
				break
			}
		}
	}
	out := make([]string, 0, len(seen))
	for rel := range seen {
		out = append(out, rel)
	}
	sort.Strings(out)
	return out
}

func statMark(proj, rel string) string {
	info, err := os.Stat(filepath.Join(proj, filepath.FromSlash(rel)))
	if err != nil {
		return "absent"
	}
	return fmt.Sprintf("stat:%d:%d", info.Size(), info.ModTime().UnixNano())
}

func patternFiles(proj string, patterns []string) []string {
	seen := map[string]bool{}
	add := func(rel string) {
		rel = filepath.ToSlash(rel)
		if rel != "" && !strings.HasPrefix(rel, ".git/") && rel != ".git" {
			seen[rel] = true
		}
	}
	for _, pattern := range patterns {
		pat, dir := splitDirPattern(pattern)
		full := filepath.Join(proj, filepath.FromSlash(pat))
		var roots []string
		if strings.ContainsAny(pat, "*?[") {
			roots, _ = filepath.Glob(full)
		} else {
			roots = []string{full}
		}
		for _, root := range roots {
			info, err := os.Stat(root)
			if err != nil {
				if rel, rerr := filepath.Rel(proj, root); rerr == nil {
					add(rel)
				}
				continue
			}
			if !info.IsDir() {
				if rel, rerr := filepath.Rel(proj, root); rerr == nil && !dir {
					add(rel)
				}
				continue
			}
			count := 0
			_ = filepath.WalkDir(root, func(p string, entry fs.DirEntry, werr error) error {
				if werr != nil {
					return nil
				}
				if entry.IsDir() {
					if entry.Name() == ".git" {
						return filepath.SkipDir
					}
					return nil
				}
				if count++; count > walkLimit {
					return filepath.SkipAll
				}
				if rel, rerr := filepath.Rel(proj, p); rerr == nil {
					add(rel)
				}
				return nil
			})
		}
	}
	out := make([]string, 0, len(seen))
	for rel := range seen {
		out = append(out, rel)
	}
	sort.Strings(out)
	return out
}

func contentMark(proj, rel string) string {
	raw, err := os.ReadFile(filepath.Join(proj, filepath.FromSlash(rel)))
	if err != nil {
		return "absent"
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func Inputs(proj string, doc Doc) func(Slice) string {
	memo := map[string]string{}
	visiting := map[string]bool{}
	config := sha256.New()
	for _, rel := range ConfigInputs {
		fmt.Fprintf(config, "%s\x00%s\n", rel, contentMark(proj, rel))
	}
	configSum := hex.EncodeToString(config.Sum(nil))
	listing, listed := repoFiles(proj)
	var eval func(s Slice) string
	eval = func(s Slice) string {
		if got, ok := memo[s.ID]; ok {
			return got
		}
		if visiting[s.ID] {
			return "cycle"
		}
		visiting[s.ID] = true
		h := sha256.New()
		fmt.Fprintf(h, "config\x00%s\n", configSum)
		patterns := append(append([]string{}, s.Files...), s.Needs...)
		files := patternFiles(proj, patterns)
		if listed {
			files = listedFiles(listing, patterns)
		}
		for i, rel := range files {
			mark := statMark(proj, rel)
			if i < walkLimit {
				mark = contentMark(proj, rel)
			}
			fmt.Fprintf(h, "file\x00%s\x00%s\n", rel, mark)
		}
		deps := append([]string{}, s.Depends...)
		sort.Strings(deps)
		for _, id := range deps {
			if dep, ok := doc.Slice(id); ok {
				fmt.Fprintf(h, "dep\x00%s\x00%s\x00%s\n", id, CommandSHA(dep), eval(dep))
			}
		}
		visiting[s.ID] = false
		memo[s.ID] = hex.EncodeToString(h.Sum(nil))
		return memo[s.ID]
	}
	return eval
}

func Derive(doc Doc, proofs Proofs, heavy func(string) bool, inputs func(Slice) string) []SliceState {
	byID := map[string]Slice{}
	for _, s := range doc.Slices {
		byID[s.ID] = s
	}
	memo := map[string]SliceState{}
	visiting := map[string]bool{}
	var eval func(id string) SliceState
	eval = func(id string) SliceState {
		if st, ok := memo[id]; ok {
			return st
		}
		s, ok := byID[id]
		if !ok || visiting[id] {
			return SliceState{ID: id, State: Waiting, Reason: "unknown slice"}
		}
		visiting[id] = true
		st := SliceState{ID: id}
		for _, dep := range s.Depends {
			ds := eval(dep)
			if ds.State == Proven {
				continue
			}
			d := byID[dep]
			if heavy != nil && !d.Manual && heavy(d.Verify) && ds.State == Ready {
				st.Deferred = append(st.Deferred, dep)
				continue
			}
			st.Missing = append(st.Missing, dep)
		}
		visiting[id] = false
		got, have := proofs[id]
		same := have && got.CommandSHA == CommandSHA(s)
		fresh := same && !got.Stale && (inputs == nil || got.InputsSHA == inputs(s))
		switch {
		case fresh && got.Result == "pass" && len(st.Missing) == 0:
			st.State, st.Reason = Proven, "its verify entry passed for the current content of its files"
			if len(st.Deferred) > 0 {
				st.Reason += "; " + strings.Join(st.Deferred, ", ") + " is proven at the compile boundary"
			}
		case len(st.Missing) > 0:
			st.State, st.Reason = Waiting, "waits for "+strings.Join(st.Missing, ", ")
		default:
			st.State = Ready
			switch {
			case len(st.Deferred) > 0:
				st.Reason = strings.Join(st.Deferred, ", ") + " is proven at the shared compile boundary"
			case have && got.Result == "pass" && !fresh:
				st.Reason = "its files, its inputs or its verify command changed since its pass"
			case have && got.Result == "pass":
				st.Reason = "a prerequisite was verified again after its pass"
			case fresh:
				st.Reason = "its last verify run was " + got.Result
			default:
				st.Reason = "not verified yet"
			}
		}
		memo[id] = st
		return st
	}
	out := make([]SliceState, 0, len(doc.Slices))
	for _, s := range doc.Slices {
		out = append(out, eval(s.ID))
	}
	return out
}

func ByID(states []SliceState) map[string]SliceState {
	out := map[string]SliceState{}
	for _, st := range states {
		out[st.ID] = st
	}
	return out
}

func IDs(states []SliceState, state string) []string {
	var out []string
	for _, st := range states {
		if st.State == state {
			out = append(out, st.ID)
		}
	}
	return out
}

func covers(patterns []string, rel string) bool {
	for _, pattern := range patterns {
		if PathCovers(pattern, rel) {
			return true
		}
	}
	return false
}

func OwnersOf(doc Doc, rel string) []string {
	rel = filepath.ToSlash(rel)
	var out []string
	for _, s := range doc.Slices {
		if covers(s.Files, rel) {
			out = append(out, s.ID)
		}
	}
	return out
}

func Affected(doc Doc, rels []string) []string {
	hit := map[string]bool{}
	for _, rel := range rels {
		rel = filepath.ToSlash(rel)
		for _, name := range ConfigInputs {
			if rel == name {
				for _, s := range doc.Slices {
					hit[s.ID] = true
				}
			}
		}
		for _, s := range doc.Slices {
			if covers(s.Files, rel) || covers(s.Needs, rel) {
				hit[s.ID] = true
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for _, s := range doc.Slices {
			if hit[s.ID] {
				continue
			}
			for _, dep := range s.Depends {
				if hit[dep] {
					hit[s.ID], changed = true, true
					break
				}
			}
		}
	}
	var out []string
	for _, s := range doc.Slices {
		if hit[s.ID] {
			out = append(out, s.ID)
		}
	}
	return out
}

func WaitingOnly(doc Doc, states []SliceState, rel string) (owners []string, blocked bool) {
	owners = OwnersOf(doc, rel)
	if len(owners) == 0 {
		return nil, false
	}
	byID := ByID(states)
	for _, id := range owners {
		if byID[id].State != Waiting {
			return owners, false
		}
	}
	return owners, true
}

func EditBlock(doc Doc, states []SliceState, rel string) string {
	owners, blocked := WaitingOnly(doc, states, rel)
	if !blocked {
		return ""
	}
	byID := ByID(states)
	seen := map[string]bool{}
	var waits []string
	for _, id := range owners {
		for _, dep := range byID[id].Missing {
			if seen[dep] {
				continue
			}
			seen[dep] = true
			d, _ := doc.Slice(dep)
			how := "legion verify --slice " + dep
			if d.Manual {
				how += " --confirm, by the owner"
			} else {
				how += ", which runs `" + d.Verify + "`"
			}
			waits = append(waits, fmt.Sprintf("%s (%s; %s)", dep, byID[dep].State, how))
		}
	}
	text := fmt.Sprintf("`%s` belongs to slice %s of the active plan, which waits for a prerequisite with no current pass: %s.",
		rel, strings.Join(owners, ", "), strings.Join(waits, "; "))
	if ready := IDs(states, Ready); len(ready) > 0 {
		text += " Ready now: " + strings.Join(ready, ", ") + "."
	}
	return text
}

func Group(doc Doc, states []SliceState, id string) (members []string, outside []string) {
	target, ok := doc.Slice(id)
	if !ok {
		return nil, nil
	}
	byID := ByID(states)
	seen := map[string]bool{}
	var walk func(s Slice)
	walk = func(s Slice) {
		for _, depID := range s.Depends {
			dep, ok := doc.Slice(depID)
			if !ok || seen[depID] || byID[depID].State == Proven {
				continue
			}
			seen[depID] = true
			walk(dep)
			if !dep.Manual && !target.Manual && CommandSHA(dep) == CommandSHA(target) {
				members = append(members, depID)
			} else {
				outside = append(outside, depID)
			}
		}
	}
	walk(target)
	return members, outside
}

func Summary(states []SliceState) string {
	var parts []string
	for _, name := range []string{Ready, Waiting, Proven} {
		if ids := IDs(states, name); len(ids) > 0 {
			parts = append(parts, name+": "+strings.Join(ids, ", "))
		}
	}
	return strings.Join(parts, "; ")
}
