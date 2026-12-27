package devcli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/Orthic-Labs/legion/internal/skills"
)

// Run implements the retained deterministic legion-dev skill/eval routes.
func Run(args []string, out, errOut io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "help" {
		usage(out)
		return 0
	}
	// Gate tooling ported from the Python gate scripts takes its own arguments,
	// so it must see them before the repository-root filter below.
	if code, handled := RunGateTool(args, out, errOut); handled {
		return code
	}
	if args[0] == "telemetry-rows" || args[0] == "telemetry-compare" {
		return telemetryParity(args, out, errOut)
	}
	root := "."
	// Accept optional repo root anywhere after command, while preserving flags
	// and consuming --observations' value as its value rather than as root.
	rootSet := false
	filtered := []string{args[0]}
	for i := 1; i < len(args); i++ {
		if args[i] == "--observations" || args[i] == "--host" || args[i] == "--out" || args[i] == "--skill" {
			filtered = append(filtered, args[i])
			if i+1 < len(args) {
				filtered = append(filtered, args[i+1])
				i++
			}
			continue
		}
		if !strings.HasPrefix(args[i], "-") && !rootSet {
			rootSet = true
			root = args[i]
			continue
		}
		filtered = append(filtered, args[i])
	}
	args = filtered
	root = filepath.Clean(root)
	switch args[0] {
	case "replay-stop-nudge":
		return replayStopNudge(root, out, errOut)
	case "train-stop-nudge":
		target := ""
		if at := slices.Index(args, "--out"); at >= 0 && at+1 < len(args) {
			target = args[at+1]
		}
		return trainStopNudge(root, target, out, errOut)
	case "check-canonical-names", "check-portability", "check-version-parity":
		if len(args) != 1 {
			usage(errOut)
			return 2
		}
		switch args[0] {
		case "check-canonical-names":
			return checkCanonicalNames(root, out, errOut)
		case "check-portability":
			return checkPortability(root, out, errOut)
		default:
			return checkVersionParity(root, out, errOut)
		}
	case "check-retirements":
		if len(args) != 1 {
			usage(errOut)
			return 2
		}
		return CheckRetirements(root, out, errOut)
	case "check-skill-evals":
		return checkEvals(root, out, errOut)
	case "run-skill-evals":
		return runEvals(root, args[1:], out, errOut)
	case "generate-skill-catalog":
		return catalog(root, args[1:], out, errOut)
	case "export-skills":
		return exportSkills(root, args[1:], out, errOut)
	case "check-export":
		return checkExport(root, args[1:], out, errOut)
	case "check-dependency-closure":
		return dependencies(root, out, errOut)
	default:
		fmt.Fprintf(errOut, "legion-dev: unknown command %q\n", args[0])
		return 2
	}
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "Usage: legion-dev <check-canonical-names|check-portability|check-version-parity|check-retirements|check-skill-evals|run-skill-evals|generate-skill-catalog|export-skills|check-export|check-dependency-closure|replay-stop-nudge> [repo-root] [flags]\n       legion-dev train-stop-nudge LABELS.jsonl [--out FILE]\n       legion-dev telemetry-rows <--live HOME | EXPORT...>\n       legion-dev telemetry-compare FIRST SECOND")
}

func exportSkills(root string, args []string, out, errOut io.Writer) int {
	host, dir := "grok-bot", ""
	pending := false
	var skills []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--host":
			if i+1 >= len(args) {
				return 2
			}
			i++
			host = args[i]
		case "--out":
			if i+1 >= len(args) {
				return 2
			}
			i++
			dir = args[i]
		case "--skill":
			if i+1 >= len(args) {
				return 2
			}
			i++
			skills = append(skills, args[i])
		case "--include-pending":
			pending = true
		default:
			fmt.Fprintln(errOut, "legion-dev: invalid export-skills argument", args[i])
			return 2
		}
	}
	if host == "" {
		fmt.Fprintln(errOut, "legion-dev: --host is required")
		return 2
	}
	if err := ExportSkills(root, host, dir, skills, pending); err != nil {
		fmt.Fprintln(errOut, "legion-dev: export-skills:", err)
		return 1
	}
	fmt.Fprintln(out, "export-skills: export written")
	return 0
}
func checkExport(root string, args []string, out, errOut io.Writer) int {
	host, dir := "grok-bot", ""
	pending := false
	var skills []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--host":
			if i+1 >= len(args) {
				return 2
			}
			i++
			host = args[i]
		case "--out":
			if i+1 >= len(args) {
				return 2
			}
			i++
			dir = args[i]
		case "--skill":
			if i+1 >= len(args) {
				return 2
			}
			i++
			skills = append(skills, args[i])
		case "--include-pending":
			pending = true
		default:
			fmt.Fprintln(errOut, "legion-dev: invalid check-export argument", args[i])
			return 2
		}
	}
	if err := CheckSkillExport(root, host, dir, skills, pending); err != nil {
		fmt.Fprintln(errOut, "legion-dev:", err)
		return 1
	}
	fmt.Fprintln(out, "check-export: source files match")
	return 0
}

type evalReport struct {
	OK               bool     `json:"ok"`
	Skills           int      `json:"skills"`
	Files            int      `json:"files"`
	Cases            int      `json:"cases"`
	StructuralErrors []string `json:"structuralErrors"`
	Unknowns         []string `json:"unknowns"`
}

func checkEvals(root string, out, errOut io.Writer) int {
	inv, err := skills.InventoryEvals(filepath.Join(root, "skill-library"))
	if err != nil {
		fmt.Fprintln(errOut, "legion-dev:", err)
		return 1
	}
	r := evalReport{OK: true, Skills: len(inv.Skills), StructuralErrors: []string{}, Unknowns: []string{}}
	t := inv.Totals()
	r.Files, r.Cases = t.Files, t.Cases
	local := trackedSkillEvalReport(root)
	r.Skills += local.Skills
	r.Files += local.Files
	r.Cases += local.Cases
	r.StructuralErrors = append(r.StructuralErrors, local.StructuralErrors...)
	if len(local.StructuralErrors) > 0 {
		r.OK = false
	}
	for _, s := range inv.Skills {
		for _, f := range s.Files {
			if f.Shape == skills.EvalShapeMalformed {
				r.OK = false
				r.StructuralErrors = append(r.StructuralErrors, s.ID+":"+f.Path+": "+f.Problem)
			}
			if f.Shape == skills.EvalShapeUnknown {
				r.OK = false
				r.Unknowns = append(r.Unknowns, s.ID+":"+f.Path+": "+f.Problem)
			}
			for _, m := range f.UnknownModes() {
				r.OK = false
				r.Unknowns = append(r.Unknowns, s.ID+":"+f.Path+": unknown mode "+m)
			}
		}
	}
	if err := json.NewEncoder(out).Encode(r); err != nil {
		return 2
	}
	if !r.OK {
		return 1
	}
	return 0
}

// trackedSkillEvalReport covers role cards in skills/, which are outside the
// shared skill-library manifest consumed by InventoryEvals.
func trackedSkillEvalReport(root string) evalReport {
	r := evalReport{OK: true, StructuralErrors: []string{}, Unknowns: []string{}}
	seen := map[string]bool{}
	files, err := trackedEvalFiles(root)
	if err != nil {
		r.OK = false
		r.StructuralErrors = append(r.StructuralErrors, err.Error())
		return r
	}
	for _, rel := range files {
		if !strings.HasPrefix(rel, "skills/") {
			continue
		}
		parts := strings.Split(rel, "/")
		if len(parts) < 4 {
			continue
		}
		seen[parts[1]] = true
		r.Files++
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			r.StructuralErrors = append(r.StructuralErrors, rel+": unreadable")
			continue
		}
		var doc map[string]json.RawMessage
		if json.Unmarshal(b, &doc) != nil || doc == nil {
			r.StructuralErrors = append(r.StructuralErrors, rel+": invalid JSON")
			continue
		}
		found := false
		for _, cat := range []string{"should_trigger", "should_not_trigger", "output_quality", "safety", "pressure", "compatibility", "human_quality"} {
			raw, ok := doc[cat]
			if !ok {
				continue
			}
			found = true
			var rows []json.RawMessage
			if json.Unmarshal(raw, &rows) != nil || rows == nil {
				r.StructuralErrors = append(r.StructuralErrors, rel+"#"+cat+": must be an array")
				continue
			}
			r.Cases += len(rows)
		}
		if !found {
			r.StructuralErrors = append(r.StructuralErrors, rel+": no recognized eval categories")
		}
	}
	r.Skills = len(seen)
	return r
}

func runEvals(root string, args []string, out, errOut io.Writer) int {
	jsonOut, observation := false, ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--json":
			jsonOut = true
		case "--observations":
			if i+1 >= len(args) {
				fmt.Fprintln(errOut, "legion-dev: --observations needs a path")
				return 2
			}
			i++
			observation = args[i]
		default:
			fmt.Fprintln(errOut, "legion-dev: invalid run-skill-evals arguments")
			return 2
		}
	}
	summary, err := runSkillEvals(root, observation)
	if err != nil {
		fmt.Fprintln(errOut, "legion-dev: run-skill-evals:", err)
		return 2
	}
	if jsonOut {
		if result := writeJSON(out, summary); result != 0 {
			return result
		}
		if len(summary.Bundles) == 0 || !summary.OK {
			return 1
		}
		return 0
	}
	if len(summary.Bundles) == 0 {
		fmt.Fprintln(errOut, "run-skill-evals: no matching skills/**/evals/*.json bundles found")
		return 1
	}
	fmt.Fprintln(out, "bundle                        obs-pass obs-cases alias-pass   fail requires-model skipped")
	var total evalRunBundle
	for _, name := range sortedKeys(summary.Bundles) {
		r := summary.Bundles[name]
		fmt.Fprintf(out, "%-28s %8d %8d %10d %6d %14d %7d\n", name, r.ObservedPassed, r.ObservedCases, r.AliasPassed, r.Failed, r.RequiresModel, r.Skipped)
		total.add(r)
	}
	fmt.Fprintf(out, "%-28s %8d %8d %10d %6d %14d %7d\n", "TOTAL", total.ObservedPassed, total.ObservedCases, total.AliasPassed, total.Failed, total.RequiresModel, total.Skipped)
	fmt.Fprintln(out, "observed results compare supplied six-dimension routing observations; this command does not run a model. Alias-pass is separate, and routing observations cannot pass output-quality cases.")
	for _, m := range summary.Mismatches {
		fmt.Fprintln(errOut, m)
	}
	if !summary.OK {
		fmt.Fprintf(errOut, "\nrun-skill-evals failed: %d deterministic mismatch(es)\n", len(summary.Mismatches))
		return 1
	}
	return 0
}

func writeJSON(w io.Writer, v any) int {
	if err := json.NewEncoder(w).Encode(v); err != nil {
		return 2
	}
	return 0
}

func catalog(root string, args []string, out, errOut io.Writer) int {
	check := false
	for _, a := range args {
		if a == "--check" {
			check = true
		} else {
			fmt.Fprintln(errOut, "legion-dev: unknown catalog flag", a)
			return 2
		}
	}
	if !check {
		fmt.Fprintln(errOut, "legion-dev: generation is read-only in Go port; use --check")
		return 2
	}
	// The development library is canonical during the Go port.
	report, err := skills.VerifyLibrary(filepath.Join(root, "skill-library"))
	if err != nil {
		fmt.Fprintln(errOut, "legion-dev: catalog drift:", err)
		return 1
	}
	libraryIDs, err := librarySkillIDs(filepath.Join(root, "skill-library", "library", "manifest.json"))
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if len(libraryIDs) != report.Skills {
		fmt.Fprintf(errOut, "legion-dev: canonical library manifest count mismatch: manifest=%d verified=%d\n", len(libraryIDs), report.Skills)
		return 1
	}
	commandIDs, err := skillIDs(filepath.Join(root, "skills"))
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if err := checkLocalCommands(commandIDs); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	fmt.Fprintf(out, "skill catalog: canonical library verified (%d skills, %d files); local commands verified (%d)\n", report.Skills, report.Files, len(commandIDs))
	return 0
}

var localCommandIDs = map[string]bool{
	"alchemist": true, "council": true, "debugger": true, "delivery": true,
	"dispatch": true, "gotchas": true, "oracle": true, "tasklist": true,
	"wake": true, "watchdog": true,
}

func checkLocalCommands(ids []string) error {
	if len(ids) != len(localCommandIDs) {
		return fmt.Errorf("legion-dev: local command catalog drift: want %d entries, found %d", len(localCommandIDs), len(ids))
	}
	for _, id := range ids {
		if !localCommandIDs[id] {
			return fmt.Errorf("legion-dev: unknown local command skill %q", id)
		}
	}
	return nil
}

func librarySkillIDs(name string) ([]string, error) {
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	var m struct {
		Skills []struct {
			ID string `json:"id"`
		} `json:"skills"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("%s: invalid JSON: %w", name, err)
	}
	ids := make([]string, 0, len(m.Skills))
	seen := make(map[string]bool, len(m.Skills))
	for _, s := range m.Skills {
		if s.ID == "" || seen[s.ID] {
			return nil, fmt.Errorf("%s: invalid or duplicate skill id %q", name, s.ID)
		}
		seen[s.ID] = true
		ids = append(ids, s.ID)
	}
	sort.Strings(ids)
	return ids, nil
}

func skillIDs(dir string) ([]string, error) {
	es, e := os.ReadDir(dir)
	if e != nil {
		return nil, e
	}
	var ids []string
	for _, x := range es {
		if x.IsDir() {
			if _, e := os.Stat(filepath.Join(dir, x.Name(), "SKILL.md")); e == nil {
				ids = append(ids, x.Name())
			}
		}
	}
	sort.Strings(ids)
	return ids, nil
}

func dependencies(root string, out, errOut io.Writer) int {
	base := filepath.Join(root, "skill-library", "library")
	domains, e := os.ReadDir(base)
	if e != nil {
		fmt.Fprintln(errOut, e)
		return 1
	}
	tree, e := skills.ReadDocTree(base)
	if e != nil {
		fmt.Fprintln(errOut, e)
		return 1
	}
	checked := 0
	var problems []string
	for _, d := range domains {
		if !d.IsDir() {
			continue
		}
		ss, e := os.ReadDir(filepath.Join(base, d.Name()))
		if e != nil {
			fmt.Fprintln(errOut, e)
			return 1
		}
		for _, s := range ss {
			if !s.IsDir() {
				continue
			}
			p := filepath.Join(base, d.Name(), s.Name(), "dependencies.json")
			b, e := os.ReadFile(p)
			if errors.Is(e, os.ErrNotExist) {
				continue
			}
			if e != nil {
				fmt.Fprintln(errOut, e)
				return 1
			}
			var v map[string]json.RawMessage
			if json.Unmarshal(b, &v) != nil || v == nil {
				fmt.Fprintf(errOut, "legion-dev: invalid dependency declaration %s\n", p)
				return 1
			}
			for key := range v {
				if key != "schemaVersion" && key != "kind" && key != "resources" {
					fmt.Fprintf(errOut, "legion-dev: unknown dependency field %s\n", key)
					return 1
				}
			}
			if raw, ok := v["schemaVersion"]; ok {
				var version int
				if json.Unmarshal(raw, &version) != nil || version != 1 {
					fmt.Fprintf(errOut, "legion-dev: unsupported dependency schemaVersion %s in %s\n", strings.TrimSpace(string(raw)), p)
					return 1
				}
			}
			var kind string
			if json.Unmarshal(v["kind"], &kind) != nil || kind != "legion-skill-dependencies" {
				fmt.Fprintf(errOut, "legion-dev: unsupported dependency declaration %s\n", p)
				return 1
			}
			var resources []dependencyResource
			if raw, ok := v["resources"]; ok {
				if json.Unmarshal(raw, &resources) != nil || resources == nil {
					fmt.Fprintf(errOut, "legion-dev: resources must be an array %s\n", p)
					return 1
				}
			}
			found, err := dependencyProblems(base, tree, d.Name()+"/"+s.Name(), resources)
			if err != nil {
				fmt.Fprintln(errOut, err)
				return 1
			}
			problems = append(problems, found...)
			checked++
		}
	}
	if len(problems) > 0 {
		for _, p := range problems {
			fmt.Fprintln(errOut, "legion-dev:", p)
		}
		return 1
	}
	fmt.Fprintf(out, "dependency closure: checked %d declarations\n", checked)
	return 0
}
