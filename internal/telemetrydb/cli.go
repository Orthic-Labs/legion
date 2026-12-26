package telemetrydb

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/bogusyogi/rightkit/rundb"
	"github.com/bogusyogi/rightkit/rundb/store"

	"github.com/Orthic-Labs/legion/internal/state"
)

const usage = `usage: legion telemetry [problems|slow|session <id>|skills|find <text>|export <new folder>|sync] [--since today|7d|36h|2026-12-25|all] [--repo PATH|NAME] [--sync] [--json]

  legion telemetry            what happened: runs, failures, slowest checks, open problems, missing records
  legion telemetry problems   each fault once, with its count and an example (--all: recovered ones too)
  legion telemetry slow       the slowest hooks, commands and checks, by release
  legion telemetry session    everything Legion did in one session, in order
  legion telemetry skills     skills asked for, hinted at, held back and called, by harness
  legion telemetry find       a text in codes, reasons, examples and programs
  legion telemetry export     the records themselves, with a manifest and without absolute paths
  legion telemetry sync       read new records into the database; --sync does it before a question
`

const large = 1 << 30 // bytes of journal or database that are worth a warning

// answer is what every question returns, in JSON as it is.
type answer struct {
	Rules     string          `json:"rundb_version"`
	Scope     Scope           `json:"scope"`
	SyncedAt  string          `json:"synced_at"`
	Snapshot  string          `json:"snapshot_at,omitempty"`
	Waiting   int64           `json:"journal_bytes_waiting"`
	Synced    *synced         `json:"sync,omitempty"`
	Overview  *Overview       `json:"overview,omitempty"`
	Problems  []Problem       `json:"problems,omitempty"`
	Slow      []Slow          `json:"slow,omitempty"`
	Session   []Did           `json:"session,omitempty"`
	SessionID string          `json:"session_id,omitempty"`
	Skills    []Skill         `json:"skills,omitempty"`
	Found     []Found         `json:"found,omitempty"`
	Detail    string          `json:"single_runs_from,omitempty"`
	Export    *rundb.Manifest `json:"export,omitempty"`
}

type synced struct {
	Took
	Recovered       string         `json:"recovered,omitempty"`
	Restored        *store.Restore `json:"restored,omitempty"`
	FirstAt         string         `json:"first_at,omitempty"` // the oldest run, after a restore
	SnapshotMade    bool           `json:"snapshot_made"`
	SnapshotProblem string         `json:"snapshot_problem,omitempty"`
	Cleaned         *Cleaned       `json:"cleaned,omitempty"`
	CleanupProblem  string         `json:"cleanup_problem,omitempty"`
}

// Run is `legion telemetry` for the homes of this machine.
func Run(ctx context.Context, homes Homes, args []string, out, errOut io.Writer) int {
	what := "overview"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		what, args = args[0], args[1:]
	}
	id := ""
	named := what == "session" || what == "find" || what == "export"
	if named && len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		id, args = args[0], args[1:]
	}
	flags := flag.NewFlagSet("telemetry", flag.ContinueOnError)
	flags.SetOutput(errOut)
	flags.Usage = func() { fmt.Fprint(errOut, usage) }
	since := flags.String("since", "", "")
	repo := flags.String("repo", "", "")
	first := flags.Bool("sync", false, "")
	asJSON := flags.Bool("json", false, "")
	all := flags.Bool("all", false, "")
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		return 0
	} else if err != nil {
		return 2
	}
	known := what == "overview" || what == "problems" || what == "slow" || what == "sync" || what == "skills" || named && id != ""
	if !known || flags.NArg() > 0 {
		fmt.Fprint(errOut, usage)
		return 2
	}
	if (what == "problems" || what == "export") && *since == "" {
		*since = "all" // a problem stays one until it is gone
	}
	scope := Scope{}
	var err error
	if scope.Since, err = sinceOf(*since, time.Now()); err != nil {
		fmt.Fprintln(errOut, "legion telemetry:", err)
		return 2
	}
	if *repo != "" {
		if scope.Repo, err = repoAsked(*repo); err != nil {
			fmt.Fprintln(errOut, "legion telemetry:", err)
			return 2
		}
	}
	a, err := ask(ctx, homes, what, id, scope, *first || what == "sync", *all)
	if err != nil {
		fmt.Fprintln(errOut, "legion telemetry:", store.Explain(Open(homes, nil).Path, err))
		return 1
	}
	if *asJSON {
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		err = encoder.Encode(a)
	} else {
		err = a.print(out, what)
	}
	if err != nil {
		return 1
	}
	return 0
}

func ask(ctx context.Context, homes Homes, what, id string, scope Scope, first, all bool) (a answer, err error) {
	a.Rules, a.Scope = rundb.Version, scope
	var took Took
	db := Open(homes, &took)
	var opened *store.Session
	if first {
		var report store.Report
		if opened, report, err = db.Sync(ctx); err != nil {
			return a, err
		}
		a.Synced = &synced{Took: took, Recovered: report.Recovered, Restored: report.Restored, SnapshotMade: report.SnapshotMade}
		if report.SnapshotProblem != nil {
			a.Synced.SnapshotProblem = report.SnapshotProblem.Error()
		}
		if report.SnapshotMade { // once a day
			cleaned, err := cleanUp(ctx, opened.DB, db, homes, time.Now())
			if err != nil {
				a.Synced.CleanupProblem = err.Error()
			}
			a.Synced.Cleaned = &cleaned
		}
	} else if opened, err = db.Read(ctx); err != nil {
		return a, err
	}
	defer func() { err = errors.Join(err, opened.Close()) }()
	if opened.Snapshot {
		a.Snapshot = rundb.Stamp(opened.At)
	}
	if a.SyncedAt, err = lastSync(ctx, opened.DB); err != nil {
		return a, err
	}
	if a.Detail, err = detailFrom(ctx, opened.DB); err != nil {
		return a, err
	}
	if a.Waiting, err = Waiting(ctx, opened.DB, homes); err != nil {
		return a, err
	}
	if s := a.Synced; s != nil && s.Restored != nil {
		if err = opened.DB.QueryRowContext(ctx, "select coalesce(min(at), '') from runs").Scan(&s.FirstAt); err != nil {
			return a, err
		}
	}
	switch what {
	case "overview":
		var o Overview
		o, err = Look(ctx, opened.DB, homes, projectState(homes[0]), scope)
		a.Overview = &o
	case "problems":
		a.Problems, err = problems(ctx, opened.DB, scope, all)
	case "slow":
		var days daily
		days, err = finished(ctx, opened.DB, scope)
		a.Slow = days.slowest(40)
	case "session":
		a.SessionID = id
		a.Session, err = session(ctx, opened.DB, id)
	case "skills":
		a.Skills, err = skills(ctx, opened.DB, scope)
	case "find":
		a.Found, err = find(ctx, opened.DB, scope, id)
	case "export":
		var m rundb.Manifest
		m, err = export(ctx, opened.DB, homes, scope, id)
		a.Export = &m
	}
	return a, err
}

// repoAsked is the name of the repository that a folder is in. What is no folder
// here is taken for a name, or for the path of one that is gone.
func repoAsked(given string) (string, error) {
	if info, err := os.Stat(given); err != nil || !info.IsDir() {
		return given, nil
	}
	if name := rundb.RepoOf(given); name != "" {
		return name, nil
	}
	return "", fmt.Errorf("%s is in no Git repository of which Legion recorded a run", given)
}

// projectState is the state database of the checkout this runs in, "" for none.
func projectState(home string) string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	path, err := state.RepoDBPath(state.HostPlatform(), home, dir, state.GitCommonDir(dir))
	if err != nil {
		return ""
	}
	return path
}

func local(stamp string) string {
	at, err := time.Parse("2006-01-02T15:04:05.000Z", stamp)
	if err != nil {
		return "unknown"
	}
	return at.Local().Format("2006-01-02 15:04:05")
}

func size(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%.0f KB", float64(n+1023)/1024-0.5)
}

func named(all []Count) string {
	var words []string
	for _, c := range all {
		words = append(words, fmt.Sprintf("%d %s", c.Count, c.Name))
	}
	return strings.Join(words, ", ")
}

func (a answer) print(out io.Writer, what string) error {
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	say := func(format string, args ...any) { fmt.Fprintf(w, format+"\n", args...) }
	if s := a.Synced; s != nil {
		say("Read %d new records; %d were known, %d torn, %d of a newer version, %d quarantined.", s.Records-s.Known-s.Quarantined, s.Known, s.Torn, s.Newer, s.Quarantined)
		if s.Recovered != "" {
			say("Before that, %s.", s.Recovered)
		}
		if r := s.Restored; r != nil && r.Empty() {
			say("The database was damaged (%s). No snapshot was good, so it holds only what the journal still has, from %s on. The damaged files are in %s.", r.Damage, local(s.FirstAt), r.Quarantine)
		} else if r != nil {
			say("The database was damaged (%s). It was restored from the snapshot of %s and the journal after it. The damaged files are in %s.", r.Damage, r.SnapshotAt.Local().Format("2006-01-02 15:04"), r.Quarantine)
		}
		if s.SnapshotProblem != "" {
			say("No snapshot could be made: %s", s.SnapshotProblem)
		}
		if s.CleanupProblem != "" {
			say("Old records could not be removed: %s", s.CleanupProblem)
		}
		if c := s.Cleaned; c != nil && (c.Runs > 0 || c.Problems > 0) {
			say("Removed what is older than %d days: %d single runs and %d recovered problems. Their daily totals and the journal stay.", keptDays, c.Runs, c.Problems)
		}
	}
	switch what {
	case "overview":
		a.overview(say)
	case "problems":
		if len(a.Problems) == 0 {
			say("No open problems.")
		}
		showProblems(say, a.Problems)
	case "slow":
		showSlow(say, a.Slow)
	case "session":
		say("AT\tWHAT\tNAME\tTOOL\tMS\tOUTCOME\tANSWER\t")
		for _, d := range a.Session {
			if d.Kind == "action" {
				say("\t\t  %s\t\t\t\t%s", d.Name, strings.TrimSpace(d.Code+" "+d.Says))
				continue
			}
			if d.Kind == "check" {
				say("\t\t  %s\t\t%.0f\t%s\t%s\t%s", d.Name, d.MS, d.Outcome, strings.TrimSpace(d.Decision+" "+d.Code), rundb.Cut(strings.ReplaceAll(d.Says, "\n", " "), 120))
				continue
			}
			more := ""
			if d.GateRun != "" {
				more = "Gate run " + d.GateRun
			}
			if d.Replaced {
				more = strings.TrimSpace(more + " not counted: another run answered")
			}
			say("%s\t%s\t%s\t%s\t%.0f\t%s\t%s\t%s", local(d.At), d.Kind, d.Name, d.Tool, d.MS, d.Outcome, strings.TrimSpace(d.Decision+" "+d.Code), more)
		}
	}
	switch {
	case what == "skills":
		showSkills(say, a.Skills)
	case what == "find" && len(a.Found) == 0:
		say("Nothing found.")
	case what == "find":
		say("LAST\tWHERE\tNAME\tTIMES\tTEXT")
		for _, f := range a.Found {
			say("%s\t%s\t%s\t%d\t%s", local(f.LastAt), f.Where, f.Name, f.Count, rundb.Cut(strings.ReplaceAll(f.Text, "\n", " "), 160))
		}
	}
	if m := a.Export; m != nil {
		say("%d records are in the new folder, with a manifest. Absolute paths are replaced.", m.Records)
		for _, what := range m.Missing {
			say("Missing: %s.", what)
		}
	}
	if a.Detail != "" && a.Scope.Since < a.Detail && what != "problems" && what != "slow" && what != "sync" && what != "export" {
		say("\nSingle runs, actions and outputs are kept from %s on; before that there are only daily totals.", a.Detail)
	}
	if a.Snapshot != "" {
		say("\nThis is the snapshot of %s: the live database cannot be read without a sync.", local(a.Snapshot))
	}
	if a.SyncedAt != "" {
		say("\nRead up to %s; %s of the journal is waiting.", local(a.SyncedAt), size(a.Waiting))
	}
	return w.Flush()
}

func (a answer) overview(say func(string, ...any)) {
	o := a.Overview
	from := "in all"
	if a.Scope.Since != "" {
		from = "since " + local(a.Scope.Since)
	}
	if o.Runs == 0 {
		say("No runs were recorded %s.", from)
	} else {
		say("%d runs %s: %s.", o.Runs, from, named(o.Outcomes))
		say("They answered: %s.", named(o.Decisions))
	}
	if len(o.Actions) > 0 {
		say("They did: %s.", named(o.Actions))
	}
	if o.Shortened > 0 || o.ModelCalls > 0 {
		say("Outputs shortened: %d. Questions to a model: %d, for $%.4f.", o.Shortened, o.ModelCalls, o.ModelCost)
	}
	say("Missing records: %d running, %d interrupted, %d with no known end, %d without a start, %d torn, %d of a newer version, %d quarantined.",
		o.Unfinished.Running, o.Unfinished.Interrupted, o.Unfinished.Unknown, o.Unfinished.WithoutStart, o.Torn, o.Newer, o.Quarantined)
	if h := o.Handovers; h.Count > 0 {
		say("Handed to an older release: %d. It gave no answer to %d, so this release ran; %d are recorded nowhere, %d may be counted twice, and of %d nothing more is known.", h.Count, h.NoAnswer, h.NoRecord, h.MaybeTwice, h.Unknown)
	}
	for _, g := range o.Gaps {
		say("Coverage gap: %s.", g)
	}
	for _, b := range o.Broken {
		say("State database that was not read: %s: %s (%s).", b.Path, b.Kind, b.Says)
	}
	if len(o.Slowest) > 0 {
		say("\nSlowest:")
		showSlow(say, o.Slowest)
	}
	if len(o.Problems) > 0 {
		say("\nOpen problems: %d", len(o.Problems))
		showProblems(say, o.Problems[:min(len(o.Problems), 10)])
	} else {
		say("\nNo open problems%s.", map[bool]string{true: " are known, and without a run nothing is"}[o.Runs == 0])
	}
	say("\nJournal %s, database %s.", size(o.Journal), size(o.Database))
	if o.Journal > large || o.Database > large {
		say("Telemetry takes over 1 GB. The journal is kept whole until Membrane confirms that it holds it.")
	}
}

func showProblems(say func(string, ...any), all []Problem) {
	for _, p := range all {
		say("%d x %s, %s, last %s%s", p.Count, p.Module, p.State, local(p.LastAt), map[bool]string{true: ", in " + strings.Join(p.Repos, " and ")}[len(p.Repos) > 0]+
			map[bool]string{true: ", on other devices: " + strings.Join(p.Devices, " and ")}[len(p.Devices) > 0])
		say("    %s", strings.ReplaceAll(strings.TrimSpace(p.Example), "\n", "\n    "))
	}
}

func showSlow(say func(string, ...any), all []Slow) {
	say("WHAT\tNAME\tRELEASE\tTIMES\tMIDDLE MS\tP95 MS\tMAX MS")
	for _, s := range all {
		say("%s\t%s\t%s\t%d\t%.0f\t%.0f\t%.0f", s.What, s.Name, s.Version, s.Count, s.Middle, s.P95, s.Longest)
	}
}
