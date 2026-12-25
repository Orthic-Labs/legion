package telemetrydb

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/bogusyogi/rightkit/rundb"
	"github.com/bogusyogi/rightkit/rundb/store"

	"github.com/Orthic-Labs/legion/internal/telemetry"
)

const traceUsage = `usage: legion trace <transcript file or session id>... [--calls] [--json]

  Reads named past sessions of Claude Code or Codex: which tools and programs ran, how each ended, and which skills
  were called. It keeps no prompt, reply, argument or output. --calls lists every call in order.
`

// Harnesses are the folders in which the harnesses of this machine keep their
// transcripts. A session id is looked up there by its file's name.
type Harnesses struct{ Claude, Codex []string }

func (h Harnesses) find(id string) (string, error) {
	if info, err := os.Stat(id); err == nil && info.Mode().IsRegular() {
		return filepath.Abs(id)
	}
	if !sessionID.MatchString(id) || len(id) != 36 {
		return "", fmt.Errorf("%s is no file and no session id", id)
	}
	var found []string
	look := func(dirs []string, pattern string) {
		for _, dir := range dirs {
			some, _ := filepath.Glob(filepath.Join(dir, filepath.FromSlash(pattern))) // the pattern is a good one
			found = append(found, some...)
		}
	}
	look(h.Claude, "projects/*/"+id+".jsonl")
	look(h.Codex, "sessions/*/*/*/rollout-*-"+id+".jsonl")
	look(h.Codex, "archived_sessions/rollout-*-"+id+".jsonl")
	slices.Sort(found)
	switch found = slices.Compact(found); len(found) {
	case 0:
		return "", fmt.Errorf("no transcript of session %s was found; name its file", id)
	case 1:
		return found[0], nil
	}
	return "", fmt.Errorf("session %s has several transcripts, name one: %s", id, strings.Join(found, ", "))
}

// transcripts are the named files of past sessions.
type transcripts struct {
	paths  []string
	origin string
}

func (t transcripts) files() ([]journalFile, error) {
	var all []journalFile
	for _, path := range t.paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		harness, err := harnessOf(path)
		if err != nil {
			return nil, fmt.Errorf("%s is no transcript: %w", path, err)
		}
		all = append(all, journalFile{JournalFile: rundb.JournalFile{Path: filepath.Base(path), Size: info.Size(), At: info.ModTime()},
			in: rundb.Journal{Dir: filepath.Dir(path)}, key: path, history: newHistory(harness, t.origin, path).read})
	}
	return all, nil
}

// openTrace is the database of past sessions. It has the tables of the live one
// and is apart from it: what was read back later never counts as recorded.
func openTrace(home string, from transcripts, took *Took) *store.Store {
	s := open(Homes{home}, nil, took)
	s.Path = filepath.Join(home, ".legion", "trace.db")
	s.Upgrade = startAgain // the named sessions are read again
	s.Fill = func(ctx context.Context, db *sql.DB) error {
		*took = Took{}
		return fill(ctx, db, from, nil, took)
	}
	return s
}

// Traced is what the transcript of one session tells.
type Traced struct {
	Session  string    `json:"session"`
	File     string    `json:"file"`
	Harness  string    `json:"harness"`
	Versions []string  `json:"harness_versions"`
	Models   []string  `json:"models"`
	Repos    []string  `json:"repos"`
	FirstAt  string    `json:"first_at"`
	LastAt   string    `json:"last_at"`
	Outcomes []Count   `json:"outcomes"`
	Tools    []Tool    `json:"tools"`
	Skills   []Count   `json:"skills_called"`
	Problems []Problem `json:"problems"`
	Gaps     []string  `json:"gaps"`
	Unseen   []string  `json:"not_observed"`
	Calls    []Did     `json:"calls,omitempty"`
}

// Tool is how often a program or tool ran, and how often it failed.
type Tool struct {
	Name   string `json:"name"`
	Tool   string `json:"tool"`
	Count  int    `json:"count"`
	Failed int    `json:"failed"`
}

// unseenInHistory is what a harness's transcripts do not tell.
var unseenInHistory = map[string][]string{
	"claude": {"how long most calls took", "what Legion's hooks did"},
	"codex":  {"how a call ended when its answer names no exit code", "which skills were called", "what Legion's hooks did"},
}

// RunTrace is `legion trace`.
func RunTrace(ctx context.Context, home string, where Harnesses, args []string, out, errOut io.Writer) int {
	var names []string
	for len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		names, args = append(names, args[0]), args[1:]
	}
	flags := flag.NewFlagSet("trace", flag.ContinueOnError)
	flags.SetOutput(errOut)
	flags.Usage = func() { fmt.Fprint(errOut, traceUsage) }
	calls, asJSON := flags.Bool("calls", false, ""), flags.Bool("json", false, "")
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		return 0
	} else if err != nil {
		return 2
	}
	if names = append(names, flags.Args()...); len(names) == 0 {
		fmt.Fprint(errOut, traceUsage)
		return 2
	}
	from := transcripts{origin: cmp.Or(telemetry.Origin(home), "unknown")}
	for _, name := range names {
		path, err := where.find(name)
		if err != nil {
			fmt.Fprintln(errOut, "legion trace:", err)
			return 2
		}
		from.paths = append(from.paths, path)
	}
	all, err := trace(ctx, home, from, *calls)
	if err != nil {
		fmt.Fprintln(errOut, "legion trace:", store.Explain(openTrace(home, from, &Took{}).Path, err))
		return 1
	}
	if *asJSON {
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		err = encoder.Encode(map[string]any{"rundb_version": rundb.Version, "sessions": all})
	} else {
		for _, one := range all {
			err = errors.Join(err, one.print(out))
		}
	}
	if err != nil {
		return 1
	}
	return 0
}

func trace(ctx context.Context, home string, from transcripts, calls bool) (all []Traced, err error) {
	var took Took
	opened, _, err := openTrace(home, from, &took).Sync(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, opened.Close()) }()
	for _, path := range from.paths {
		one, err := traced(ctx, opened.DB, path)
		if err != nil {
			return nil, err
		}
		if calls {
			if one.Calls, err = session(ctx, opened.DB, one.Session); err != nil {
				return nil, err
			}
		}
		all = append(all, one)
	}
	return all, nil
}

func traced(ctx context.Context, db *sql.DB, path string) (t Traced, err error) {
	t = Traced{Session: sessionOf(path), File: path}
	if t.Harness, err = harnessOf(path); err != nil {
		return t, err
	}
	t.Unseen = unseenInHistory[t.Harness]
	list := func(column string) []string {
		if err != nil {
			return nil
		}
		var some []string
		some, err = collect(ctx, db, func(rows *sql.Rows) (s string, err error) { return s, rows.Scan(&s) },
			"select distinct "+column+" from runs where session = ? and "+column+" <> '' order by 1", t.Session)
		return some
	}
	count := func(rows *sql.Rows) (c Count, err error) { return c, rows.Scan(&c.Name, &c.Count) }
	const real = " session = ? and name not in ('" + compacted + "', '" + missing + "') "
	t.Versions, t.Models, t.Repos = list("version"), list("model"), list("repo")
	if err != nil {
		return t, err
	}
	if err = db.QueryRowContext(ctx, "select coalesce(min(nullif(at, '')), ''), coalesce(max(at), '') from runs where session = ?", t.Session).Scan(&t.FirstAt, &t.LastAt); err != nil {
		return t, err
	}
	if t.Outcomes, err = collect(ctx, db, count, "select iif(end_event_id is null, 'without an end', outcome), count(*) from runs where"+real+"group by 1 order by 2 desc, 1", t.Session); err != nil {
		return t, err
	}
	if t.Tools, err = collect(ctx, db, func(rows *sql.Rows) (one Tool, err error) {
		return one, rows.Scan(&one.Name, &one.Tool, &one.Count, &one.Failed)
	},
		"select name, tool, count(*), count(*) filter (where outcome = 'fail') from runs where"+real+"group by 1, 2 order by 3 desc, 1", t.Session); err != nil {
		return t, err
	}
	if t.Skills, err = collect(ctx, db, count, "select code, count(*) from actions where session = ? and kind = ? group by 1 order by 2 desc, 1", t.Session, telemetry.SkillCalled); err != nil {
		return t, err
	}
	// The faults of the database are those of all sessions that were read.
	if t.Problems, err = collect(ctx, db, func(rows *sql.Rows) (p Problem, err error) {
		return p, rows.Scan(&p.Module, &p.Example, &p.Count, &p.FirstAt, &p.LastAt, &p.State)
	}, `with failed as (select name, code, repo, count(*) as times, min(at) as first, max(at) as last
			from runs where session = ?1 and outcome = 'fail' group by name, code, repo)
		select name, trim(name || ' ' || code), times, first, last, iif(exists (select 1 from runs later
			where later.session = ?1 and later.name = failed.name and later.repo = failed.repo and later.outcome = 'pass' and later.at > last), 'recovered', 'open')
		from failed order by 3 desc, 5 desc`, t.Session); err != nil {
		return t, err
	}
	t.Gaps, err = collect(ctx, db, func(rows *sql.Rows) (string, error) {
		var at, what string
		err := rows.Scan(&at, &what)
		return local(at) + ": " + what, err
	}, "select at, name from runs where session = ? and name in ('"+compacted+"', '"+missing+"') order by at", t.Session)
	if err != nil {
		return t, err
	}
	var torn, twice int
	if err = db.QueryRowContext(ctx, "select count(*) from torn where path = ?", path).Scan(&torn); err != nil {
		return t, err
	}
	if torn > 0 {
		t.Gaps = append(t.Gaps, fmt.Sprintf("%d lines cannot be read", torn))
	}
	if err = db.QueryRowContext(ctx, "select count(*) from quarantine").Scan(&twice); err != nil {
		return t, err
	}
	if twice > 0 {
		t.Gaps = append(t.Gaps, fmt.Sprintf("%d records of all sessions read so far contradict others and were left out", twice))
	}
	return t, nil
}

func (t Traced) print(out io.Writer) error {
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	say := func(format string, args ...any) { fmt.Fprintf(w, format+"\n", args...) }
	say("Session %s, %s %s, %s", t.Session, t.Harness, strings.Join(t.Versions, " and "), cmp.Or(strings.Join(t.Models, " and "), "model not named"))
	if t.FirstAt == "" {
		say("No tool calls.\n")
		return w.Flush()
	}
	say("%s to %s, in %s", local(t.FirstAt), local(t.LastAt), cmp.Or(strings.Join(t.Repos, " and "), "no named folder"))
	say("Calls: %s.", cmp.Or(named(t.Outcomes), "none"))
	if len(t.Skills) > 0 {
		say("Skills called: %s.", named(t.Skills))
	}
	if len(t.Tools) > 0 {
		say("\nWHAT\tTOOL\tTIMES\tFAILED")
		for _, one := range t.Tools[:min(len(t.Tools), 20)] {
			say("%s\t%s\t%d\t%d", one.Name, one.Tool, one.Count, one.Failed)
		}
		if more := len(t.Tools) - 20; more > 0 {
			say("and %d more; --json lists all", more)
		}
	}
	if len(t.Problems) > 0 {
		say("\nFAILED\tTIMES\tLAST\tSINCE THEN")
		for _, p := range t.Problems[:min(len(t.Problems), 10)] {
			say("%s\t%d\t%s\t%s", p.Example, p.Count, local(p.LastAt), map[bool]string{true: "passed later", false: "no later pass"}[p.State == "recovered"])
		}
		if more := len(t.Problems) - 10; more > 0 {
			say("and %d more; --json lists all", more)
		}
	}
	if len(t.Calls) > 0 {
		say("\nAT\tWHAT\tTOOL\tMS\tOUTCOME\t")
		for _, d := range t.Calls {
			if d.Kind == "action" {
				say("\t  %s\t\t\t%s\t", d.Name, d.Code)
				continue
			}
			ms := ""
			if d.MS > 0 {
				ms = fmt.Sprintf("%.0f", d.MS)
			}
			say("%s\t%s\t%s\t%s\t%s\t%s", local(d.At), d.Name, d.Tool, ms, d.Outcome, d.Code)
		}
	}
	for _, g := range t.Gaps {
		say("Gap: %s.", g)
	}
	say("Not in this history: %s.\n", strings.Join(t.Unseen, "; "))
	return w.Flush()
}
