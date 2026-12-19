package lgtask

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Orthic-Labs/legion/internal/evidence"
	"github.com/Orthic-Labs/legion/internal/ladder"
	"github.com/Orthic-Labs/legion/internal/lifecycle"
	"github.com/Orthic-Labs/legion/internal/planstate"
	"github.com/Orthic-Labs/legion/internal/state"
)

const (
	exitUsage   = 2
	exitOwner   = 6
	exitRefused = 1
)

type entryRun struct {
	Ran     bool
	Changed bool
	Code    int
	Why     string
	Output  string
	Failed  string
}

const changedReason = "the tree changed while the command ran"

func outcomeOfEntry(run entryRun) runOutcome {
	if !run.Ran {
		return runOutcome{Result: evidence.ResultBlocked, Reason: run.Why}
	}
	out := outcomeOfRun(run.Code, run.Output)
	if run.Changed && out.Result == evidence.ResultPass {
		return runOutcome{Result: evidence.ResultNotRun, Exit: out.Exit, Reason: changedReason}
	}
	return out
}

func (e *Env) runEntry(proj string, cfg map[string]any, en ladder.Entry, tree string) entryRun {
	if ok, why := ladder.CanStart(cfg, proj, en); !ok {
		return entryRun{Why: why}
	}
	rung, det := ladder.RunEntries(e.ladderEnv(), proj, cfg, []ladder.Entry{en}, "R2", tree)
	if len(det.Commands) == 0 {
		return entryRun{Why: "not started"}
	}
	run := entryRun{Ran: true, Code: det.Commands[0].Code, Output: logText(proj, det.Commands[0].Log)}
	run.Changed = rung.Result == "not-run" && rung.ReasonText() == "changed-during-run"
	if len(det.FailedOutput) > 0 {
		run.Failed = det.FailedOutput[0][1]
	}
	return run
}

func guardValue(ctx context.Context, s *state.Store, key string) string {
	row, err := s.One(ctx, "SELECT value FROM guards WHERE key = ?", key)
	if err != nil || row == nil {
		return ""
	}
	return row.Str("value")
}

func planChanged(proj string, doc planstate.Doc) bool {
	raw, err := os.ReadFile(filepath.Join(proj, filepath.FromSlash(doc.Plan)))
	if err != nil {
		return true
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]) != doc.SHA256
}

func heavyOf(cfg map[string]any) func(string) bool {
	return func(cmd string) bool { return ladder.IsExpensive(cfg, cmd) }
}

func sliceProofs(ctx context.Context, s *state.Store, doc planstate.Doc) planstate.Proofs {
	out := planstate.Proofs{}
	for id, row := range evidence.LatestEntries(ctx, s.DB, evidence.EntrySlice, doc.Plan, evidence.PhaseVerify) {
		out[id] = planstate.Proof{Result: row.Result, CommandSHA: row.CommandSHA, InputsSHA: row.InputsSHA, Stale: row.Stale}
	}
	return out
}

func (e *Env) sliceStates(proj string, cfg map[string]any, s *state.Store, doc planstate.Doc) []planstate.SliceState {
	return planstate.Derive(doc, sliceProofs(e.ctx(), s, doc), heavyOf(cfg), planstate.Inputs(proj, doc))
}

func stateLines(states []planstate.SliceState) []string {
	out := make([]string, len(states))
	for i, st := range states {
		out[i] = fmt.Sprintf("%s %s: %s", st.ID, st.State, st.Reason)
	}
	return out
}

func readyLine(states []planstate.SliceState) string {
	if len(planstate.IDs(states, planstate.Proven)) == len(states) {
		return "all slices proven"
	}
	ready := planstate.IDs(states, planstate.Ready)
	if len(ready) == 0 {
		return "ready now: none"
	}
	return "ready now: " + strings.Join(ready, ", ")
}

func outsideText(doc planstate.Doc, states []planstate.SliceState, outside []string) string {
	byID := planstate.ByID(states)
	parts := make([]string, len(outside))
	for i, id := range outside {
		dep, _ := doc.Slice(id)
		how := "legion verify --slice " + id
		if dep.Manual {
			how += " --confirm, by the owner"
		}
		parts[i] = fmt.Sprintf("%s has no current pass (%s; %s)", id, byID[id].State, how)
	}
	return strings.Join(parts, ", ")
}

func boundaryOnly(proj string, cfg map[string]any, doc planstate.Doc, states []planstate.SliceState, id string) (string, bool) {
	dep, ok := doc.Slice(id)
	if !ok || dep.Manual || planstate.ByID(states)[id].State != planstate.Ready {
		return "", false
	}
	can, why := ladder.CanStart(cfg, proj, ladder.Entry{Name: dep.ID, Cmd: dep.Verify})
	return why, !can
}

func (e *Env) sliceGate(proj string, cfg map[string]any, doc planstate.Doc, s planstate.Slice, states []planstate.SliceState, confirm bool) (members []string, code int, stop bool) {
	members, all := planstate.Group(doc, states, s.ID)
	var outside []string
	for _, id := range all {
		if why, deferred := boundaryOnly(proj, cfg, doc, states, id); deferred {
			fmt.Fprintf(e.Stderr, "%s: %s is not proven here: its command is compile-dependent and cannot start in this repository (%s). It is proven at the integrated verification boundary, and it does not hold %s back.\n", verifyProg, id, why, s.ID)
			continue
		}
		outside = append(outside, id)
	}
	if len(outside) > 0 {
		e.errf(verifyProg, "slice %s cannot be verified yet: %s. Nothing was recorded.", s.ID, outsideText(doc, states, outside))
		return nil, exitRefused, true
	}
	if !s.Manual {
		return members, 0, false
	}
	if !confirm {
		e.errf(verifyProg, "slice %s is manual: the owner confirms it with legion verify --slice %s --confirm from a terminal", s.ID, s.ID)
		return nil, exitRefused, true
	}
	if !e.terminal() {
		e.errf(verifyProg, "confirming a manual slice is the owner's: not an owner context: legion verify --slice %s --confirm runs only from the owner's terminal", s.ID)
		return nil, exitOwner, true
	}
	return nil, 0, false
}

func (e *Env) sliceOutcome(proj string, cfg map[string]any, s planstate.Slice) (runOutcome, string) {
	if s.Manual {
		return runOutcome{Result: evidence.ResultPass, Reason: "confirmed by the owner"}, ""
	}
	tree := e.ladderEnv().WorktreeTree(proj, ladder.IgnoreList(cfg))
	run := e.runEntry(proj, cfg, ladder.Entry{Name: s.ID, Cmd: s.Verify}, tree)
	return outcomeOfEntry(run), run.Failed
}

func movedInputs(doc planstate.Doc, ids []string, before map[string]string, after func(planstate.Slice) string) []string {
	var moved []string
	for _, name := range ids {
		if s, ok := doc.Slice(name); ok && after(s) != before[name] {
			moved = append(moved, name)
		}
	}
	return moved
}

func (e *Env) verifySlice(proj string, cfg map[string]any, id string, confirm, asJSON bool) int {
	st, err := e.openRepo(proj, "lg-verify")
	if err != nil {
		e.errf(verifyProg, "%s", err)
		return 1
	}
	defer st.Close()
	doc, ok := planstate.LoadDoc(guardValue(e.ctx(), st.S, planstate.KeySlices))
	if !ok {
		e.errf(verifyProg, "no active plan with slices; activate one with legion guard plan <file>")
		return exitUsage
	}
	slice, ok := doc.Slice(id)
	if !ok {
		e.errf(verifyProg, "slice %s is not in the active plan %s", id, doc.Plan)
		return exitUsage
	}
	if planChanged(proj, doc) {
		e.errf(verifyProg, "the plan changed since it was activated; run legion guard plan <file> again")
		return exitRefused
	}
	members, code, stop := e.sliceGate(proj, cfg, doc, slice, e.sliceStates(proj, cfg, st.S, doc), confirm)
	if stop {
		return code
	}
	group := append(append([]string{}, members...), id)
	checked := map[string]string{}
	inputs := planstate.Inputs(proj, doc)
	for _, name := range group {
		if s, ok := doc.Slice(name); ok {
			checked[name] = inputs(s)
		}
	}
	out, failed := e.sliceOutcome(proj, cfg, slice)
	if moved := movedInputs(doc, group, checked, planstate.Inputs(proj, doc)); out.Result == evidence.ResultPass && len(moved) > 0 {
		out = runOutcome{Result: evidence.ResultNotRun, Exit: out.Exit, Reason: "the inputs of " + strings.Join(moved, ", ") + " changed while the command ran"}
	}
	proven := []string{id}
	if out.Result == evidence.ResultPass {
		proven = group
	}
	for _, name := range proven {
		s, _ := doc.Slice(name)
		if err := evidence.InsertEntry(st, evidence.Entry{
			Owner: doc.Plan, Kind: evidence.EntrySlice, Name: name, Phase: evidence.PhaseVerify, CommandSHA: planstate.CommandSHA(s),
			Result: out.Result, Exit: out.Exit, Reason: out.Reason, InputsSHA: checked[name], TS: e.now().Unix(),
		}); err != nil {
			e.errf(verifyProg, "%s", err)
			return 1
		}
	}
	e.printSliceOutcome(id, out, failed, members, e.sliceStates(proj, cfg, st.S, doc), asJSON)
	if out.Result == evidence.ResultPass {
		return 0
	}
	return 1
}

func (e *Env) printSliceOutcome(id string, out runOutcome, failed string, members []string, states []planstate.SliceState, asJSON bool) {
	if asJSON {
		list := make([]any, len(states))
		for i, s := range states {
			list[i] = map[string]any{"id": s.ID, "state": s.State, "reason": s.Reason}
		}
		var exit any
		if out.Exit != nil {
			exit = *out.Exit
		}
		e.outln(sortedJSON(map[string]any{"slice": id, "result": out.Result, "exit": exit, "reason": out.Reason, "states": list}))
		return
	}
	line := fmt.Sprintf("slice %s: %s", id, out.Result)
	if out.Reason != "" {
		line += " (" + out.Reason + ")"
	}
	e.outln(line)
	if out.Result == evidence.ResultPass && len(members) > 0 {
		e.outln("the same run of the same command also proves: " + strings.Join(members, ", "))
	}
	if failed != "" {
		e.outln(failed)
	}
	e.outln(readyLine(states))
}

func markSlicesStale(st *lifecycle.Store, doc planstate.Doc, ids []string) error {
	return evidence.MarkStale(st, evidence.EntrySlice, doc.Plan, ids)
}

func (e *Env) waitingJob(proj string, st *lifecycle.Store) func(string) string {
	return func(job string) string {
		doc, ok := planstate.LoadDoc(guardValue(e.ctx(), st.S, planstate.KeySlices))
		if !ok {
			return ""
		}
		cfg, _ := e.LoadConfig(proj)
		byID := planstate.ByID(e.sliceStates(proj, cfg, st.S, doc))
		var waiting []string
		for _, s := range doc.Slices {
			covers := false
			for _, c := range s.Criteria {
				covers = covers || c == job
			}
			if !covers {
				continue
			}
			if byID[s.ID].State != planstate.Waiting {
				return ""
			}
			waiting = append(waiting, s.ID+" "+byID[s.ID].Reason)
		}
		if len(waiting) == 0 {
			return ""
		}
		return "waiting-slice: " + strings.Join(waiting, "; ")
	}
}
