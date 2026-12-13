package legioncli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// findingsRequired are the fields every stored finding snapshot carries
// (store.rs REQUIRED_FIELDS).
var findingsRequired = []string{"schemaVersion", "id", "repositoryId", "scopeId", "auditGeneration", "linkedGraphGeneration", "severity", "category", "title", "evidenceLoci", "confidence", "status", "firstSeenGeneration", "lastSeenGeneration", "firstSeenAt", "lastSeenAt", "provenance"}

type findingsArgs struct {
	action, id, repo, root       string
	active                       bool
	generation, evidence, run    string
	authority, reason, successor string
}

func parseFindingsArgs(args []string, errOut io.Writer) (findingsArgs, int) {
	var a findingsArgs
	fail := func(format string, v ...any) (findingsArgs, int) {
		fmt.Fprintf(errOut, "legion audit findings: "+format+"\n", v...)
		return findingsArgs{}, 2
	}
	var positional []string
	seen := map[string]bool{}
	for i := 0; i < len(args); i++ {
		name, value, hasValue := strings.Cut(args[i], "=")
		switch name {
		case "--active":
			a.active = true
		case "--repo", "--generation", "--evidence", "--run", "--authority", "--reason", "--by":
			if seen[name] {
				return fail("duplicate option %q", name)
			}
			seen[name] = true
			if !hasValue {
				if i+1 >= len(args) {
					return fail("%s requires a value", name)
				}
				i++
				value = args[i]
			}
			if value == "" {
				return fail("%s requires a value", name)
			}
			switch name {
			case "--repo":
				a.repo = value
			case "--generation":
				a.generation = value
			case "--evidence":
				a.evidence = value
			case "--run":
				a.run = value
			case "--authority":
				a.authority = value
			case "--reason":
				a.reason = value
			case "--by":
				a.successor = value
			}
		default:
			if strings.HasPrefix(args[i], "-") {
				return fail("unsupported option %q", args[i])
			}
			positional = append(positional, args[i])
		}
	}
	if len(positional) == 0 {
		return fail("expected an action: list, resolve, dismiss, reopen or supersede")
	}
	a.action, positional = positional[0], positional[1:]
	if a.action == "list" {
		if len(positional) > 1 {
			return fail("findings list takes at most one repository root")
		}
		if len(positional) == 1 {
			a.root = positional[0]
		}
		if a.root != "" && a.repo != "" {
			return fail("findings takes the repository root either positionally (list only) or with --repo, not both")
		}
	} else {
		if len(positional) > 1 {
			return fail("findings takes an action and at most one finding id")
		}
		if len(positional) == 1 {
			a.id = positional[0]
		}
	}
	return a, 0
}

// runAuditFindings is the finding-store lifecycle over
// <repo>/.audit/audit/findings.jsonl: list, reopen, an attributed dismissal and
// evidence-bound resolve. The store is append-only; the last snapshot per id
// wins. A finding is never marked fixed without gate-verified evidence.
func runAuditFindings(args []string, out, errOut io.Writer, jsonOut bool) int {
	a, code := parseFindingsArgs(args, errOut)
	if code != 0 {
		return code
	}
	repoArg := firstNonEmpty(a.repo, a.root, ".")
	repo, err := filepath.EvalSymlinks(abs(repoArg))
	if err != nil {
		fmt.Fprintln(errOut, "legion audit findings:", err)
		return 1
	}
	store := filepath.Join(repo, ".audit", "audit", "findings.jsonl")
	snapshots, err := readFindingSnapshots(store)
	if err != nil {
		fmt.Fprintln(errOut, "legion audit findings:", err)
		return 2
	}
	now := time.Now().UTC().Format(time.RFC3339)
	var updated []map[string]any
	var final map[string]any
	switch a.action {
	case "list":
		current := foldFindingSnapshots(snapshots)
		listed := make([]any, 0, len(current))
		for _, record := range current {
			if a.active && record["status"] != "open" {
				continue
			}
			listed = append(listed, record)
		}
		return writeJSONExit(out, map[string]any{"schemaVersion": 1, "kind": "audit-finding-list", "store": store, "active": a.active, "count": len(listed), "findings": listed}, 0)
	case "reopen":
		prior := currentFinding(snapshots, a.id)
		if a.id == "" || prior == nil {
			fmt.Fprintf(errOut, "legion audit findings: unknown finding: %s\n", a.id)
			return 2
		}
		next := cloneFinding(prior)
		next["status"], next["resolvedGeneration"], next["resolvedAt"], next["lastSeenAt"] = "open", nil, nil, now
		updated, final = []map[string]any{next}, next
	case "dismiss":
		prior := currentFinding(snapshots, a.id)
		if a.id == "" || prior == nil {
			fmt.Fprintf(errOut, "legion audit findings: unknown finding: %s\n", a.id)
			return 2
		}
		if strings.TrimSpace(a.authority) == "" || strings.TrimSpace(a.reason) == "" {
			fmt.Fprintln(errOut, "legion audit findings: a dismissal needs an authority and a reason; without resolution evidence a finding is never resolved")
			return 2
		}
		next := cloneFinding(prior)
		next["status"] = "dismissed"
		next["dismissal"] = map[string]any{"authority": a.authority, "reason": a.reason, "at": now}
		next["resolvedAt"] = now
		if err := validateFindingSnapshot(next); err != nil {
			fmt.Fprintln(errOut, "legion audit findings:", err)
			return 2
		}
		next["lastSeenAt"] = firstNonEmpty(textOf(prior["lastSeenAt"]), now)
		updated, final = []map[string]any{next}, next
	case "resolve":
		if a.id == "" || currentFinding(snapshots, a.id) == nil {
			fmt.Fprintf(errOut, "legion audit findings: unknown finding: %s\n", a.id)
			return 2
		}
		if a.evidence == "" || a.run == "" {
			fmt.Fprintln(errOut, "legion audit findings: resolve requires ResolutionEvidence; otherwise dismiss with an authority and reason")
			return 2
		}
		// Verified-fixed needs a run the gate accepts. The Go gate has no eligible
		// verdict until assurance obligations are frozen, so resolve fails closed.
		var gate bytes.Buffer
		if runAuditGate([]string{"--run", a.run}, &gate, io.Discard, true); !gateEligibleOutput(gate.Bytes()) {
			fmt.Fprintln(errOut, "legion audit findings: resolution evidence rejected: the run was not verified by the gate")
			return 2
		}
		fmt.Fprintln(errOut, "legion audit findings: resolution evidence validation is not ported to the Go build; nothing was resolved")
		return 2
	case "supersede":
		fmt.Fprintln(errOut, "legion audit findings: supersede is not ported to the Go build; nothing was changed")
		return 2
	default:
		fmt.Fprintf(errOut, "legion audit findings: unknown findings action: %s (expected list, resolve, dismiss, reopen or supersede)\n", a.action)
		return 2
	}
	if err := appendFindingSnapshots(store, updated); err != nil {
		fmt.Fprintln(errOut, "legion audit findings:", err)
		return 1
	}
	return writeJSONExit(out, map[string]any{"schemaVersion": 1, "kind": "audit-finding-update", "action": a.action, "store": store, "finding": final}, 0)
}

func gateEligibleOutput(raw []byte) bool {
	var doc struct {
		Verdict string `json:"verdict"`
	}
	return json.Unmarshal(raw, &doc) == nil && doc.Verdict == "eligible"
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func textOf(v any) string {
	s, _ := v.(string)
	return s
}

func cloneFinding(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func readFindingSnapshots(path string) ([]map[string]any, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<20 {
		return nil, fmt.Errorf("cannot read %s: not a bounded regular file", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}
	defer f.Close()
	var out []map[string]any
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64<<10), 4<<20)
	for n := 1; scanner.Scan(); n++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		dec := json.NewDecoder(strings.NewReader(line))
		dec.UseNumber()
		var record map[string]any
		if err := dec.Decode(&record); err != nil || record == nil {
			return nil, fmt.Errorf("corrupt JSONL at %s:%d", path, n)
		}
		out = append(out, record)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}
	return out, nil
}

// foldFindingSnapshots keeps the last snapshot per id in first-seen order.
func foldFindingSnapshots(snapshots []map[string]any) []map[string]any {
	order := []string{}
	latest := map[string]map[string]any{}
	for _, record := range snapshots {
		id := textOf(record["id"])
		if id == "" {
			continue
		}
		if _, ok := latest[id]; !ok {
			order = append(order, id)
		}
		latest[id] = record
	}
	out := make([]map[string]any, 0, len(order))
	for _, id := range order {
		out = append(out, latest[id])
	}
	return out
}

func currentFinding(snapshots []map[string]any, id string) map[string]any {
	for i := len(snapshots) - 1; i >= 0; i-- {
		if id != "" && textOf(snapshots[i]["id"]) == id {
			return snapshots[i]
		}
	}
	return nil
}

func validateFindingSnapshot(record map[string]any) error {
	for _, key := range findingsRequired {
		if _, ok := record[key]; !ok {
			return fmt.Errorf("finding record missing required field: %s", key)
		}
	}
	if n, ok := record["schemaVersion"].(json.Number); !ok || n.String() != "1" {
		return fmt.Errorf("unexpected schemaVersion: %v", record["schemaVersion"])
	}
	if textOf(record["id"]) == "" {
		return errors.New("finding record id must be a non-empty string")
	}
	switch record["status"] {
	case "open", "resolved", "dismissed", "superseded":
	default:
		return fmt.Errorf("invalid status: %v", record["status"])
	}
	loci, ok := record["evidenceLoci"].([]any)
	if !ok || len(loci) == 0 {
		return errors.New("evidenceLoci must be a non-empty list")
	}
	for _, raw := range loci {
		locus, ok := raw.(map[string]any)
		if !ok {
			return errors.New("evidence locus must be an object")
		}
		if textOf(locus["path"]) == "" {
			return errors.New("evidence locus requires non-empty path")
		}
		start, startOK := jsonInt(locus["startLine"])
		end, endOK := jsonInt(locus["endLine"])
		if !startOK || start < 1 || !endOK || end < start {
			return errors.New("evidence locus requires endLine >= startLine >= 1")
		}
	}
	return nil
}

func jsonInt(v any) (int64, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	i, err := strconv.ParseInt(n.String(), 10, 64)
	return i, err == nil
}

func appendFindingSnapshots(path string, snapshots []map[string]any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("cannot create %s: %w", filepath.Dir(path), err)
	}
	var buf bytes.Buffer
	for _, snapshot := range snapshots {
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(snapshot); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("cannot open %s: %w", path, err)
	}
	_, werr := f.Write(buf.Bytes())
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	return cerr
}
