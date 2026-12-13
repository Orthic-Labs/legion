package legioncli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/Orthic-Labs/legion/internal/apple"
	"github.com/Orthic-Labs/legion/internal/audit"
	"github.com/Orthic-Labs/legion/internal/research"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"
)

// Run implements read-only Legion discovery commands. It reads the checked-in
// registry as data; no command shells out to Rust or invents catalog entries.
func Run(args []string, out, errOut io.Writer) int {
	if len(args) == 1 && (args[0] == "--version" || args[0] == "-V") {
		fmt.Fprintln(out, "legion dev")
		return 0
	}
	if len(args) == 0 || (len(args) == 1 && (args[0] == "--help" || args[0] == "-h")) {
		usage(out)
		return 0
	}
	jsonOut := false
	rest := make([]string, 0, len(args))
	for _, a := range args {
		if a == "--json" {
			jsonOut = true
		} else {
			rest = append(rest, a)
		}
	}
	if len(rest) == 0 {
		usage(errOut)
		return 2
	}
	cmd := rest[0]
	if (cmd == "status" || cmd == "providers" || cmd == "rules" || cmd == "controls") && len(rest) > 1 {
		fmt.Fprintf(errOut, "legion %s: unexpected argument %q\n", cmd, rest[1])
		return 2
	}
	if (cmd == "inspect" || cmd == "targets" || cmd == "components" || cmd == "stacks" || cmd == "languages") && len(rest) > 2 {
		fmt.Fprintf(errOut, "legion %s: unexpected argument %q\n", cmd, rest[2])
		return 2
	}
	root := "."
	if len(rest) > 1 {
		root = rest[1]
	}
	var value any
	var err error
	switch cmd {
	case "status":
		value, err = status()
	case "inspect":
		value, err = inspect(root)
	case "targets":
		value, err = topology(root, "targets")
	case "components":
		value, err = topology(root, "components")
	case "stacks":
		value, err = topology(root, "stacks")
	case "controls":
		value, err = controls()
	case "languages":
		value, err = languages(root)
	case "providers":
		value, err = providers()
	case "rules":
		value, err = rules()
	case "apple":
		return runApple(rest[1:], out, errOut)
	case "research":
		return research.RunCLI(rest[1:], out, errOut)
	case "audit":
		return runAudit(rest[1:], out, errOut, jsonOut)
	case "verify":
		return runVerify(rest[1:], out, errOut, jsonOut)
	case "explain":
		return runExplain(rest[1:], out, errOut, jsonOut)
	case "report":
		return runReport(rest[1:], out, errOut, jsonOut)
	case "fix":
		return runFix(rest[1:], out, errOut, jsonOut)
	case "quality":
		return runQuality(rest[1:], out, errOut, jsonOut)
	case "setup":
		return runSetup(rest[1:], out, errOut, jsonOut)
	case "keys":
		fmt.Fprintf(errOut, "legion %s: unsupported by Go runtime; use Rust runtime\n", cmd)
		return 2
	default:
		fmt.Fprintf(errOut, "legion: unknown command %q\n", cmd)
		usage(errOut)
		return 2
	}
	if err != nil {
		fmt.Fprintf(errOut, "legion %s: %v\n", cmd, err)
		return 1
	}
	if jsonOut {
		return writeJSON(out, value)
	}
	if cmd == "providers" || cmd == "languages" {
		return writeTextContract(out, value)
	}
	return writeText(out, value)
}

func runAudit(args []string, out, errOut io.Writer, jsonOut bool) int {
	root, reportPath, code := auditArgs(args, errOut)
	if code != 0 {
		return code
	}
	root = abs(root)
	paths := files(root)
	if len(paths) == 0 {
		fmt.Fprintln(errOut, "legion audit: repository has no files")
		return 1
	}
	scope, err := audit.Classify(paths)
	if err != nil {
		fmt.Fprintln(errOut, "legion audit:", err)
		return 1
	}
	report := map[string]any{"schemaVersion": 1, "kind": "legion-audit", "repository": map[string]any{"root": root}, "status": "incomplete", "scope": scope, "coverageGaps": []string{"go-provider-runtime-unavailable"}, "note": "Go runtime inventories source scope; provider execution remains owned by Rust runtime"}
	if reportPath != "" {
		if err := os.MkdirAll(reportPath, 0o755); err != nil {
			fmt.Fprintln(errOut, "legion audit:", err)
			return 1
		}
		b, _ := json.MarshalIndent(report, "", "  ")
		if err := writeNewReport(filepath.Join(reportPath, "report.json"), append(b, '\n')); err != nil {
			fmt.Fprintln(errOut, "legion audit:", err)
			return 1
		}
		report["out"] = filepath.Join(reportPath, "report.json")
	}
	if writeJSON(out, report) != 0 {
		return 1
	}
	fmt.Fprintln(errOut, "legion audit: incomplete provider coverage")
	return 1
}

func auditArgs(args []string, errOut io.Writer) (string, string, int) {
	root, reportPath := ".", ""
	seenRoot := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--out":
			if reportPath != "" || i+1 >= len(args) || args[i+1] == "" || strings.HasPrefix(args[i+1], "-") {
				fmt.Fprintln(errOut, "legion audit: --out requires a directory")
				return "", "", 2
			}
			i++
			reportPath = args[i]
		default:
			if strings.HasPrefix(args[i], "-") {
				fmt.Fprintf(errOut, "legion audit: unsupported option %q\n", args[i])
				return "", "", 2
			}
			if seenRoot {
				fmt.Fprintln(errOut, "legion audit: expected one repository root")
				return "", "", 2
			}
			root = args[i]
			seenRoot = true
		}
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		fmt.Fprintf(errOut, "legion audit: repository root is not a directory: %s\n", root)
		return "", "", 1
	}
	return root, reportPath, 0
}

func runVerify(args []string, out, errOut io.Writer, jsonOut bool) int {
	if len(args) == 0 || len(args) > 1 {
		fmt.Fprintln(errOut, "Usage: legion verify RUN")
		return 2
	}
	run := args[0]
	info, err := os.Stat(run)
	if err != nil {
		fmt.Fprintln(errOut, "legion verify:", err)
		return 1
	}
	factsPath := filepath.Join(run, "facts.json")
	if !info.IsDir() {
		factsPath = run
		run = filepath.Dir(run)
	}
	factsRaw, factsErr := os.ReadFile(factsPath)
	planRaw, planErr := os.ReadFile(filepath.Join(run, "plan.json"))
	result := map[string]any{"schemaVersion": 1, "kind": "legion-verify", "run": abs(run), "status": "incomplete", "errors": []string{}}
	errorsOut := []string{}
	var facts, plan map[string]any
	if factsErr != nil {
		errorsOut = append(errorsOut, "facts artifact missing")
	} else if audit.ValidateEvidenceJSON(factsRaw) != nil || json.Unmarshal(factsRaw, &facts) != nil || facts == nil {
		errorsOut = append(errorsOut, "facts artifact is invalid JSON")
	}
	if !info.IsDir() && os.IsNotExist(planErr) && facts["plan"] != nil {
		var embedded map[string]json.RawMessage
		if json.Unmarshal(factsRaw, &embedded) == nil {
			planRaw, planErr = embedded["plan"], nil
		}
	}
	if planErr != nil {
		errorsOut = append(errorsOut, "plan artifact missing")
	} else if audit.ValidateEvidenceJSON(planRaw) != nil || json.Unmarshal(planRaw, &plan) != nil || plan == nil {
		errorsOut = append(errorsOut, "plan artifact is invalid JSON")
	}
	if facts != nil {
		if facts["kind"] != "audit-facts" {
			errorsOut = append(errorsOut, "facts.kind must be audit-facts")
		}
		if _, ok := facts["checks"].([]any); !ok {
			errorsOut = append(errorsOut, "facts.checks must be an array")
		}
		reconciliation, _ := facts["provider_reconciliation"].(map[string]any)
		if _, ok := reconciliation["providerResults"].([]any); !ok {
			errorsOut = append(errorsOut, "facts.provider_reconciliation.providerResults must be an array")
		}
	}
	if plan != nil {
		if plan["schemaVersion"] != float64(1) {
			errorsOut = append(errorsOut, "plan.schemaVersion must be 1")
		}
		seal, _ := plan["seal"].(map[string]any)
		digest, _ := seal["digest"].(string)
		if !strings.HasPrefix(digest, "sha256:") || len(digest) != 71 || strings.Trim(digest[7:], "0123456789abcdef") != "" {
			errorsOut = append(errorsOut, "plan.seal.digest must use canonical sha256 form")
		}
		binding, _ := plan["binding"].(map[string]any)
		rev, _ := binding["repositoryRevision"].(string)
		if strings.TrimSpace(rev) == "" {
			errorsOut = append(errorsOut, "plan.binding.repositoryRevision is required")
		}
		embedded, _ := facts["plan"].(map[string]any)
		factsSeal, _ := embedded["seal"].(map[string]any)
		factsBinding, _ := embedded["binding"].(map[string]any)
		if fd, exists := factsSeal["digest"]; exists && fd != digest {
			errorsOut = append(errorsOut, "facts.plan seal differs from plan seal")
		}
		if factsBinding["repositoryRevision"] != rev {
			errorsOut = append(errorsOut, "facts.plan binding differs from plan binding")
		}
		if plan["kind"] != "audit-provider-plan" {
			errorsOut = append(errorsOut, "plan.kind must be audit-provider-plan")
		}
		if _, ok := plan["providers"].([]any); !ok {
			errorsOut = append(errorsOut, "plan.providers must be an array")
		}

	}
	if len(errorsOut) > 0 {
		result["status"] = "fail"
		result["errors"] = errorsOut
	}
	if len(errorsOut) == 0 {
		result["errors"] = []string{"unverifiable-signature: plan key custody and provider evidence reconciliation incomplete"}
	}
	writeJSON(out, result)
	return 1
}

func runExplain(args []string, out, errOut io.Writer, jsonOut bool) int {
	id, run := "", ""
	for i := 0; i < len(args); i++ {
		if args[i] == "--run" {
			if i+1 >= len(args) || args[i+1] == "" {
				fmt.Fprintln(errOut, "legion explain: --run requires a directory")
				return 2
			}
			i++
			run = args[i]
		} else if !strings.HasPrefix(args[i], "-") && id == "" {
			id = args[i]
		}
	}
	if id == "" {
		fmt.Fprintln(errOut, "legion explain: requires a finding or gap id")
		return 2
	}
	var source map[string]any
	if run != "" {
		raw, err := os.ReadFile(filepath.Join(run, "report.json"))
		if err != nil {
			raw, err = os.ReadFile(filepath.Join(run, "facts.json"))
		}
		if err == nil {
			_ = json.Unmarshal(raw, &source)
		}
	}
	var finding, gap map[string]any
	for _, key := range []string{"findings", "coverage_gaps", "coverageGaps"} {
		rows, _ := source[key].([]any)
		for _, row := range rows {
			m, ok := row.(map[string]any)
			if !ok {
				continue
			}
			if key == "findings" {
				if m["id"] == id || m["ruleId"] == id {
					finding = m
					break
				}
			} else if gap == nil && m["kind"] == id {
				gap = m
				break
			}
		}
	}
	detail := ""
	switch {
	case finding != nil:
		title, ok := finding["title"].(string)
		if !ok {
			title, ok = finding["ruleId"].(string)
			if !ok {
				title = "finding"
			}
		}
		body, _ := finding["detail"].(string)
		severity, ok := finding["severity"].(string)
		if !ok {
			severity = "unknown"
		}
		detail = fmt.Sprintf("%s — %s (severity %s)", title, body, severity)
	case gap != nil:
		value := "{}"
		if d, ok := gap["detail"]; ok {
			b, _ := json.Marshal(d)
			value = string(b)
		}
		detail = fmt.Sprintf("coverage gap %s: %s", id, value)
	default:
		if run == "" {
			run = "no run supplied"
		}
		detail = fmt.Sprintf("no finding or gap with id %s in %s", id, run)
	}
	result := map[string]any{"schemaVersion": 1, "kind": "legion-explain", "id": id, "found": finding != nil || gap != nil, "finding": finding, "gap": gap, "detail": detail}
	return writeJSON(out, result)
}

func writeNewReport(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}
func usage(w io.Writer) {
	fmt.Fprintln(w, "Usage: legion [--json] <status|inspect|targets|components|stacks|controls|languages|providers|rules|audit|verify|report|explain|apple|research|fix|quality|setup> [ROOT]")
}
func writeJSON(w io.Writer, v any) int {
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return 1
	}
	if _, err := fmt.Fprintln(w, string(b)); err != nil {
		return 1
	}
	return 0
}
func writeText(w io.Writer, v any) int {
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return 1
	}
	if _, err := fmt.Fprintln(w, string(b)); err != nil {
		return 1
	}
	return 0
}
func writeTextContract(w io.Writer, v any) int {
	m, ok := v.(map[string]any)
	if !ok {
		return writeText(w, v)
	}
	rows := []string{}
	if a, ok := m["providers"].([]any); ok {
		for _, x := range a {
			if p, ok := x.(map[string]any); ok {
				rows = append(rows, fmt.Sprintf("%v\t%v\t%v\t%v", p["id"], p["role"], p["phase"], p["runner"]))
			}
		}
	}
	if a, ok := m["languages"].([]string); ok {
		for _, x := range a {
			rows = append(rows, x+"\t")
		}
	}
	if len(rows) == 0 && m["languages"] != nil {
		if a, ok := m["languages"].([]any); ok {
			for _, x := range a {
				rows = append(rows, fmt.Sprint(x)+"\t")
			}
		}
	}
	b, e := json.Marshal(map[string]any{"json": false, "text": rows})
	if e != nil {
		return 1
	}
	if _, err := fmt.Fprintln(w, string(b)); err != nil {
		return 1
	}
	return 0
}
func repoRoot() string {
	if x := os.Getenv("LEGION_ROOT"); x != "" {
		return x
	}
	wd, e := os.Getwd()
	if e != nil {
		return "."
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		if _, e := os.Stat(filepath.Join(dir, "go.mod")); e == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	return wd
}
func load(rel string) (map[string]any, error) {
	b, e := os.ReadFile(filepath.Join(repoRoot(), "src", "registry", filepath.FromSlash(rel)))
	if e != nil {
		return nil, e
	}
	var v map[string]any
	if e = json.Unmarshal(b, &v); e != nil {
		return nil, e
	}
	return v, nil
}
func registryFile(rel, kind string) (map[string]any, error) {
	v, e := load(rel)
	if e != nil {
		return nil, e
	}
	if _, ok := v["kind"]; !ok {
		v["kind"] = kind
	}
	return v, nil
}
func controls() (map[string]any, error) {
	index, err := load("controls/packs/index.json")
	if err != nil {
		return nil, err
	}
	paths, _ := index["packs"].([]any)
	all := make([]any, 0)
	for _, raw := range paths {
		rel, ok := raw.(string)
		if !ok {
			continue
		}
		pack, e := load(strings.TrimPrefix(rel, "registry/"))
		if e != nil {
			return nil, e
		}
		if rows, ok := pack["controls"].([]any); ok {
			all = append(all, rows...)
		}
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("control pack index has no packs")
	}
	return map[string]any{"schemaVersion": 1, "kind": "legion-controls", "packs": paths, "controls": all}, nil
}
func status() (map[string]any, error) {
	exe, _ := os.Executable()
	real, _ := filepath.Abs(exe)
	version := ""
	if info, ok := debug.ReadBuildInfo(); ok {
		version = info.Main.Version
	}
	return map[string]any{"schemaVersion": 1, "kind": "legion-m1-status", "status": "unknown", "fidelity": "unknown", "scope": "legion-product", "executable": real, "origin": "development", "version": version, "unverifiedChecks": []string{"release-binding", "composition", "native-health"}}, nil
}
func inspect(root string) (map[string]any, error) {
	t, e := topology(root, "targets")
	if e != nil {
		return nil, e
	}
	c, e := topology(root, "components")
	if e != nil {
		return nil, e
	}
	s, e := topology(root, "stacks")
	if e != nil {
		return nil, e
	}
	return map[string]any{"schemaVersion": 1, "kind": "legion-inspection", "repository": map[string]any{"root": abs(root)}, "targets": t, "components": c, "stacks": s}, nil
}
func abs(p string) string {
	x, e := filepath.Abs(p)
	if e == nil {
		return x
	}
	return p
}
func files(root string) []string {
	var out []string
	_ = filepath.Walk(root, func(p string, i os.FileInfo, e error) error {
		if e != nil || i == nil || i.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		if !strings.Contains(filepath.ToSlash(rel), "/.git/") && !strings.HasPrefix(filepath.ToSlash(rel), ".git/") {
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(out)
	return out
}
func topology(root, what string) (map[string]any, error) {
	root = abs(root)
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("repository root is not a directory: %s", root)
	}
	fs := files(root)
	vals := []string{}
	for _, f := range fs {
		l := strings.ToLower(f)
		hit := false
		switch what {
		case "targets":
			hit = strings.HasSuffix(l, "package.json") || strings.HasSuffix(l, "cargo.toml") || strings.HasSuffix(l, "go.mod") || strings.Contains(l, ".xcodeproj/") || strings.HasSuffix(l, "dockerfile")
		case "components":
			hit = strings.Contains(l, "/src/") || strings.HasPrefix(l, "src/") || strings.Contains(l, "/api/") || strings.Contains(l, "/ui/")
		case "stacks":
			hit = strings.HasSuffix(l, ".go") || strings.HasSuffix(l, ".rs") || strings.HasSuffix(l, ".py") || strings.HasSuffix(l, ".js") || strings.HasSuffix(l, ".ts") || strings.HasSuffix(l, ".tsx") || strings.HasSuffix(l, ".sql")
		}
		if hit {
			vals = append(vals, f)
		}
	}
	return map[string]any{"schemaVersion": 1, "kind": "legion-" + what, "repository": map[string]any{"root": root}, what: vals}, nil
}
func languages(root string) (map[string]any, error) {
	s, err := topology(root, "stacks")
	if err != nil {
		return nil, err
	}
	fs := s["stacks"].([]string)
	seen := map[string]bool{}
	for _, f := range fs {
		l := strings.ToLower(f)
		switch {
		case strings.HasSuffix(l, ".go"):
			seen["go"] = true
		case strings.HasSuffix(l, ".rs"):
			seen["rust"] = true
		case strings.HasSuffix(l, ".py"):
			seen["python"] = true
		case strings.HasSuffix(l, ".ts") || strings.HasSuffix(l, ".tsx"):
			seen["typescript"] = true
		case strings.HasSuffix(l, ".js"):
			seen["javascript"] = true
		}
	}
	rows := []string{}
	for k := range seen {
		rows = append(rows, k)
	}
	sort.Strings(rows)
	return map[string]any{"schemaVersion": 1, "kind": "legion-languages", "repository": map[string]any{"root": abs(root)}, "languages": rows}, nil
}
func providers() (map[string]any, error) {
	v, e := load("providers.json")
	if e != nil {
		return nil, e
	}
	raw, ok := v["providers"].([]any)
	if !ok || len(raw) == 0 {
		return nil, fmt.Errorf("provider registry has no providers")
	}
	a := make([]any, 0, len(raw))
	for _, item := range raw {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if selectable, ok := m["selectable"].(bool); ok && !selectable {
			continue
		}
		id, _ := m["id"].(string)
		id = strings.TrimPrefix(id, "legacy.")
		phase, _ := m["phase"].(string)
		if phase == "source" {
			phase = "facts"
		}
		if phase == "judgment" {
			phase = "reasoning"
		}
		runner := ""
		if r, ok := m["runner"].(map[string]any); ok {
			runner, _ = r["kind"].(string)
		}
		role, _ := m["role"].(string)
		a = append(a, map[string]any{"id": id, "role": role, "phase": phase, "runner": runner, "producesSecurityCandidates": role == "candidate-generator"})
	}
	sort.Slice(a, func(i, j int) bool {
		mi, _ := a[i].(map[string]any)
		mj, _ := a[j].(map[string]any)
		return fmt.Sprint(mi["id"]) < fmt.Sprint(mj["id"])
	})
	return map[string]any{"schemaVersion": 1, "kind": "legion-providers", "providers": a}, nil
}
func rules() (map[string]any, error) {
	root := repoRoot()
	if info, err := os.Stat(filepath.Join(root, "src", "registry", "rules")); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("rule registry unavailable")
	}
	set := map[string]bool{}
	_ = filepath.Walk(filepath.Join(root, "src", "registry", "rules"), func(p string, i os.FileInfo, e error) error {
		if e != nil || i == nil || i.IsDir() || filepath.Ext(p) != ".json" {
			return nil
		}
		v, e := os.ReadFile(p)
		if e != nil {
			return nil
		}
		var d map[string]any
		if json.Unmarshal(v, &d) != nil {
			return nil
		}
		if a, ok := d["rules"].([]any); ok {
			for _, x := range a {
				if m, ok := x.(map[string]any); ok {
					if id, ok := m["id"].(string); ok {
						set[id] = true
					}
				}
			}
		}
		return nil
	})
	ids := make([]string, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return map[string]any{"schemaVersion": 1, "kind": "legion-rules", "rules": ids}, nil
}

func runApple(args []string, out, errOut io.Writer) int {
	op := "catalog"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		op, args = args[0], args[1:]
	}
	fs := flag.NewFlagSet("legion apple", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	in, inFile := fs.String("input", "", ""), fs.String("input-file", "", "")
	execute := fs.Bool("execute", false, "")
	if e := fs.Parse(args); e != nil || fs.NArg() != 0 {
		fmt.Fprintln(errOut, "Usage: legion apple [operation] [--input JSON|--input-file FILE] [--execute]")
		return 2
	}
	if *in != "" && *inFile != "" {
		fmt.Fprintln(errOut, "legion apple: provide at most one input source")
		return 2
	}
	raw := []byte(*in)
	if *inFile != "" {
		var e error
		raw, e = os.ReadFile(filepath.Clean(*inFile))
		if e != nil {
			fmt.Fprintf(errOut, "legion apple: input unreadable: %v\n", e)
			return 2
		}
	}
	if *execute {
		var obj map[string]any
		if len(raw) > apple.MaxInput || json.Unmarshal(raw, &obj) != nil || obj == nil {
			fmt.Fprintln(errOut, "legion apple: --execute requires JSON object input")
			return 2
		}
		obj["execute"] = true
		raw, _ = json.Marshal(obj)
	}
	if e := apple.Run(context.Background(), op, raw, out); e != nil {
		fmt.Fprintln(errOut, "legion apple:", e)
		return 1
	}
	return 0
}
