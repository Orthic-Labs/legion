package gatetools

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	// FrozenLock is the lock file recording the frozen content.
	FrozenLock = "frozen-paths.lock"
	// FrozenList is the frozen-path list.
	FrozenList = "frozen-paths.json"
	// FrozenAuth is the owner authorisation record.
	FrozenAuth = "frozen-authorisations.json"
)

var frozenKinds = []string{"history", "policy", "generated"}
var frozenAuthFields = []string{"paths", "by", "words", "where", "until"}

type frozenBad string

func (b frozenBad) Error() string { return string(b) }

func frozenLoad(root, name string) (map[string]any, error) {
	path := filepath.Join(root, name)
	if !isFile(path) {
		return nil, frozenBad(name + ": missing")
	}
	text, err := ReadText(path)
	if err != nil {
		return nil, frozenBad(fmt.Sprintf("%s: does not parse (%v)", name, err))
	}
	data, err := ParseJSON(text)
	if err != nil {
		return nil, frozenBad(fmt.Sprintf("%s: does not parse (%v)", name, err))
	}
	m, ok := data.(map[string]any)
	if !ok {
		return nil, frozenBad(name + ": not an object")
	}
	return m, nil
}

func frozenKindIn(kind any, kinds []string) bool {
	s, ok := kind.(string)
	if !ok {
		return false
	}
	for _, k := range kinds {
		if k == s {
			return true
		}
	}
	return false
}

func frozenValidate(root string) (rules []any, auths []any, errs []string, err error) {
	list, err := frozenLoad(root, FrozenList)
	if err != nil {
		return nil, nil, nil, err
	}
	rules, _ = list["frozen"].([]any)
	if len(rules) == 0 {
		return nil, nil, nil, frozenBad(FrozenList + ": no `frozen` list")
	}
	for n, r := range rules {
		m, isMap := r.(map[string]any)
		if !isMap || !Truthy(m["path"]) || !Truthy(m["why"]) || !frozenKindIn(m["kind"], frozenKinds) {
			errs = append(errs, fmt.Sprintf("%s: entry %d needs path, why and kind (%s)", FrozenList, n, strings.Join(frozenKinds, "|")))
		} else if ex, has := m["except"]; has {
			if _, isList := ex.([]any); !isList {
				errs = append(errs, fmt.Sprintf("%s: entry %d: except must be a list of globs", FrozenList, n))
			}
		}
	}
	authData, err := frozenLoad(root, FrozenAuth)
	if err != nil {
		return nil, nil, nil, err
	}
	var isList bool
	auths, isList = authData["authorisations"].([]any)
	if !isList {
		return nil, nil, nil, frozenBad(FrozenAuth + ": no `authorisations` list")
	}
	for n, a := range auths {
		m, _ := a.(map[string]any)
		var missing []string
		for _, k := range frozenAuthFields {
			if m == nil || !Truthy(m[k]) {
				missing = append(missing, k)
			}
		}
		if len(missing) > 0 {
			errs = append(errs, fmt.Sprintf("%s: authorisation %d lacks %s", FrozenAuth, n, strings.Join(missing, ", ")))
		} else if !IsStrList(m["paths"]) {
			errs = append(errs, fmt.Sprintf("%s: authorisation %d: paths must be a list of globs", FrozenAuth, n))
		}
	}
	return rules, auths, errs, nil
}

func frozenIndexBlobs(root string) (map[string]string, error) {
	out, err := Git(root, "ls-files", "-s", "-z")
	if err != nil {
		return nil, err
	}
	blobs := map[string]string{}
	for _, rec := range SplitNUL(out) {
		tab := strings.Index(rec, "\t")
		if tab < 0 {
			continue
		}
		meta := strings.Fields(rec[:tab])
		if len(meta) < 2 {
			continue
		}
		blobs[rec[tab+1:]] = meta[1]
	}
	return blobs, nil
}

// FrozenRuleCovers is checks.frozen_rule_covers: the `path` glob matches and no
// `except` glob does.
func FrozenRuleCovers(rule any, rel string) bool {
	m, ok := rule.(map[string]any)
	if !ok {
		return false
	}
	path, ok := m["path"].(string)
	if !ok || !GlobMatch(rel, path) {
		return false
	}
	if ex, ok := m["except"].([]any); ok {
		for _, g := range ex {
			if gs, ok := g.(string); ok && GlobMatch(rel, gs) {
				return false
			}
		}
	}
	return true
}

func frozenContentPaths(rules []any, blobs map[string]string) map[string]string {
	want := map[string]string{}
	for path, blob := range blobs {
		if path == FrozenLock {
			continue
		}
		for _, r := range rules {
			m, ok := r.(map[string]any)
			if ok && frozenKindIn(m["kind"], []string{"history", "policy"}) && FrozenRuleCovers(r, path) {
				want[path] = blob
				break
			}
		}
	}
	return want
}

type frozenLockLine struct{ blob, where string }

func frozenReadLock(root string) (map[string]frozenLockLine, error) {
	lines := map[string]frozenLockLine{}
	path := filepath.Join(root, FrozenLock)
	if !isFile(path) {
		return lines, nil
	}
	text, err := ReadText(path)
	if err != nil {
		return nil, err
	}
	for _, raw := range strings.Split(text, "\n") {
		if raw == "" || strings.HasPrefix(raw, "#") {
			continue
		}
		parts := strings.Split(raw, "\t")
		if len(parts) < 2 {
			return nil, fmt.Errorf("%s: malformed line %q", FrozenLock, raw)
		}
		where := ""
		if len(parts) > 2 {
			where = parts[2]
		}
		lines[parts[1]] = frozenLockLine{blob: parts[0], where: where}
	}
	return lines, nil
}

func frozenDifferences(want map[string]string, lock map[string]frozenLockLine) (changed, added, removed []string) {
	for p, blob := range want {
		if l, ok := lock[p]; !ok {
			added = append(added, p)
		} else if l.blob != blob {
			changed = append(changed, p)
		}
	}
	for p := range lock {
		if _, ok := want[p]; !ok {
			removed = append(removed, p)
		}
	}
	sort.Strings(changed)
	sort.Strings(added)
	sort.Strings(removed)
	return changed, added, removed
}

// FrozenAuthorisation is checks.frozen_authorisation: an authorisation that
// covers rel on the day given (today in UTC when empty), or nil.
func FrozenAuthorisation(rel, root, today string) map[string]any {
	data, err := frozenLoad(root, FrozenAuth)
	if err != nil || len(data) == 0 {
		return nil
	}
	if today == "" {
		today = time.Now().UTC().Format("2006-01-02")
	}
	auths, _ := data["authorisations"].([]any)
	for _, a := range auths {
		m, ok := a.(map[string]any)
		if !ok {
			continue
		}
		complete := true
		for _, k := range frozenAuthFields {
			if !Truthy(m[k]) {
				complete = false
			}
		}
		if !complete {
			continue
		}
		paths, isList := m["paths"].([]any)
		if !isList || PyStr(m["until"]) < today {
			continue
		}
		for _, p := range paths {
			if ps, ok := p.(string); ok && GlobMatch(rel, ps) {
				return m
			}
		}
	}
	return nil
}

func frozenCheck(root string, out, errOut io.Writer) int {
	rules, auths, errs, err := frozenValidate(root)
	if err != nil {
		fmt.Fprintf(errOut, "frozen-paths: %v\n", err)
		return 1
	}
	if !isFile(filepath.Join(root, FrozenLock)) {
		fmt.Fprintf(errOut, "frozen-paths: %s: missing; run: legion-dev frozen-paths record\n", FrozenLock)
		return 1
	}
	blobs, err := frozenIndexBlobs(root)
	if err != nil {
		fmt.Fprintf(errOut, "frozen-paths: %v\n", err)
		return 1
	}
	want := frozenContentPaths(rules, blobs)
	lock, err := frozenReadLock(root)
	if err != nil {
		fmt.Fprintf(errOut, "frozen-paths: %v\n", err)
		return 1
	}
	changed, added, removed := frozenDifferences(want, lock)
	for _, group := range []struct {
		label string
		paths []string
	}{
		{"changed", changed},
		{"not recorded (added, or renamed in)", added},
		{"recorded but not tracked (deleted, or renamed away)", removed},
	} {
		for _, p := range group.paths {
			errs = append(errs, fmt.Sprintf("%s %s. Restore it, or record the owner's authorisation in %s and run `legion-dev frozen-paths record`", p, group.label, FrozenAuth))
		}
	}
	wheres := map[string]map[string]any{}
	for _, a := range auths {
		if m, ok := a.(map[string]any); ok {
			if w, has := m["where"]; has {
				wheres[PyStr(w)] = m
			} else {
				wheres["None"] = m
			}
		}
	}
	lockPaths := make([]string, 0, len(lock))
	for p := range lock {
		lockPaths = append(lockPaths, p)
	}
	sort.Strings(lockPaths)
	for _, p := range lockPaths {
		where := lock[p].where
		if where == "" {
			continue
		}
		covered := false
		if a, ok := wheres[where]; ok {
			if paths, ok := a["paths"].([]any); ok {
				for _, g := range paths {
					if gs, ok := g.(string); ok && GlobMatch(p, gs) {
						covered = true
					}
				}
			}
		}
		if !covered {
			errs = append(errs, fmt.Sprintf("%s: %s cites the authorisation %s, which is not in %s or does not cover it", FrozenLock, p, where, FrozenAuth))
		}
	}
	for _, e := range errs {
		fmt.Fprintf(errOut, "frozen-paths: %s\n", e)
	}
	if len(errs) > 0 {
		fmt.Fprintln(errOut, "frozen-paths: FAILED")
		return 1
	}
	fmt.Fprintf(out, "frozen-paths: %d frozen files hold their recorded content; %d authorisation(s) on record\n", len(want), len(auths))
	return 0
}

func frozenRecord(root string, out, errOut io.Writer) int {
	rules, _, errs, err := frozenValidate(root)
	if err != nil {
		fmt.Fprintf(errOut, "frozen-paths: %v\n", err)
		return 1
	}
	if len(errs) > 0 {
		for _, e := range errs {
			fmt.Fprintf(errOut, "frozen-paths: %s\n", e)
		}
		return 1
	}
	blobs, err := frozenIndexBlobs(root)
	if err != nil {
		fmt.Fprintf(errOut, "frozen-paths: %v\n", err)
		return 1
	}
	want := frozenContentPaths(rules, blobs)
	lock, err := frozenReadLock(root)
	if err != nil {
		fmt.Fprintf(errOut, "frozen-paths: %v\n", err)
		return 1
	}
	first := !isFile(filepath.Join(root, FrozenLock))
	changed, added, removed := frozenDifferences(want, lock)
	cited := map[string]string{}
	var refused []string
	if !first {
		all := append(append(append([]string{}, changed...), added...), removed...)
		for _, p := range all {
			auth := FrozenAuthorisation(p, root, "")
			if auth == nil {
				refused = append(refused, p)
			} else {
				cited[p] = PyStr(auth["where"])
			}
		}
	}
	if len(refused) > 0 {
		for _, p := range refused {
			fmt.Fprintf(errOut, "frozen-paths: refused: %s changed with no current authorisation in %s\n", p, FrozenAuth)
		}
		return 1
	}
	lines := []string{
		"# The recorded content of every frozen history and policy file (orthic V5 A09): git blob id, path,",
		"# and the authorisation it was last changed under. Written only by `legion-dev frozen-paths record`.",
	}
	paths := make([]string, 0, len(want))
	for p := range want {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		where, ok := cited[p]
		if !ok {
			where = lock[p].where
		}
		fields := []string{want[p], p}
		if where != "" {
			fields = append(fields, where)
		}
		lines = append(lines, strings.Join(fields, "\t"))
	}
	if err := os.WriteFile(filepath.Join(root, FrozenLock), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		fmt.Fprintf(errOut, "frozen-paths: %v\n", err)
		return 1
	}
	suffix := ""
	if !first {
		suffix = fmt.Sprintf("; %d changed under an authorisation", len(cited))
	}
	fmt.Fprintf(out, "frozen-paths: recorded %d files%s\n", len(want), suffix)
	return 0
}

// FrozenPaths is `legion-dev frozen-paths <check|record> [--root DIR]`, the port
// of scripts/frozen/frozen_paths.py.
func FrozenPaths(repo string, args []string, out, errOut io.Writer) int {
	root := repo
	if len(args) >= 3 && args[1] == "--root" {
		abs, err := filepath.Abs(args[2])
		if err != nil {
			abs = args[2]
		}
		root = abs
	}
	if len(args) >= 1 && args[0] == "check" {
		return frozenCheck(root, out, errOut)
	}
	if len(args) >= 1 && args[0] == "record" {
		return frozenRecord(root, out, errOut)
	}
	fmt.Fprintln(errOut, "usage: legion-dev frozen-paths <check|record> [--root DIR]")
	return 2
}
