// Package seam ports core/lib/seam.py: the affected-paths query that tells the
// gate and the ladder which packages, tests and inputs a change reaches. The
// blueprint provider is used when configured and available. The manifest
// provider is the fallback, and neither provider fails the caller: a failure
// is an "unavailable" result with a reason of at most 200 characters.
package seam

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Orthic-Labs/legion/internal/repoctx"
)

const (
	defaultTimeoutMS = 2000
	minTimeoutMS     = 100
	maxReasonChars   = 200
	gitListTimeout   = 30 * time.Second
	filesCacheMax    = 8
)

// ConfigSource reads configuration by dotted key, such as "seam.provider". Get
// reports false when the key is absent. The loader belongs to the state lane;
// a nil source means every setting takes its default.
type ConfigSource interface {
	Get(key string) (any, bool)
}

// Options locate the project and its configuration.
type Options struct {
	// Proj is the project root. Empty resolves it as lg.project_root() does.
	Proj string
	// Config is the repository configuration. Nil means defaults.
	Config ConfigSource
}

// Result is the answer of seam.affected. Reason is set only when Status is
// "unavailable". Packages, Tests and Inputs are empty, never nil, in that case.
type Result struct {
	Status    string
	Packages  []string
	Tests     []string
	Inputs    []string
	Provider  string
	Precision string
	Reason    string
}

// Object returns the result as the Python dict, with its keys in order. The
// reason key is present only when the status is unavailable.
func (r Result) Object() repoctx.Object {
	obj := repoctx.Object{
		{Key: "status", Value: r.Status},
		{Key: "packages", Value: nonNil(r.Packages)},
		{Key: "tests", Value: nonNil(r.Tests)},
		{Key: "inputs", Value: nonNil(r.Inputs)},
		{Key: "provider", Value: r.Provider},
		{Key: "precision", Value: r.Precision},
	}
	if r.Status == "unavailable" {
		obj = append(obj, repoctx.Field{Key: "reason", Value: r.Reason})
	}
	return obj
}

// Affected is seam.affected: the packages, tests and inputs that the paths
// reach at the working tree tree. It returns an error only when the project
// root cannot be resolved.
func Affected(paths []string, tree string, opt Options) (Result, error) {
	proj, err := projectRoot(opt.Proj)
	if err != nil {
		return Result{}, err
	}
	cfg := loadSettings(opt.Config)
	if cfg.provider == "blueprint" {
		if res := blueprintAffected(paths, tree, proj, cfg); res != nil && res.Status == "ok" {
			return *res, nil
		}
	}
	return manifestAffected(paths, tree, proj, cfg), nil
}

// Diagnostics is seam.diagnostics. The manifest provider has no diagnostics,
// so the result is always unavailable. The arguments are kept for parity with
// Python and are not read.
func Diagnostics(paths []string, tree string, opt Options) repoctx.Object {
	return repoctx.Object{
		{Key: "status", Value: "unavailable"},
		{Key: "items", Value: []any{}},
		{Key: "reason", Value: "the manifest provider has no diagnostics"},
	}
}

type settings struct {
	provider  string
	timeoutMS int
	ignore    []string
}

// loadSettings reads seam.provider, seam.timeout_ms and verify.ignore. A
// timeout that is missing, zero or not an integer takes the default of 2000 ms.
// Non-string ignore entries are skipped. Python would fail on them.
func loadSettings(src ConfigSource) settings {
	s := settings{timeoutMS: defaultTimeoutMS}
	if src == nil {
		return s
	}
	if v, ok := src.Get("seam.provider"); ok {
		if p, isStr := v.(string); isStr {
			s.provider = p
		}
	}
	if v, ok := src.Get("seam.timeout_ms"); ok {
		if n, good := intValue(v); good && n != 0 {
			s.timeoutMS = n
		}
	}
	if v, ok := src.Get("verify.ignore"); ok {
		if list, isList := v.([]any); isList {
			s.ignore = []string{}
			for _, item := range list {
				if str, isStr := item.(string); isStr {
					s.ignore = append(s.ignore, str)
				}
			}
		}
	}
	return s
}

// timeout is the call cap: at least 100 ms.
func (s settings) timeout() time.Duration {
	ms := s.timeoutMS
	if ms < minTimeoutMS {
		ms = minTimeoutMS
	}
	return time.Duration(ms) * time.Millisecond
}

func intValue(v any) (int, bool) {
	switch t := v.(type) {
	case float64:
		return int(t), true
	case int:
		return t, true
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(t))
		return n, err == nil
	}
	return 0, false
}

func projectRoot(proj string) (string, error) {
	if proj != "" {
		return proj, nil
	}
	return repoctx.ProjectRoot()
}

// unavailable is seam._unavailable.
func unavailable(provider, reason, precision string) Result {
	return Result{
		Status:    "unavailable",
		Packages:  []string{},
		Tests:     []string{},
		Inputs:    []string{},
		Provider:  provider,
		Precision: precision,
		Reason:    repoctx.RunePrefix(reason, maxReasonChars),
	}
}

// manifestAffected is seam._manifest_affected.
func manifestAffected(paths []string, tree, proj string, cfg settings) Result {
	deadline := time.Now().Add(cfg.timeout())
	ignore := repoctx.IgnoreList(cfg.ignore)
	relevant := relevantPaths(paths, ignore)
	if len(relevant) == 0 {
		return Result{Status: "ok", Packages: []string{}, Tests: []string{}, Inputs: []string{}, Provider: "manifest", Precision: "package"}
	}
	files := projectFiles(proj, tree)
	pkgs := discover(proj, files)
	if time.Now().After(deadline) {
		return unavailable("manifest", "timeout while reading manifests", "package")
	}
	if len(pkgs) == 0 {
		return unavailable("manifest", "no Cargo, npm, SwiftPM, pyproject or go.mod manifest found", "package")
	}
	return affectedFrom(relevant, files, pkgs, ignore, deadline)
}

// relevantPaths normalizes the paths, drops ignored ones and the state
// directory, and returns the rest sorted and unique.
func relevantPaths(paths []string, ignore []string) []string {
	set := map[string]bool{}
	for _, p := range paths {
		p = strings.TrimPrefix(repoctx.Slash(p), "./")
		if p == "" || repoctx.Ignored(p, ignore) || strings.HasPrefix(p, repoctx.StateDir+"/") {
			continue
		}
		set[p] = true
	}
	return sortedKeys(set)
}

// affectedFrom is the closure step of _manifest_affected: the packages that own
// the changed paths, their reverse dependencies, and the inputs of each.
func affectedFrom(relevant, files []string, pkgs []*pkg, ignore []string, deadline time.Time) Result {
	shared := map[string][]*pkg{}
	for _, p := range pkgs {
		for _, f := range p.extra {
			shared[f] = append(shared[f], p)
		}
	}
	changed := map[pkgKey]*pkg{}
	var unowned []string
	for _, p := range relevant {
		hit := shared[p]
		if len(hit) == 0 {
			hit = owners(p, pkgs)
		}
		if len(hit) == 0 {
			unowned = append(unowned, p)
			continue
		}
		for _, q := range hit {
			changed[q.key()] = q
		}
	}
	if len(changed) == 0 {
		return unavailable("manifest", "no manifest package owns the changed paths: "+strings.Join(firstN(unowned, 3), ", "), "package")
	}
	rdeps := map[string][]*pkg{}
	for _, p := range pkgs {
		for d := range p.deps {
			rdeps[d] = append(rdeps[d], p)
		}
	}
	affected := map[pkgKey]*pkg{}
	var queue []*pkg
	for k, p := range changed {
		affected[k] = p
		queue = append(queue, p)
	}
	for len(queue) > 0 {
		p := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		for _, q := range rdeps[p.dir] {
			if _, ok := affected[q.key()]; !ok {
				affected[q.key()] = q
				queue = append(queue, q)
			}
		}
	}
	byDir := map[string][]*pkg{}
	for _, p := range pkgs {
		byDir[p.dir] = append(byDir[p.dir], p)
	}
	owned := map[pkgKey][]string{}
	inputs := map[string]bool{}
	for _, p := range affected {
		seen := map[pkgKey]bool{}
		stack := []*pkg{p}
		for len(stack) > 0 {
			q := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if seen[q.key()] {
				continue
			}
			seen[q.key()] = true
			if _, ok := owned[q.key()]; !ok {
				owned[q.key()] = ownedFiles(q, pkgs, files)
			}
			for _, f := range owned[q.key()] {
				inputs[f] = true
			}
			for _, f := range q.extra {
				inputs[f] = true
			}
			for d := range q.deps {
				stack = append(stack, byDir[d]...)
			}
		}
		if time.Now().After(deadline) {
			return unavailable("manifest", "timeout while collecting inputs", "package")
		}
	}
	var inputList []string
	for f := range inputs {
		if !repoctx.Ignored(f, ignore) {
			inputList = append(inputList, f)
		}
	}
	sort.Strings(inputList)
	dirs := map[string]bool{}
	for _, p := range affected {
		dirs[p.dir] = true
	}
	var tests []string
	for _, f := range inputList {
		if testPathRE.MatchString(f) {
			tests = append(tests, f)
		}
	}
	return Result{
		Status:    "ok",
		Packages:  sortedKeys(dirs),
		Tests:     nonNil(tests),
		Inputs:    nonNil(inputList),
		Provider:  "manifest",
		Precision: "package",
	}
}

var (
	filesMu    sync.Mutex
	filesCache = map[[2]string][]string{}
)

// projectFiles is seam._files: the tracked and untracked files of the project,
// sorted, without the state directory or dependency and build directories. A
// non-empty tree id caches the list for the next call.
func projectFiles(proj, tree string) []string {
	key := [2]string{proj, tree}
	if tree != "" {
		filesMu.Lock()
		cached, ok := filesCache[key]
		filesMu.Unlock()
		if ok {
			return cached
		}
	}
	out := repoctx.Git(proj, gitListTimeout, "ls-files", "-co", "--exclude-standard", "-z")
	set := map[string]bool{}
	for _, f := range strings.Split(out, "\x00") {
		if f == "" {
			continue
		}
		s := repoctx.Slash(f)
		if strings.HasPrefix(s, repoctx.StateDir+"/") || skippedPath(s) {
			continue
		}
		set[s] = true
	}
	files := sortedKeys(set)
	if tree != "" {
		filesMu.Lock()
		if len(filesCache) > filesCacheMax {
			filesCache = map[[2]string][]string{}
		}
		filesCache[key] = files
		filesMu.Unlock()
	}
	return files
}

// blueprintTool is seam._blueprint_tool: membrane, then pulse, from PATH.
func blueprintTool() string {
	for _, name := range []string{"membrane", "pulse"} {
		if found, err := exec.LookPath(name); err == nil {
			return found
		}
	}
	return ""
}

// blueprintAffected is seam._blueprint_affected. It returns nil when no tool is
// installed, and otherwise an ok or unavailable result from the tool's JSON.
func blueprintAffected(paths []string, tree, proj string, cfg settings) *Result {
	tool := blueprintTool()
	if tool == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.timeout())
	defer cancel()
	args := append([]string{"blueprint", "affected", "--json", "--tree", tree}, paths...)
	cmd := exec.CommandContext(ctx, tool, args...)
	cmd.Dir = proj
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		var res Result
		switch {
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			res = unavailable("blueprint", "timeout", "symbol")
		case errors.As(err, &exitErr):
			res = unavailable("blueprint", "exit-nonzero", "symbol")
		default:
			res = unavailable("blueprint", "cannot start: "+err.Error(), "symbol")
		}
		return &res
	}
	return parseBlueprint(out)
}

// parseBlueprint reads the JSON of "blueprint affected --json" and checks its
// shape. Any other shape is a bad-output result, as in Python.
func parseBlueprint(out []byte) *Result {
	badOutput := func() *Result {
		res := unavailable("blueprint", "bad-output", "symbol")
		return &res
	}
	var data any
	if json.Unmarshal(out, &data) != nil {
		return badOutput()
	}
	obj, ok := data.(map[string]any)
	if !ok {
		return badOutput()
	}
	status, _ := obj["status"].(string)
	if status != "ok" && status != "unavailable" {
		return badOutput()
	}
	if status == "unavailable" {
		res := unavailable("blueprint", reasonText(obj["reason"]), "symbol")
		return &res
	}
	lists := map[string][]string{}
	for _, key := range []string{"packages", "tests", "inputs"} {
		items, isList := obj[key].([]any)
		if !isList {
			return badOutput()
		}
		strs := make([]string, 0, len(items))
		for _, item := range items {
			s, isStr := item.(string)
			if !isStr {
				return badOutput()
			}
			strs = append(strs, s)
		}
		lists[key] = strs
	}
	precision := "package"
	if p, _ := obj["precision"].(string); p == "symbol" {
		precision = "symbol"
	}
	return &Result{
		Status:    "ok",
		Packages:  lists["packages"],
		Tests:     lists["tests"],
		Inputs:    lists["inputs"],
		Provider:  "blueprint",
		Precision: precision,
	}
}

// reasonText is str(data.get("reason") or "unavailable") for a decoded JSON value.
func reasonText(v any) string {
	if falsy(v) {
		return "unavailable"
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

// falsy is Python's truthiness for a decoded JSON value.
func falsy(v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case string:
		return t == ""
	case bool:
		return !t
	case float64:
		return t == 0
	case []any:
		return len(t) == 0
	case map[string]any:
		return len(t) == 0
	}
	return false
}

func nonNil(items []string) []string {
	if items == nil {
		return []string{}
	}
	return items
}

func firstN(items []string, n int) []string {
	if len(items) > n {
		return items[:n]
	}
	return items
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
