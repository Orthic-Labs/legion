package lgtask

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Orthic-Labs/legion/internal/evidence"
	"github.com/Orthic-Labs/legion/internal/ladder"
	"github.com/Orthic-Labs/legion/internal/lifecycle"
)

const logReadLimit = 512 << 10

type critLine struct {
	ID       string
	Baseline string
	Latest   string
	Text     string
}

func (c critLine) String() string {
	text := []rune(c.Text)
	if len(text) > 60 {
		text = text[:60]
	}
	return fmt.Sprintf("%s: %s -> %s  %s", c.ID, c.Baseline, c.Latest, string(text))
}

func (c critLine) Map() map[string]any {
	return map[string]any{"id": c.ID, "baseline": c.Baseline, "latest": c.Latest, "text": c.Text}
}

func critCommandSHA(c lifecycle.Criterion) string {
	cmd := lifecycle.CritString(c, "cmd")
	if cmd == "" {
		cmd = "manual"
	}
	return evidence.CommandSHA(cmd)
}

func (e *Env) criterionLines(st *lifecycle.Store, task *lifecycle.Task, tree string) []critLine {
	base := evidence.LatestEntries(e.ctx(), st.S.DB, evidence.EntryCriterion, task.ID, evidence.PhaseBaseline)
	latest := evidence.LatestEntries(e.ctx(), st.S.DB, evidence.EntryCriterion, task.ID, evidence.PhaseVerify)
	out := make([]critLine, 0, len(task.Criteria))
	for _, c := range task.Criteria {
		id := lifecycle.CritString(c, "id")
		line := critLine{ID: id, Baseline: evidence.ResultNotRun, Latest: evidence.ResultNotRun, Text: lifecycle.CritString(c, "text")}
		if b, ok := base[id]; ok && b.CommandSHA == critCommandSHA(c) {
			line.Baseline = b.Result
		}
		switch got, ok := latest[id]; {
		case lifecycle.CritString(c, "cmd") == "":
			if lifecycle.CritConfirmed(c) {
				line.Latest = evidence.ResultPass
			}
		case ok && got.InputsSHA == tree && got.CommandSHA == critCommandSHA(c):
			line.Latest = got.Result
		}
		out = append(out, line)
	}
	return out
}

func critLinesJSON(lines []critLine) []any {
	out := make([]any, len(lines))
	for i, l := range lines {
		out[i] = l.Map()
	}
	return out
}

func (e *Env) printCriterionLines(lines []critLine) {
	for _, l := range lines {
		e.outln(l.String())
	}
}

func logText(proj, path string) string {
	if path == "" {
		return ""
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(proj, filepath.FromSlash(path))
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	raw, _ := io.ReadAll(io.LimitReader(f, logReadLimit))
	return string(raw)
}

type runOutcome struct {
	Result string
	Exit   *int
	Reason string
}

func harnessExit(code int) bool { return code == 124 || code == 126 || code == 127 || code < 0 }

func outcomeOfRun(code int, output string) runOutcome {
	switch {
	case code < 0:
		return runOutcome{Result: evidence.ResultBlocked, Reason: "the command could not be started"}
	case harnessExit(code):
		return runOutcome{Result: evidence.ResultBlocked, Exit: &code, Reason: fmt.Sprintf("exit %d: the command did not run to a verdict", code)}
	case code != 0:
		return runOutcome{Result: evidence.ResultFail, Exit: &code, Reason: fmt.Sprintf("exit %d", code)}
	case evidence.NoTestsRan(output):
		return runOutcome{Result: evidence.ResultNotRun, Exit: &code, Reason: "the command ran no test"}
	}
	return runOutcome{Result: evidence.ResultPass, Exit: &code}
}

func critOutcomeOf(proj string, c lifecycle.Criterion, details map[string]ladder.Detail, rungs ladder.RungSet) runOutcome {
	id := lifecycle.CritString(c, "id")
	if lifecycle.CritString(c, "cmd") == "" {
		if lifecycle.CritConfirmed(c) {
			return runOutcome{Result: evidence.ResultPass, Reason: "confirmed by the owner"}
		}
		return runOutcome{Result: evidence.ResultNotRun, Reason: "manual; not confirmed"}
	}
	for name, det := range details {
		for _, cmd := range det.Commands {
			if cmd.Name == id {
				changed := rungs[name].Result == "not-run" && rungs[name].ReasonText() == "changed-during-run"
				return outcomeOfEntry(entryRun{Ran: true, Changed: changed, Code: cmd.Code, Output: logText(proj, cmd.Log)})
			}
		}
		for _, b := range det.Blocked {
			if b[0] == id {
				return runOutcome{Result: evidence.ResultBlocked, Reason: b[1]}
			}
		}
	}
	return runOutcome{Result: evidence.ResultNotRun, Reason: "not started"}
}

func criteriaOutcomes(proj string, task *lifecycle.Task, details map[string]ladder.Detail, rungs ladder.RungSet) map[string]runOutcome {
	out := map[string]runOutcome{}
	for _, c := range task.Criteria {
		out[lifecycle.CritString(c, "id")] = critOutcomeOf(proj, c, details, rungs)
	}
	return out
}

func (e *Env) proveCriteria(proj string, cfg map[string]any, task *lifecycle.Task, tree string, outcomes map[string]runOutcome) {
	for _, c := range task.Criteria {
		id := lifecycle.CritString(c, "id")
		if o := outcomes[id]; lifecycle.CritString(c, "cmd") != "" && o.Result == evidence.ResultNotRun && o.Exit == nil {
			outcomes[id] = e.baselineOutcome(proj, cfg, c, tree)
		}
	}
}

func unprovenCommands(task *lifecycle.Task, outcomes map[string]runOutcome) (failed, open []string) {
	for _, c := range task.Criteria {
		id := lifecycle.CritString(c, "id")
		o := outcomes[id]
		if lifecycle.CritString(c, "cmd") == "" || o.Result == evidence.ResultPass {
			continue
		}
		text := id + " (" + o.Result
		if o.Reason != "" {
			text += ": " + o.Reason
		}
		text += ")"
		if o.Result == evidence.ResultFail {
			failed = append(failed, text)
			continue
		}
		open = append(open, text)
	}
	return failed, open
}

func criteriaTarget(target, why string, task *lifecycle.Task, outcomes map[string]runOutcome) (string, string) {
	if target != "verified" {
		return target, why
	}
	failed, open := unprovenCommands(task, outcomes)
	switch {
	case len(failed) > 0:
		return "failed", "criterion failed: " + strings.Join(append(failed, open...), ", ")
	case len(open) > 0:
		return "active", "criterion not proven: " + strings.Join(open, ", ")
	}
	return target, why
}

func (e *Env) recordCriteria(st *lifecycle.Store, task *lifecycle.Task, rec evidence.Record, outcomes map[string]runOutcome) {
	for _, c := range task.Criteria {
		id := lifecycle.CritString(c, "id")
		o := outcomes[id]
		if err := evidence.InsertEntry(st, evidence.Entry{
			EvidenceID: rec.ID, Owner: task.ID, Kind: evidence.EntryCriterion, Name: id, Phase: evidence.PhaseVerify,
			CommandSHA: critCommandSHA(c), Result: o.Result, Exit: o.Exit, Reason: o.Reason, InputsSHA: rec.Tree, TS: e.now().Unix(),
		}); err != nil {
			e.errf(verifyProg, "criterion %s was not recorded: %s", id, err)
		}
	}
}

func baselineNote(o runOutcome, declared bool) string {
	switch {
	case declared && o.Exit != nil && harnessExit(*o.Exit):
		return fmt.Sprintf(" (a failure was declared, but exit %d is the command not running, not the declared failure)", *o.Exit)
	case declared && o.Result == evidence.ResultFail:
		return " (expected)"
	case declared:
		return " (a failure was declared; the result was " + o.Result + ")"
	case o.Reason != "" && o.Result != evidence.ResultFail:
		return " (" + o.Reason + ")"
	}
	return ""
}

func unknownCriteria(task *lifecycle.Task, ids []string) []string {
	var bad []string
	for _, id := range ids {
		if !slices.ContainsFunc(task.Criteria, func(c lifecycle.Criterion) bool { return lifecycle.CritString(c, "id") == id }) {
			bad = append(bad, id)
		}
	}
	return bad
}

func (e *Env) baselineOutcome(proj string, cfg map[string]any, c lifecycle.Criterion, tree string) runOutcome {
	cmd := lifecycle.CritString(c, "cmd")
	if cmd == "" {
		return critOutcomeOf(proj, c, nil, nil)
	}
	return outcomeOfEntry(e.runEntry(proj, cfg, ladder.Entry{Name: lifecycle.CritString(c, "id"), Cmd: cmd, Rung: 2, Compiles: true, Criterion: true}, tree))
}

func (e *Env) verifyBaseline(proj string, cfg map[string]any, expect []string, asJSON bool) int {
	lenv := e.ladderEnv()
	st, err := e.openRepo(proj, "lg-verify")
	if err != nil {
		e.errf(verifyProg, "%s", err)
		return 1
	}
	defer st.Close()
	task, _ := st.ActiveTask()
	if task == nil || task.Implicit || len(task.Criteria) == 0 {
		e.errf(verifyProg, "--baseline needs an active task with acceptance criteria; create one with legion task new")
		return 1
	}
	if bad := unknownCriteria(task, expect); len(bad) > 0 {
		e.errf(verifyProg, "--expect-fail names unknown criteria of %s: %s", task.ID, strings.Join(bad, ", "))
		return exitUsage
	}
	if lenv.HeadSHA(proj) == "" {
		e.errf(verifyProg, "%s is not a git repository with a commit", proj)
		return 3
	}
	tree := lenv.WorktreeTree(proj, ladder.IgnoreList(cfg))
	var report []any
	for _, c := range task.Criteria {
		id := lifecycle.CritString(c, "id")
		o := e.baselineOutcome(proj, cfg, c, tree)
		declared := slices.Contains(expect, id)
		expected := declared && o.Result == evidence.ResultFail && o.Exit != nil
		if err := evidence.InsertEntry(st, evidence.Entry{
			Owner: task.ID, Kind: evidence.EntryCriterion, Name: id, Phase: evidence.PhaseBaseline, CommandSHA: critCommandSHA(c),
			Result: o.Result, Exit: o.Exit, Reason: o.Reason, InputsSHA: tree, ExpectedFail: expected, TS: e.now().Unix(),
		}); err != nil {
			e.errf(verifyProg, "%s", err)
			return 1
		}
		var exit any
		if o.Exit != nil {
			exit = *o.Exit
		}
		report = append(report, map[string]any{"criterion": id, "result": o.Result, "exit": exit, "reason": o.Reason, "expected_fail": expected})
		if !asJSON {
			e.outln(id + ": " + o.Result + baselineNote(o, declared))
		}
	}
	if asJSON {
		e.outln(sortedJSON(map[string]any{"task": task.ID, "tree": tree, "results": report}))
		return 0
	}
	e.out("baseline recorded for %s (starting evidence only; nothing is enforced)\n", task.ID)
	return 0
}
