package legioncli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Orthic-Labs/legion/internal/audit"
)

// ordinaryArgs reads `<run> [--name value]...` for the review subcommands.
func ordinaryArgs(cmd string, args []string, errOut io.Writer, many ...string) (run string, flags map[string][]string, code int) {
	flags = map[string][]string{}
	allowed := map[string]bool{}
	for _, name := range many {
		allowed[name] = true
	}
	for i := 0; i < len(args); i++ {
		name, value, hasValue := strings.Cut(args[i], "=")
		switch {
		case allowed[name]:
			if !hasValue {
				if i+1 >= len(args) {
					fmt.Fprintf(errOut, "legion audit %s: %s requires a value\n", cmd, name)
					return "", nil, 2
				}
				i++
				value = args[i]
			}
			if value == "" {
				fmt.Fprintf(errOut, "legion audit %s: %s requires a value\n", cmd, name)
				return "", nil, 2
			}
			flags[name] = append(flags[name], value)
		case strings.HasPrefix(args[i], "-"):
			fmt.Fprintf(errOut, "legion audit %s: unsupported option %q\n", cmd, args[i])
			return "", nil, 2
		case run == "":
			run = args[i]
		default:
			fmt.Fprintf(errOut, "legion audit %s: expected one run folder\n", cmd)
			return "", nil, 2
		}
	}
	if run == "" {
		fmt.Fprintf(errOut, "Usage: legion audit %s RUN_DIR\n", cmd)
		return "", nil, 2
	}
	run = abs(run)
	if !audit.IsOrdinaryRun(run) {
		fmt.Fprintf(errOut, "legion audit %s: %s is not an ordinary audit run (no facts.json of kind legion-audit-facts)\n", cmd, run)
		return "", nil, 2
	}
	return run, flags, 0
}

func runAuditUnits(args []string, out, errOut io.Writer) int {
	run, flags, code := ordinaryArgs("units", args, errOut, "--lens", "--sample", "--changed-from", "--resume", "--unit-files", "--unit-bytes", "--isolate-file", "--context-file", "--skill-dir", "--dependency-root")
	if code != 0 {
		return code
	}
	sample := 0
	if values := flags["--sample"]; len(values) > 0 {
		n, err := strconv.Atoi(values[len(values)-1])
		if err != nil || n < 1 {
			fmt.Fprintln(errOut, "legion audit units: --sample must be a positive number of files")
			return 2
		}
		sample = n
	}
	opts := audit.ReviewOptions{Lenses: flags["--lens"], Sample: sample, Isolate: flags["--isolate-file"], Context: flags["--context-file"]}
	previous := ""
	for name, values := range flags {
		if name == "--lens" || name == "--isolate-file" || name == "--context-file" {
			continue
		}
		if len(values) != 1 {
			fmt.Fprintln(errOut, "legion audit units: duplicate", name)
			return 2
		}
		switch name {
		case "--changed-from":
			opts.ChangedFrom = values[0]
		case "--resume":
			previous = abs(values[0])
		case "--skill-dir":
			opts.SkillDir = abs(values[0])
		case "--dependency-root":
			opts.DependencyRoot = abs(values[0])
		case "--unit-files", "--unit-bytes":
			n, err := strconv.Atoi(values[0])
			if err != nil || n < 1 {
				fmt.Fprintln(errOut, "legion audit units: expected a positive integer for", name)
				return 2
			}
			if name == "--unit-files" {
				opts.Limits.Files = n
			} else {
				opts.Limits.Bytes = int64(n)
			}
		}
	}
	opts.Previous = previous
	plan, err := audit.PlanReview(run, opts)
	if err != nil {
		fmt.Fprintln(errOut, "legion audit units:", err)
		return 2
	}
	resumed := 0
	if previous != "" {
		resumed, err = audit.ResumeReviews(run, previous)
		if err != nil {
			fmt.Fprintln(errOut, "legion audit units:", err)
			return 2
		}
	}
	return writeJSONExit(out, map[string]any{"schemaVersion": 1, "kind": "legion-audit-units", "resumed": resumed, "run": run, "units": filepath.Join(run, "units"), "invocations": filepath.Join(run, "invocations"), "plan": plan}, 0)
}

func runOrdinaryIngest(run, provider string, results []string, out, errOut io.Writer) int {
	summary := []map[string]any{}
	for _, path := range results {
		raw, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintln(errOut, "legion audit ingest:", err)
			return 1
		}
		record, err := audit.IngestLensResult(run, provider, raw)
		var refused *audit.RefusedResultError
		if errors.As(err, &refused) {
			fmt.Fprintf(errOut, "legion audit ingest: %s: %v\n", path, err)
			writeJSONExit(out, map[string]any{"schemaVersion": 1, "kind": "legion-audit-ingest", "run": run, "stored": false, "result": path, "lens": record.Lens, "unit": record.Unit, "rejected": refused.Rejected}, 2)
			return 2
		}
		if err != nil {
			fmt.Fprintf(errOut, "legion audit ingest: %s: %v\n", path, err)
			return 2
		}
		summary = append(summary, map[string]any{"result": path, "lens": record.Lens, "unit": record.Unit, "filesRead": len(record.Files), "accepted": len(record.Findings), "rejected": record.Rejected})
	}
	return writeJSONExit(out, map[string]any{"schemaVersion": 1, "kind": "legion-audit-ingest", "run": run, "results": summary}, 0)
}

func runAuditGroups(args []string, out, errOut io.Writer) int {
	run, flags, code := ordinaryArgs("groups", args, errOut, "--result")
	if code != 0 {
		return code
	}
	if paths := flags["--result"]; len(paths) > 1 {
		fmt.Fprintln(errOut, "legion audit groups accepts at most one --result <file>")
		return 2
	} else if len(paths) == 1 {
		raw, err := os.ReadFile(paths[0])
		if err == nil {
			err = audit.IngestGrouping(run, raw)
		}
		if err != nil {
			fmt.Fprintln(errOut, "legion audit groups:", err)
			return 2
		}
	}
	r, err := audit.ComputeOrdinaryRun(run)
	if err != nil {
		fmt.Fprintln(errOut, "legion audit groups:", err)
		return 2
	}
	doc := map[string]any{"schemaVersion": 1, "kind": "legion-audit-groups", "run": run, "filesDigest": r.Files.Digest, "groups": nonNilGroups(r.Groups)}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		fmt.Fprintln(errOut, "legion audit groups:", err)
		return 1
	}
	b = append(b, '\n')
	if err := audit.WriteOrdinaryGroups(run, b); err != nil {
		fmt.Fprintln(errOut, "legion audit groups:", err)
		return 1
	}
	_, err = out.Write(b)
	if err != nil {
		return 1
	}
	return 0
}

func nonNilGroups(in []audit.GroupStatus) []audit.GroupStatus {
	if in == nil {
		return []audit.GroupStatus{}
	}
	return in
}

func runAuditChallenge(args []string, out, errOut io.Writer) int {
	run, flags, code := ordinaryArgs("challenge", args, errOut, "--result")
	if code != 0 {
		return code
	}
	if len(flags["--result"]) != 1 {
		fmt.Fprintln(errOut, "legion audit challenge requires exactly one --result <file>")
		return 2
	}
	raw, err := os.ReadFile(flags["--result"][0])
	if err != nil {
		fmt.Fprintln(errOut, "legion audit challenge:", err)
		return 1
	}
	outcome, err := audit.IngestChallenge(run, raw)
	if err != nil {
		fmt.Fprintln(errOut, "legion audit challenge:", err)
		return 2
	}
	return writeJSONExit(out, map[string]any{"schemaVersion": 1, "kind": "legion-audit-challenge-ingest", "run": run, "recorded": outcome.Recorded, "rejected": outcome.Rejected}, 0)
}

func runAuditCauses(args []string, out, errOut io.Writer) int {
	run, flags, code := ordinaryArgs("causes", args, errOut, "--result")
	if code != 0 {
		return code
	}
	if len(flags["--result"]) != 1 {
		fmt.Fprintln(errOut, "legion audit causes requires exactly one --result <file>")
		return 2
	}
	raw, err := os.ReadFile(flags["--result"][0])
	if err != nil {
		fmt.Fprintln(errOut, "legion audit causes:", err)
		return 1
	}
	doc, err := audit.StoreCauseSummaries(run, raw)
	if err != nil {
		fmt.Fprintln(errOut, "legion audit causes:", err)
		return 2
	}
	return writeJSONExit(out, map[string]any{"schemaVersion": 1, "kind": "legion-audit-causes-ingest", "run": run, "causes": len(doc.Causes), "strengths": len(doc.Strengths)}, 0)
}

func runAuditReport(args []string, out, errOut io.Writer, jsonOut bool) int {
	run, _, code := ordinaryArgs("report", args, errOut)
	if code != 0 {
		return code
	}
	r, err := audit.WriteOrdinaryReport(run)
	if err != nil {
		fmt.Fprintln(errOut, "legion audit report:", err)
		return ordinaryIntegrity
	}
	if jsonOut {
		return writeJSONExit(out, map[string]any{"schemaVersion": 1, "kind": "legion-audit-report", "run": run, "verdict": r.Verdict, "wholeRepository": r.Whole, "files_in_accepted_packets": r.Reviewed, "of": r.Judged, "obligations": r.Obligations, "sampled": r.Sampled, "report": filepath.Join(run, "report.md")}, ordinaryExit(r.Verdict))
	}
	fmt.Fprintf(out, "verdict: %s\n%d of %d files in accepted packets\nreport: %s\n", r.Verdict, r.Reviewed, r.Judged, filepath.Join(run, "report.md"))
	return ordinaryExit(r.Verdict)
}
