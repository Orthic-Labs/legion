package telemetrydb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/telemetry"
	"github.com/bogusyogi/rightkit/rundb"
	"github.com/bogusyogi/rightkit/rundb/store"
)

// Scope narrows a question: runs from a time on, and those of one repository.
type Scope struct {
	Since string `json:"since,omitempty"`
	Repo  string `json:"repo,omitempty"`
}

const inScope = " at >= ? and (? = '' or repo = ?) "

func (s Scope) args() []any { return []any{s.Since, s.Repo, s.Repo} }

// Count is a number under a name.
type Count struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// Problem is one fault, however often it happened.
type Problem struct {
	Signature   string   `json:"signature"`
	Module      string   `json:"module"`
	Example     string   `json:"example"`
	FirstAt     string   `json:"first_at"`
	LastAt      string   `json:"last_at"`
	Count       int      `json:"count"`
	Repos       []string `json:"repos,omitempty"`
	Devices     []string `json:"other_devices,omitempty"`
	State       string   `json:"state"`
	RecoveredAt string   `json:"recovered_at,omitempty"`
}

// Slow is how long a hook, command or check takes in one release.
type Slow struct {
	What    string  `json:"what"` // run or check
	Name    string  `json:"name"`
	Version string  `json:"legion_version"`
	Count   int     `json:"count"`
	Middle  float64 `json:"p50_ms"`
	P95     float64 `json:"p95_ms"`
	Longest float64 `json:"max_ms"`
}

// Unfinished are runs of which one record is missing.
type Unfinished struct {
	Running      int `json:"running"`
	Interrupted  int `json:"interrupted"`
	Unknown      int `json:"unknown"`
	WithoutStart int `json:"end_without_start"`
}

// Handovers are the hook calls that an older release was to answer. None is a run.
type Handovers struct {
	Count      int `json:"count"`
	NoAnswer   int `json:"no_answer"`       // this release ran in its place
	Unknown    int `json:"answer_unknown"`  // this release ended meanwhile
	NoRecord   int `json:"no_record"`       // answered, and the run is recorded nowhere
	MaybeTwice int `json:"possible_double"` // no answer, and the older release may have a run of its own
}

// Broken is a state database that could not be read: what kind of fault it is,
// and SQLite's own words. A lock or a full disk is no damage.
type Broken struct {
	Path string `json:"path"`
	Kind string `json:"kind"`
	Says string `json:"says"`
}

// Overview is the answer of `legion telemetry`.
type Overview struct {
	Runs        int        `json:"runs"`
	Outcomes    []Count    `json:"outcomes"`
	Decisions   []Count    `json:"decisions"`
	Slowest     []Slow     `json:"slowest"`
	Actions     []Count    `json:"actions"`
	Shortened   int        `json:"outputs_shortened"`
	ModelCalls  int        `json:"model_calls"`
	ModelCost   float64    `json:"model_cost"`
	Problems    []Problem  `json:"open_problems"`
	Unfinished  Unfinished `json:"unfinished"`
	Handovers   Handovers  `json:"handed_over"`
	Torn        int        `json:"torn_records"`
	Newer       int        `json:"records_of_a_newer_version"`
	Quarantined int        `json:"quarantined"`
	Gaps        []string   `json:"coverage_gaps"`
	Broken      []Broken   `json:"databases_not_read"`
	Journal     int64      `json:"journal_bytes"`
	Database    int64      `json:"database_bytes"`
}

// asker is a database or a transaction.
type asker interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func collect[T any](ctx context.Context, db asker, scan func(*sql.Rows) (T, error), query string, args ...any) ([]T, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all := []T{}
	for rows.Next() {
		one, err := scan(rows)
		if err != nil {
			return nil, err
		}
		all = append(all, one)
	}
	return all, rows.Err()
}

func problems(ctx context.Context, db *sql.DB, s Scope, all bool) ([]Problem, error) {
	return collect(ctx, db, func(rows *sql.Rows) (Problem, error) {
		var p Problem
		var repos, devices sql.NullString
		err := rows.Scan(&p.Signature, &p.Module, &p.Example, &p.FirstAt, &p.LastAt, &p.Count, &repos, &devices, &p.State, &p.RecoveredAt)
		p.Repos, p.Devices = each(repos.String), each(devices.String)
		return p, err
	}, "with one as ("+eachFault+` where ? = '' or repo = ? group by signature)
		select signature, module, example, first_at, last_at, count, repos, devices, state, recovered_at from one
		where last_at >= ? and (? or state = 'open') order by state, count desc, last_at desc`, s.Repo, s.Repo, s.Since, all)
}

func each(joined string) []string {
	if joined == "" {
		return nil
	}
	all := strings.Split(joined, "\n")
	slices.Sort(all)
	return slices.Compact(all)
}

// Look answers `legion telemetry`.
func Look(ctx context.Context, db *sql.DB, homes Homes, project string, s Scope) (o Overview, err error) {
	days, err := finished(ctx, db, s)
	if err != nil {
		return o, err
	}
	outcome := func(g day) string { return g.Outcome }
	outcomes, decisions := days.counts("run", outcome), days.counts("run", func(g day) string { return g.Decision })
	for name, n := range days.counts("unended", outcome) {
		outcomes[name] += n
	}
	unended, err := collect(ctx, db, func(rows *sql.Rows) (c Count, err error) { return c, rows.Scan(&c.Name, &c.Count) },
		"select outcome, count(*) from runs where end_event_id is null and replaced = 0 and"+inScope+"group by 1", s.args()...)
	if err != nil {
		return o, err
	}
	for _, c := range unended {
		outcomes[c.Name] += c.Count
	}
	o.Outcomes, o.Decisions, o.Slowest = ranked(outcomes), ranked(decisions), days.slowest(5)
	for _, c := range o.Outcomes {
		o.Runs += c.Count
	}
	if o.Actions, err = collect(ctx, db, func(rows *sql.Rows) (c Count, err error) { return c, rows.Scan(&c.Name, &c.Count) },
		"select kind, count(*) from actions where"+inScope+"and kind <> '"+telemetry.StopQuiet+"' group by kind order by 2 desc, 1", s.args()...); err != nil {
		return o, err
	}
	if err = db.QueryRowContext(ctx, "select count(*) from outputs where"+inScope, s.args()...).Scan(&o.Shortened); err != nil {
		return o, err
	}
	if err = db.QueryRowContext(ctx, "select count(*), coalesce(sum(cost), 0) from model_calls where"+inScope, s.args()...).Scan(&o.ModelCalls, &o.ModelCost); err != nil {
		return o, err
	}
	if o.Problems, err = problems(ctx, db, Scope{Repo: s.Repo}, false); err != nil {
		return o, err
	}
	if o.Unfinished, err = unfinished(ctx, db, s, homes.origins()); err != nil {
		return o, err
	}
	if o.Handovers, err = handedOver(ctx, db, s); err != nil {
		return o, err
	}
	err = db.QueryRowContext(ctx, `select (select count(*) from torn where why = 'torn'), (select count(*) from torn where why = 'newer'), (select count(*) from quarantine)`).
		Scan(&o.Torn, &o.Newer, &o.Quarantined)
	if err != nil {
		return o, err
	}
	if o.Gaps, err = gaps(ctx, db); err != nil {
		return o, err
	}
	o.Journal, o.Database, err = sizes(homes)
	o.Broken = broken(ctx, homes, project)
	return o, err
}

func unfinished(ctx context.Context, db *sql.DB, s Scope, origins map[string]bool) (u Unfinished, err error) {
	type open struct {
		origin, outcome string
		pid             int
		start           int64
	}
	all, err := collect(ctx, db, func(rows *sql.Rows) (o open, err error) {
		return o, rows.Scan(&o.origin, &o.outcome, &o.pid, &o.start)
	}, "select origin_id, outcome, pid, process_start from runs where end_event_id is null and replaced = 0 and"+inScope, s.args()...)
	if err != nil {
		return u, err
	}
	for _, o := range all {
		switch {
		case o.outcome == rundb.Interrupted:
			u.Interrupted++
		case origins[o.origin] && o.pid > 0 && rundb.StateOf(o.pid, o.start) == rundb.ProcessRunning:
			u.Running++
		default:
			u.Unknown++
		}
	}
	return u, db.QueryRowContext(ctx, "select count(*) from runs where start_event_id is null and replaced = 0 and"+inScope, s.args()...).Scan(&u.WithoutStart)
}

// gaps names the places where records are known to be missing. What was lost
// whole leaves no trace, so an empty list proves nothing.
func gaps(ctx context.Context, db *sql.DB) ([]string, error) {
	read, err := collect(ctx, db, func(rows *sql.Rows) (c Count, err error) { return c, rows.Scan(&c.Name, &c.Count) }, "select path, generation from cursor order by path")
	if err != nil {
		return nil, err
	}
	found, kept := []string{}, firstKept(time.Now())
	for _, c := range read {
		if left(c.Name, kept) {
			continue
		} else if _, err := os.Lstat(c.Name); errors.Is(err, os.ErrNotExist) {
			found = append(found, c.Name+" is gone since it was last read")
		} else if c.Count > 1 {
			found = append(found, c.Name+" was replaced after it was read")
		}
	}
	return found, nil
}

func sizes(homes Homes) (journal, database int64, err error) {
	files, err := homes.files()
	for _, f := range files {
		journal += f.Size
	}
	for _, side := range []string{"", "-wal"} {
		if info, statErr := os.Stat(Open(homes, nil).Path + side); statErr == nil {
			database += info.Size()
		}
	}
	return journal, database, err
}

// Waiting is how much of the journal no sync has read.
func Waiting(ctx context.Context, db *sql.DB, homes Homes) (int64, error) {
	was, err := cursors(ctx, db)
	if err != nil {
		return 0, err
	}
	files, err := homes.files()
	var left int64
	for _, f := range files {
		left += max(0, f.Size-was[f.key].Size)
	}
	return left, err
}

// broken tries the state databases of the homes and of one project. It never
// writes: where SQLite would make the files beside a database, it is told that
// nobody writes, which is so when they are not there.
func broken(ctx context.Context, homes Homes, project string) []Broken {
	found := []Broken{}
	paths := []string{project}
	for _, home := range homes {
		paths = append(paths, filepath.Join(home, ".legion", "user.db"))
	}
	for _, path := range paths {
		if _, err := os.Stat(path); path == "" || err != nil {
			continue
		}
		how := "?mode=ro&readonly_shm=1&_pragma=busy_timeout(2000)"
		_, wal := os.Stat(path + "-wal")
		_, shm := os.Stat(path + "-shm")
		alone := wal != nil && shm != nil
		if alone {
			how = "?immutable=1"
		} else if wal != nil || shm != nil {
			found = append(found, Broken{path, "not tried", "one of the two files beside it is missing"})
			continue
		}
		db, err := sql.Open("sqlite", "file:"+(&url.URL{Path: filepath.ToSlash(path)}).EscapedPath()+how)
		if err != nil {
			found = append(found, Broken{path, string(store.KindOf(err)), err.Error()})
			continue
		}
		var n int
		if err = db.QueryRowContext(ctx, "select count(*) from sqlite_master").Scan(&n); err != nil {
			one := Broken{path, string(store.KindOf(err)), rundb.Excerpt(err.Error())}
			if _, now := os.Stat(path + "-wal"); alone && now == nil {
				one.Kind, one.Says = "not tried", "a writer began meanwhile"
			}
			found = append(found, one)
		}
		_ = db.Close()
	}
	return found
}

// Did is one line of a session: a run, or a check inside the run before it.
type Did struct {
	At       string  `json:"at,omitempty"`
	Kind     string  `json:"kind"`
	Name     string  `json:"name"`
	Tool     string  `json:"tool,omitempty"`
	Agent    string  `json:"agent,omitempty"`
	MS       float64 `json:"duration_ms"`
	Outcome  string  `json:"outcome"`
	Decision string  `json:"decision,omitempty"`
	Code     string  `json:"code,omitempty"`
	Says     string  `json:"says,omitempty"`
	GateRun  string  `json:"gate_run_id,omitempty"`
	Replaced bool    `json:"replaced,omitempty"` // another run answered in its place
}

func session(ctx context.Context, db *sql.DB, id string) ([]Did, error) {
	return collect(ctx, db, func(rows *sql.Rows) (d Did, err error) {
		var run, seq int
		return d, rows.Scan(&d.At, &run, &seq, &d.Kind, &d.Name, &d.Tool, &d.Agent, &d.MS, &d.Outcome, &d.Decision, &d.Code, &d.Says, &d.GateRun, &d.Replaced)
	}, `select at, id, -1 as seq, source, name, tool, agent, coalesce(duration_ms, 0), outcome, decision, code, '', gate_run_id, replaced from runs where session = ?
		union all select r.at, r.id, s.seq, 'check', s.name, '', '', s.duration_ms, s.outcome, s.decision, s.code, s.says, '', 0
		from steps s join runs r on r.id = s.run where r.session = ?
		union all select r.at, r.id, 1000 + a.seq, 'action', a.kind, '', '', 0, '', '', a.code, a.reason, '', 0
		from actions a join runs r on r.id = a.run where r.session = ?
		union all select at, 0, -2, 'handover', name, '', '', 0, case answered when 'yes' then 'answered' when 'no' then 'no answer' else 'unknown' end, '', version, '', '', 0
		from handovers where session = ? order by 1, 2, 3`, id, id, id, id)
}

// detailFrom is the first day of which single runs are kept, "" while all are.
func detailFrom(ctx context.Context, db *sql.DB) (string, error) {
	var day string
	err := db.QueryRowContext(ctx, "select detail from synced").Scan(&day)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return day, err
}

func lastSync(ctx context.Context, db *sql.DB) (string, error) {
	var at string
	err := db.QueryRowContext(ctx, "select at from synced").Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return at, err
}

// sinceOf reads --since: nothing is today, "7d" and "36h" count back, and a date
// is that day. All are in local time.
func sinceOf(text string, now time.Time) (string, error) {
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if text == "" || text == "today" {
		return rundb.Stamp(midnight), nil
	}
	if text == "all" {
		return "", nil
	}
	var days int
	if n, err := fmt.Sscanf(text, "%dd", &days); n == 1 && err == nil && text == fmt.Sprintf("%dd", days) && days >= 0 {
		return rundb.Stamp(now.AddDate(0, 0, -days)), nil
	}
	if back, err := time.ParseDuration(text); err == nil && back >= 0 {
		return rundb.Stamp(now.Add(-back)), nil
	}
	if day, err := time.ParseInLocation("2006-01-02", text, now.Location()); err == nil {
		return rundb.Stamp(day), nil
	}
	return "", fmt.Errorf("--since takes today, all, a date such as 2026-12-25, or a time back such as 7d or 36h, not %q", text)
}
