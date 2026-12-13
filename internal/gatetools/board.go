package gatetools

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

var evidenceIST = time.FixedZone("IST", 5*3600+30*60)

var evidenceStages = []string{"check", "b", "build"}

type evidenceRefused string

func (e evidenceRefused) Error() string { return string(e) }

func evidenceStamp(epoch float64) string {
	sec := int64(epoch)
	nsec := int64((epoch - float64(sec)) * 1e9)
	t := time.Unix(sec, nsec).UTC()
	return fmt.Sprintf("%s IST (%s UTC)", t.In(evidenceIST).Format("02 Jan 15:04"), t.Format("15:04"))
}

func evidenceNeed(obj any, path string) (any, error) {
	cur := obj
	for _, key := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, evidenceRefused(fmt.Sprintf("the gate's output has no `%s`", path))
		}
		v, has := m[key]
		if !has || v == nil {
			return nil, evidenceRefused(fmt.Sprintf("the gate's output has no `%s`", path))
		}
		cur = v
	}
	return cur, nil
}

func evidenceFullSHA(repo, rev string) (string, error) {
	out, err := Git(repo, "rev-parse", "--verify", "--quiet", rev+"^{commit}")
	if err != nil {
		return "", evidenceRefused(fmt.Sprintf("`%s` is not a commit in %s", rev, repo))
	}
	return strings.TrimSpace(string(out)), nil
}

// EvidenceOptions are the arguments of lg-evidence.
type EvidenceOptions struct {
	GateJSON, Commit, Gate, GateSource, Task, Repo string
	CIRun, CIConclusion                            string
	Unresolved                                     []string
	Failed                                         bool
}

// RenderEvidence builds the evidence block; now is the write time in epoch seconds.
func RenderEvidence(a EvidenceOptions, now float64) (string, error) {
	text, err := ReadText(a.GateJSON)
	if err != nil {
		return "", err
	}
	parsed, err := ParseJSON(text)
	if err != nil {
		return "", err
	}
	data, _ := parsed.(map[string]any)
	if data == nil {
		return "", evidenceRefused("the gate's output is not an object")
	}
	commit, err := evidenceFullSHA(a.Repo, a.Commit)
	if err != nil {
		return "", err
	}
	ranRef, err := evidenceNeed(data, "commit")
	if err != nil {
		return "", err
	}
	ran, err := evidenceFullSHA(a.Repo, PyStr(ranRef))
	if err != nil {
		return "", err
	}
	if ran != commit {
		return "", evidenceRefused(fmt.Sprintf("the gate ran %s, not the submitted commit %s", ran, commit))
	}
	finalV, err := evidenceNeed(data, "final")
	if err != nil {
		return "", err
	}
	final := PyStr(finalV)
	if a.Failed && final == "pass" {
		return "", evidenceRefused("--failed was given but the gate's final is pass")
	}
	if !a.Failed && final != "pass" {
		return "", evidenceRefused(fmt.Sprintf("the gate's final is %s, not pass; use --failed to report a failure as a failure", final))
	}
	toV, err := evidenceNeed(data, "to")
	if err != nil {
		return "", err
	}
	to := PyStr(toV)
	countsV, err := evidenceNeed(data, "class_a.counts")
	if err != nil {
		return "", err
	}
	counts, _ := countsV.(map[string]any)
	for _, k := range []string{"ran", "cached", "failed", "total"} {
		if _, err := evidenceNeed(data, "class_a.counts."+k); err != nil {
			return "", err
		}
	}
	checksV, err := evidenceNeed(data, "class_a.checks")
	if err != nil {
		return "", err
	}
	checks, _ := checksV.([]any)
	for _, cv := range checks {
		c, _ := cv.(map[string]any)
		for _, k := range []string{"id", "status"} {
			if _, has := c[k]; !has {
				return "", evidenceRefused(fmt.Sprintf("a Class A check has no `%s`", k))
			}
		}
	}
	resultsV, err := evidenceNeed(data, "results")
	if err != nil {
		return "", err
	}
	results, _ := resultsV.([]any)
	for _, jv := range results {
		j, _ := jv.(map[string]any)
		for _, k := range []string{"id", "outcome", "started", "ended", "steps"} {
			if j[k] == nil {
				return "", evidenceRefused(fmt.Sprintf("a gate job has no `%s`", k))
			}
		}
		for _, sv := range ctList(j["steps"]) {
			s, _ := sv.(map[string]any)
			for _, k := range []string{"cmd", "status"} {
				if _, has := s[k]; !has {
					return "", evidenceRefused(fmt.Sprintf("a step of job %s has no `%s`", PyStr(j["id"]), k))
				}
			}
		}
	}
	digestBytes, err := os.ReadFile(a.Gate)
	if err != nil {
		return "", evidenceRefused(fmt.Sprintf("the gate binary %s cannot be read", a.Gate))
	}
	digest := SHA256Hex(digestBytes)

	head := "pass"
	if final != "pass" {
		head = "FAILED"
	}
	out := []string{fmt.Sprintf("**Evidence (lg-evidence), written %s. Gate result: %s.**", evidenceStamp(now), head), ""}
	out = append(out, "- **Task:** "+a.Task)
	out = append(out, fmt.Sprintf("- **Source commit:** `%s`", commit))
	stepsFrom := "not stated"
	if v, has := data["steps_from"]; has {
		stepsFrom = PyStr(v)
	}
	out = append(out, fmt.Sprintf("- **Gate:** binary SHA-256 `%s`, built from `%s`; steps from %s; run to `%s`.", digest, a.GateSource, stepsFrom, to))
	if a.CIRun != "" {
		conclusion := a.CIConclusion
		if conclusion == "" {
			conclusion = "conclusion not given"
		}
		out = append(out, fmt.Sprintf("- **CI:** run %s, %s.", a.CIRun, conclusion))
	}
	out = append(out, "")
	classA := ctMap(data["class_a"])
	seconds := ""
	if v, has := classA["seconds"]; has {
		seconds = fmt.Sprintf(", %.1f s", ctNumOr(v, 0))
	}
	statusV, err := evidenceNeed(data, "class_a.status")
	if err != nil {
		return "", err
	}
	out = append(out, fmt.Sprintf("**Class A:** %s. %d of %d ran, %d cached, %d failed%s.",
		PyStr(statusV), ctIntOf(counts["ran"]), ctIntOf(counts["total"]), ctIntOf(counts["cached"]), ctIntOf(counts["failed"]), seconds))
	for _, cv := range checks {
		c := ctMap(cv)
		var extra []string
		if v := c["seconds"]; v != nil {
			extra = append(extra, fmt.Sprintf("%.1f s", ctNumOr(v, 0)))
		}
		if Truthy(c["why"]) {
			extra = append(extra, PyStr(c["why"]))
		}
		suffix := ""
		if len(extra) > 0 {
			suffix = " (" + strings.Join(extra, ", ") + ")"
		}
		out = append(out, fmt.Sprintf("- `%s`: %s%s", PyStr(c["id"]), PyStr(c["status"]), suffix))
	}
	out = append(out, "")
	if len(results) > 0 {
		for _, jv := range results {
			j := ctMap(jv)
			compiled := 0
			for _, sv := range ctList(j["steps"]) {
				compiled += ctIntOf(ctMap(ctMap(sv)["cache"])["compiled"])
			}
			started, ended := ctNumOr(j["started"], 0), ctNumOr(j["ended"], 0)
			out = append(out, fmt.Sprintf("**Job `%s`:** %s, %s to %s, %.1f s, %d crates compiled.",
				PyStr(j["id"]), PyStr(j["outcome"]), evidenceStamp(started), evidenceStamp(ended), ended-started, compiled))
			for _, sv := range ctList(j["steps"]) {
				s := ctMap(sv)
				cache := ctMap(s["cache"])
				note := ""
				if len(cache) > 0 {
					note = fmt.Sprintf(" (compiled %s, reused %s)", pyOrNone(cache["compiled"]), pyOrNone(cache["reused"]))
				}
				out = append(out, fmt.Sprintf("- %s: `%s`%s", PyStr(s["status"]), PyStr(s["cmd"]), note))
			}
			out = append(out, "")
		}
	}
	var skipped []string
	for _, cv := range checks {
		c := ctMap(cv)
		if c["status"] == any("cached") {
			skipped = append(skipped, fmt.Sprintf("`%s` cached: its result is reused from an earlier run on the same inputs", PyStr(c["id"])))
		}
	}
	for i, s := range evidenceStages {
		if s == to {
			for _, later := range evidenceStages[i+1:] {
				skipped = append(skipped, fmt.Sprintf("stage `%s` not run (the run stopped at `%s`)", later, to))
			}
		}
	}
	skippedText := "nothing"
	if len(skipped) > 0 {
		skippedText = strings.Join(skipped, "; ")
	}
	out = append(out, "**Skipped or not run:** "+skippedText+".")
	unresolved := append([]string{}, a.Unresolved...)
	if a.CIRun == "" {
		unresolved = append(unresolved, "no CI run is named")
	}
	unresolvedText := "nothing"
	if len(unresolved) > 0 {
		unresolvedText = strings.Join(unresolved, "; ")
	}
	out = append(out, "**Unresolved:** "+unresolvedText+".")
	return strings.Join(out, "\n") + "\n", nil
}

func pyOrNone(v any) string { return PyStr(v) }

// BoardEvidence is `legion-dev board-evidence`, the port of scripts/board/lg_evidence.py.
func BoardEvidence(repo string, args []string, out, errOut io.Writer) int {
	a := EvidenceOptions{Repo: repo}
	required := map[string]*string{
		"--gate-json": &a.GateJSON, "--commit": &a.Commit, "--gate": &a.Gate, "--gate-source": &a.GateSource, "--task": &a.Task,
	}
	seen := map[string]bool{}
	for i := 0; i < len(args); i++ {
		flag := args[i]
		if flag == "--failed" {
			a.Failed = true
			continue
		}
		if i+1 >= len(args) {
			fmt.Fprintf(errOut, "board-evidence: %s expects an argument\n", flag)
			return 2
		}
		i++
		val := args[i]
		if dst, ok := required[flag]; ok {
			*dst = val
			seen[flag] = true
			continue
		}
		switch flag {
		case "--ci-run":
			a.CIRun = val
		case "--ci-conclusion":
			a.CIConclusion = val
		case "--unresolved":
			a.Unresolved = append(a.Unresolved, val)
		default:
			fmt.Fprintf(errOut, "board-evidence: unrecognized arguments: %s\n", flag)
			return 2
		}
	}
	for flag := range required {
		if !seen[flag] {
			fmt.Fprintf(errOut, "board-evidence: the following arguments are required: %s\n", flag)
			return 2
		}
	}
	text, err := RenderEvidence(a, float64(time.Now().UnixNano())/1e9)
	if err != nil {
		fmt.Fprintf(errOut, "lg-evidence: refused: %s\n", err)
		return 2
	}
	fmt.Fprint(out, text)
	return 0
}
