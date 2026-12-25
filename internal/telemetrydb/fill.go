// Package telemetrydb keeps the telemetry journal in a local SQLite database
// and answers questions about it. No hook may import it.
package telemetrydb

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/bogusyogi/rightkit/rundb"
	"github.com/bogusyogi/rightkit/rundb/store"

	"github.com/Orthic-Labs/legion/internal/telemetry"
)

const version = 2

// eachFault puts the rows that a fault has in several repositories together.
const eachFault = `select signature, max(module) as module, max(example) as example, min(first_at) as first_at,
	max(last_at) as last_at, sum(count) as count, group_concat(nullif(repo, ''), char(10)) as repos,
	case when min(recovered_at) = '' then 'open' else 'recovered' end as state,
	case when min(recovered_at) = '' then '' else max(recovered_at) end as recovered_at from faults`

const schema = schemaOne + schemaTwo

const schemaOne = `
create table runs (
	origin_id text not null, run_id text not null, start_event_id text, end_event_id text,
	at text not null, duration_ms real, source text not null, name text not null, repo text not null,
	session text not null, agent text not null, harness text not null, model text not null,
	tool text not null, tool_call_id text not null, outcome text not null, decision text not null,
	code text not null, exit_code integer, version text not null, gate_run_id text not null,
	pid integer not null, process_start integer not null, day text not null,
	primary key (origin_id, run_id)) without rowid;
create index runs_day on runs (day, at, name, version, repo, outcome, decision, duration_ms);
create index runs_session on runs (session, at);
create index runs_unended on runs (at) where end_event_id is null;
create index runs_unstarted on runs (at) where start_event_id is null;
create table steps (
	origin_id text not null, run_id text not null, seq integer not null, name text not null,
	duration_ms real not null, outcome text not null, decision text not null, code text not null, says text not null,
	day text not null, at text not null, version text not null, repo text not null,
	primary key (origin_id, run_id, seq)) without rowid;
create index steps_day on steps (day, at, name, version, repo, outcome, decision, duration_ms);
create table daily (
	day text not null, what text not null, name text not null, version text not null, repo text not null,
	outcome text not null, decision text not null, bucket integer not null, count integer not null, longest real not null,
	primary key (day, what, name, version, repo, outcome, decision, bucket)) without rowid;
create table faults (
	signature text not null, repo text not null, module text not null, example text not null,
	first_at text not null, last_at text not null, count integer not null, recovered_at text not null,
	primary key (signature, repo)) without rowid;
create table passes (module text not null, repo text not null, last_at text not null, primary key (module, repo)) without rowid;
create view problems as ` + eachFault + ` group by signature;
create table events (event_id text primary key, digest text not null) without rowid;
create table quarantine (event_id text not null, digest text not null, why text not null, primary key (event_id, digest)) without rowid;
create table torn (path text not null, generation integer not null, offset integer not null, why text not null, primary key (path, generation, offset)) without rowid;
create table cursor (path text primary key, generation integer not null, at integer not null, size integer not null, head text not null, before text not null) without rowid;
create table synced (one integer primary key check (one = 1), at text not null);
`

// schemaTwo is what version 2 adds: what a run did, and what cannot be observed.
const schemaTwo = `
create table actions (
	event_id text primary key, origin_id text not null, run_id text not null, seq integer not null, at text not null,
	kind text not null, code text not null, reason text not null, parent text not null, data_json text not null,
	repo text not null, session text not null, harness text not null) without rowid;
create index actions_kind on actions (kind, at, repo, harness, code, reason);
create index actions_session on actions (session, at);
create table outputs (
	origin_id text not null, run_id text not null, seq integer not null, at text not null, program text not null,
	exit_code integer, bytes integer not null, sha256 text not null, source_ref text not null, excerpt text not null, no_excerpt text not null,
	repo text not null, session text not null, primary key (origin_id, run_id, seq)) without rowid;
create index outputs_at on outputs (at, repo);
create table model_calls (
	event_id text primary key, origin_id text not null, run_id text not null, at text not null, model text not null, duration_ms real not null,
	cost real, cache_hit integer not null, outcome text not null, repo text not null, session text not null) without rowid;
create index model_calls_at on model_calls (at, repo);
create table coverage (harness text not null, event text not null, observed integer not null, why text not null, primary key (harness, event)) without rowid;
`

// Took counts what one sync read from the journal.
type Took struct {
	Records     int `json:"records"`
	Known       int `json:"known_already"`
	Torn        int `json:"torn"`
	Newer       int `json:"of_a_newer_version"`
	Quarantined int `json:"quarantined"`
}

// Homes are the home folders in which Legion records runs on this machine: a
// Claude profile can have its own. The first one holds the database.
type Homes []string

// journalFile is a file of one home's journal. Its key names it among all.
type journalFile struct {
	rundb.JournalFile
	in  rundb.Journal
	key string
}

func (h Homes) files() ([]journalFile, error) {
	var all []journalFile
	for _, home := range h {
		journal := telemetry.Journal(home)
		files, err := journal.Files()
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			all = append(all, journalFile{f, journal, filepath.Join(journal.Dir, filepath.FromSlash(f.Path))})
		}
	}
	return all, nil
}

func (h Homes) origins() map[string]bool {
	all := map[string]bool{}
	for _, home := range h {
		if id := telemetry.Origin(home); id != "" {
			all[id] = true
		}
	}
	return all
}

// Open is the analytics database of a machine. took is filled by a sync.
func Open(homes Homes, took *Took) *store.Store {
	return open(homes, homes.origins(), took)
}

func open(homes Homes, origins map[string]bool, took *Took) *store.Store {
	return &store.Store{
		Path:    filepath.Join(homes[0], ".legion", "telemetry.db"),
		Version: version,
		Schema:  schema,
		Upgrade: func(ctx context.Context, tx *sql.Tx, from int) error {
			_, err := tx.ExecContext(ctx, schemaTwo)
			return err
		},
		Fill: func(ctx context.Context, db *sql.DB) error {
			*took = Took{} // a restore reads again
			return fill(ctx, db, homes, origins, took)
		},
	}
}

func fill(ctx context.Context, db *sql.DB, homes Homes, origins map[string]bool, took *Took) error {
	files, err := homes.files()
	if err != nil {
		return err
	}
	was, err := cursors(ctx, db)
	if err != nil {
		return err
	}
	all, err := loadFaults(ctx, db)
	if err != nil {
		return err
	}
	for _, file := range files {
		if c, known := was[file.key]; known && c.Size == file.Size && c.At == file.At.UnixNano() {
			continue
		}
		if err := fillFrom(ctx, db, file, was[file.key], all, took); err != nil {
			return err
		}
	}
	if err := errors.Join(markInterrupted(ctx, db, origins), saveCoverage(ctx, db)); err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "insert into synced values (1, ?) on conflict do update set at = excluded.at", rundb.Stamp(time.Now()))
	return err
}

func cursors(ctx context.Context, db *sql.DB) (map[string]rundb.Cursor, error) {
	rows, err := db.QueryContext(ctx, "select path, generation, at, size, head, before from cursor")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all := map[string]rundb.Cursor{}
	for rows.Next() {
		var path string
		var c rundb.Cursor
		if err := rows.Scan(&path, &c.Generation, &c.At, &c.Size, &c.Head, &c.Before); err != nil {
			return nil, err
		}
		all[path] = c
	}
	return all, rows.Err()
}

// held is a start that waits for its end: its columns and the digest of its record.
type held struct {
	columns []any
	digest  string
}

// statements are prepared once for a file: most of a sync is these few.
type statements struct {
	quarantine, whole, start, end, step, action, output, call *sql.Stmt

	// held are the starts of this tail whose end was not read yet. Most runs are
	// whole in one tail and are written once.
	held map[[2]string]held
}

func prepare(ctx context.Context, tx *sql.Tx) (s statements, err error) {
	s.held = map[[2]string]held{}
	for _, p := range []struct {
		to    **sql.Stmt
		query string
	}{
		{&s.quarantine, "insert into quarantine values (?, ?, ?) on conflict do nothing"},
		{&s.whole, `insert into runs (origin_id, run_id, start_event_id, at, source, name, repo, session, agent, harness, model, tool,
				tool_call_id, version, gate_run_id, pid, process_start, end_event_id, outcome, decision, code, duration_ms, exit_code, day)
			values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) on conflict do nothing`},
		{&s.start, `insert into runs (origin_id, run_id, start_event_id, at, source, name, repo, session, agent, harness, model, tool,
				tool_call_id, version, gate_run_id, pid, process_start, outcome, decision, code, day)
			values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'unknown', '', '', '')
			on conflict do update set start_event_id = excluded.start_event_id, at = excluded.at, pid = excluded.pid,
				process_start = excluded.process_start where start_event_id is null`},
		{&s.end, `insert into runs (origin_id, run_id, end_event_id, at, source, name, repo, session, agent, harness, model, tool,
				tool_call_id, version, gate_run_id, pid, process_start, outcome, decision, code, duration_ms, exit_code, day)
			values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			on conflict do update set end_event_id = excluded.end_event_id, outcome = excluded.outcome, decision = excluded.decision,
				code = excluded.code, duration_ms = excluded.duration_ms, exit_code = excluded.exit_code,
				gate_run_id = max(gate_run_id, excluded.gate_run_id), day = excluded.day where end_event_id is null`},
		{&s.step, "insert into steps values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)"},
		{&s.action, "insert into actions values (?, ?, ?, ?, ?, ?, ?, ?, '', ?, ?, ?, ?)"},
		{&s.output, "insert into outputs values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)"},
		{&s.call, "insert into model_calls values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)"},
	} {
		if *p.to, err = tx.PrepareContext(ctx, p.query); err != nil {
			return s, err
		}
	}
	return s, nil
}

func fillFrom(ctx context.Context, db *sql.DB, file journalFile, c rundb.Cursor, all *faults, took *Took) error {
	f, err := file.in.Open(file.JournalFile)
	if err != nil {
		return err
	}
	defer f.Close()
	for more := true; more; {
		got, err := rundb.ReadTail(f, c)
		if err != nil {
			return err
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if err = take(ctx, tx, file.key, got, all, took); err == nil {
			err = tx.Commit()
		}
		if err != nil {
			return errors.Join(err, rolledBack(tx))
		}
		c, more = got.Cursor, got.More
	}
	return nil
}

func rolledBack(tx *sql.Tx) error {
	if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		return err
	}
	return nil
}

// take stores the records of a tail and the cursor after it.
func take(ctx context.Context, tx *sql.Tx, path string, got rundb.Tail, all *faults, took *Took) error {
	s, err := prepare(ctx, tx)
	if err != nil {
		return err
	}
	days := daily{}
	var read []event
	for _, line := range got.Lines {
		r, err := rundb.Decode(line.Text)
		if err != nil {
			why := "torn"
			if errors.Is(err, rundb.ErrNewerRecord) {
				why = "newer"
				took.Newer++
			} else {
				took.Torn++
			}
			if _, err := tx.ExecContext(ctx, "insert into torn values (?, ?, ?, ?) on conflict do nothing", path, got.Cursor.Generation, line.Offset, why); err != nil {
				return err
			}
			continue
		}
		read = append(read, event{r, rundb.Digest(string(line.Text))})
	}
	known, err := digests(ctx, tx, read)
	if err != nil {
		return err
	}
	fresh := read[:0]
	for _, e := range read {
		took.Records++
		if was, seen := known[e.EventID]; !seen {
			known[e.EventID] = e.digest
			fresh = append(fresh, e)
		} else if was == e.digest {
			took.Known++
		} else if err := s.refuse(ctx, e.EventID, e.digest, "another record has this id", took); err != nil {
			return err
		}
	}
	if err := keep(ctx, tx, fresh); err != nil {
		return err
	}
	for _, e := range fresh {
		if err := s.record(ctx, e.Record, e.digest, all, days, took); err != nil {
			return err
		}
	}
	for run := range s.held {
		if err := s.begin(ctx, run, took); err != nil {
			return err
		}
	}
	if err := errors.Join(all.save(ctx, tx), days.save(ctx, tx)); err != nil {
		return err
	}
	c := got.Cursor
	_, err = tx.ExecContext(ctx, "replace into cursor values (?, ?, ?, ?, ?, ?)", path, c.Generation, c.At, c.Size, c.Head, c.Before)
	return err
}

// event is a record that was read, with the digest of its line.
type event struct {
	rundb.Record
	digest string
}

const atOnce = 250 // event ids in one statement

// digests gives those of the events that are already there.
func digests(ctx context.Context, tx *sql.Tx, read []event) (map[string]string, error) {
	known := make(map[string]string, len(read))
	for part := range slices.Chunk(read, atOnce) {
		ids := make([]any, len(part))
		for i, e := range part {
			ids[i] = e.EventID
		}
		rows, err := tx.QueryContext(ctx, "select event_id, digest from events where event_id in (?"+strings.Repeat(", ?", len(ids)-1)+")", ids...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id, digest string
			if err := rows.Scan(&id, &digest); err != nil {
				return nil, errors.Join(err, rows.Close())
			}
			known[id] = digest
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return nil, err
		}
	}
	return known, nil
}

func keep(ctx context.Context, tx *sql.Tx, fresh []event) error {
	for part := range slices.Chunk(fresh, atOnce) {
		values := make([]any, 0, 2*len(part))
		for _, e := range part {
			values = append(values, e.EventID, e.digest)
		}
		if _, err := tx.ExecContext(ctx, "insert into events values (?, ?)"+strings.Repeat(", (?, ?)", len(part)-1), values...); err != nil {
			return err
		}
	}
	return nil
}

func (s statements) refuse(ctx context.Context, id, digest, why string, took *Took) error {
	took.Quarantined++
	_, err := s.quarantine.ExecContext(ctx, id, digest, why)
	return err
}

// begin writes a start that has no end yet, or whose run is already there.
func (s statements) begin(ctx context.Context, run [2]string, took *Took) error {
	h := s.held[run]
	delete(s.held, run)
	fresh, err := changed(s.start.ExecContext(ctx, h.columns...))
	if err != nil || fresh {
		return err
	}
	return s.refuse(ctx, h.columns[2].(string), h.digest, twice, took)
}

const twice = "its run already has one"

func (s statements) record(ctx context.Context, r rundb.Record, digest string, all *faults, days daily, took *Took) error {
	ended := strings.HasSuffix(r.Kind, telemetry.Finished)
	if !ended && !strings.HasSuffix(r.Kind, telemetry.Started) || r.RunID == "" {
		return nil // a kind that a later version reads
	}
	var d struct {
		telemetry.Ended
		PID     int   `json:"pid"`
		Process int64 `json:"process_start"`
	}
	if len(r.Data) > 0 {
		if err := json.Unmarshal(r.Data, &d); err != nil {
			return s.refuse(ctx, r.EventID, digest, "its data cannot be read", took)
		}
	}
	run := [2]string{r.OriginID, r.RunID}
	columns := []any{r.OriginID, r.RunID, r.EventID, r.At, d.Source, d.Name, r.Repo, r.SessionID, d.Agent, r.Harness, r.Model, d.Tool,
		r.ToolCallID, r.ProducerVersion, r.GateRunID, d.PID, d.Process}
	start, waits := s.held[run]
	if !ended {
		if waits {
			return s.refuse(ctx, r.EventID, digest, twice, took)
		}
		s.held[run] = held{columns, digest}
		return nil
	}
	outcome := rundb.OutcomeOf(r.Outcome)
	group := day{Day: r.At[:min(10, len(r.At))], What: "run", Name: d.Name, Version: r.ProducerVersion, Repo: r.Repo, Outcome: outcome, Decision: cmp.Or(d.Decision, telemetry.None)}
	var ms float64
	if r.DurationMS != nil {
		ms = *r.DurationMS
	}
	written := false
	if waits {
		if r.GateRunID != "" {
			start.columns[14] = r.GateRunID
		}
		var err error
		if written, err = changed(s.whole.ExecContext(ctx, append(slices.Clip(start.columns), r.EventID, outcome, group.Decision, d.Code, ms, d.Exit, group.Day)...)); err != nil {
			return err
		}
		if written {
			delete(s.held, run)
		} else if err := s.begin(ctx, run, took); err != nil {
			return err
		}
	}
	if !written {
		if fresh, err := changed(s.end.ExecContext(ctx, append(columns, outcome, group.Decision, d.Code, ms, d.Exit, group.Day)...)); err != nil {
			return err
		} else if !fresh {
			return s.refuse(ctx, r.EventID, digest, twice, took)
		}
	}
	days.add(group, ms)
	group.What = "check"
	for i, step := range d.Steps {
		says := rundb.Excerpt(step.Says)
		group.Name, group.Outcome, group.Decision = step.Name, rundb.OutcomeOf(step.Outcome), cmp.Or(step.Decision, telemetry.None)
		if _, err := s.step.ExecContext(ctx, r.OriginID, r.RunID, i, step.Name, step.MS, group.Outcome, group.Decision, step.Code, says, group.Day, r.At, r.ProducerVersion, r.Repo); err != nil {
			return err
		}
		days.add(group, step.MS)
		all.ended(step.Name, r.Repo, r.At, step.Outcome, says)
	}
	if err := s.did(ctx, r, d.Ended); err != nil {
		return err
	}
	for _, name := range d.Passed {
		all.ended(name, r.Repo, r.At, rundb.Pass, "")
	}
	if outcome == rundb.Pass || d.Says != "" {
		all.ended(d.Name, r.Repo, r.At, outcome, rundb.Excerpt(d.Says))
	}
	return nil
}

// did stores what a run did. An act has no record of its own: its id is the one
// of the record that names it, and its place there.
func (s statements) did(ctx context.Context, r rundb.Record, d telemetry.Ended) error {
	for i, a := range d.Actions {
		data := "{}"
		if len(a.Data) > 0 {
			raw, err := json.Marshal(a.Data)
			if err != nil {
				return err
			}
			data = string(raw)
		}
		if _, err := s.action.ExecContext(ctx, fmt.Sprint(r.EventID, ".a", i), r.OriginID, r.RunID, i, r.At, a.Kind, a.Code, a.Reason, data, r.Repo, r.SessionID, r.Harness); err != nil {
			return err
		}
	}
	for i, o := range d.Outputs {
		if _, err := s.output.ExecContext(ctx, r.OriginID, r.RunID, i, r.At, o.Program, o.Exit, o.Bytes, o.SHA256, o.Ref, rundb.Excerpt(o.Excerpt), o.Without, r.Repo, r.SessionID); err != nil {
			return err
		}
	}
	for i, c := range d.Calls {
		if _, err := s.call.ExecContext(ctx, fmt.Sprint(r.EventID, ".m", i), r.OriginID, r.RunID, r.At, c.Model, c.MS, c.Cost, c.Cached, rundb.OutcomeOf(c.Outcome), r.Repo, r.SessionID); err != nil {
			return err
		}
	}
	return nil
}

func changed(res sql.Result, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// markInterrupted looks for the processes of runs without an end. Only those of
// this machine can be asked for.
func markInterrupted(ctx context.Context, db *sql.DB, origins map[string]bool) error {
	rows, err := db.QueryContext(ctx, "select origin_id, run_id, pid, process_start from runs where end_event_id is null and pid > 0 and outcome = 'unknown'")
	if err != nil {
		return err
	}
	var gone [][2]string
	for rows.Next() {
		var origin, run string
		var pid int
		var start int64
		if err := rows.Scan(&origin, &run, &pid, &start); err != nil {
			return errors.Join(err, rows.Close())
		}
		if origins[origin] && rundb.StateOf(pid, start) == rundb.ProcessGone {
			gone = append(gone, [2]string{origin, run})
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	for _, run := range gone {
		if _, err := db.ExecContext(ctx, "update runs set outcome = 'interrupted' where origin_id = ? and run_id = ? and end_event_id is null", run[0], run[1]); err != nil {
			return err
		}
	}
	return nil
}
