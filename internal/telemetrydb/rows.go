package telemetrydb

import (
	"bufio"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/bogusyogi/rightkit/rundb"
	"github.com/bogusyogi/rightkit/rundb/parity"
	"github.com/bogusyogi/rightkit/rundb/store"
)

// Rows is everything that the database holds, as another reader of the same
// records must hold it before the database may go.
func Rows(ctx context.Context, db *sql.DB) ([]parity.Row, error) {
	checks := map[int64][]parity.Check{}
	if _, err := collect(ctx, db, func(rows *sql.Rows) (_ struct{}, err error) {
		var run int64
		var c parity.Check
		err = rows.Scan(&run, &c.Name, &c.MS, &c.Outcome, &c.Decision, &c.Code)
		checks[run] = append(checks[run], c)
		return struct{}{}, err
	}, "select run, name, duration_ms, outcome, decision, code from steps order by run, seq"); err != nil {
		return nil, err
	}
	all, err := collect(ctx, db, func(rows *sql.Rows) (r parity.Row, err error) {
		r.Row = parity.Run
		var id int64
		var start, end sql.NullString
		err = rows.Scan(&id, &r.Origin, &r.Run, &start, &end, &r.At, &r.MS, &r.Source, &r.Name, &r.Repo, &r.Session, &r.Tool, &r.Outcome, &r.Decision, &r.Code, &r.Version, &r.Gate, &r.Parent, &r.Replaced)
		r.Start, r.End, r.Checks = start.String, end.String, checks[id]
		return r, err
	}, "select id, origin_id, run_id, start_event_id, end_event_id, at, duration_ms, source, name, repo, session, tool, outcome, decision, code, version, gate_run_id, parent, replaced from runs")
	if err != nil {
		return nil, err
	}
	for _, more := range []struct {
		query string
		scan  func(*sql.Rows) (parity.Row, error)
	}{
		{`select device, repo, module, signature, first_at, last_at, count, coalesce((select p.last_at from passes p
			where p.module = f.module and p.repo = f.repo and p.device = f.device and p.last_at > f.last_at), '') from faults f`, func(rows *sql.Rows) (r parity.Row, err error) {
			r.Row = parity.Problem
			return r, rows.Scan(&r.Device, &r.Repo, &r.Name, &r.Signature, &r.FirstAt, &r.LastAt, &r.Count, &r.PassedAt)
		}},
		{"select origin_id, run_id, at, name, version, answered from handovers", func(rows *sql.Rows) (r parity.Row, err error) {
			r.Row = parity.Handover
			return r, rows.Scan(&r.Origin, &r.Run, &r.At, &r.Name, &r.To, &r.Answered)
		}},
		{"select event_id, digest from quarantine", func(rows *sql.Rows) (r parity.Row, err error) {
			r.Row = parity.Conflict
			return r, rows.Scan(&r.Event, &r.Digest)
		}},
		{"select path, offset, why from torn", func(rows *sql.Rows) (r parity.Row, err error) {
			r.Row = parity.Unread
			err = rows.Scan(&r.File, &r.Offset, &r.Why)
			r.File = filepath.Base(filepath.Dir(r.File)) + "/" + filepath.Base(r.File)
			return r, err
		}},
	} {
		rows, err := collect(ctx, db, more.scan, more.query)
		if err != nil {
			return nil, err
		}
		all = append(all, rows...)
	}
	return all, nil
}

// CheckMembrane compares equal event sets. The shared parity contract checks the
// latest pass. The recovery time shown to users can be an earlier pass.
func CheckMembrane(ctx context.Context, old string, homes Homes, input io.Reader, out io.Writer) error {
	h, err := readHistory(ctx, homes, input, false)
	if err != nil {
		return err
	}
	defer h.db.Close()
	before, err := Open(Homes{old}, nil).Read(ctx)
	if err != nil {
		return err
	}
	defer before.Close()
	if before.Snapshot {
		return errors.New("expected the exact legacy database, got a snapshot")
	}
	want, err := Rows(ctx, before.DB)
	if err != nil {
		return err
	}
	got, err := Rows(ctx, h.db)
	if err != nil {
		return err
	}
	differences := len(parity.Compare(want, got))
	fmt.Fprintf(out, "Reference rows %d, Membrane rows %d, differences %d\n", len(want), len(got), differences)
	for _, q := range []struct{ name, sql string }{
		{"events", "select event_id from events order by event_id"},
		{"recoveries", "select signature,repo,device,module,first_at,last_at,count,recovered_at from faults order by signature,repo,device"},
		{"passes", "select module,repo,device,last_at from passes order by module,repo,device"},
	} {
		n, original, err := tableDigest(ctx, before.DB, q.sql)
		if err != nil {
			return err
		}
		m, migrated, err := tableDigest(ctx, h.db, q.sql)
		if err != nil {
			return err
		}
		same := n == m && original == migrated
		fmt.Fprintf(out, "%s: %d vs %d, exact %t\n", q.name, n, m, same)
		if !same {
			differences++
		}
	}
	if differences != 0 || len(want) == 0 {
		return errors.New("Membrane parity not established")
	}
	return nil
}

func tableDigest(ctx context.Context, db *sql.DB, query string) (int, string, error) {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return 0, "", err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return 0, "", err
	}
	values := make([]string, len(cols))
	args := make([]any, len(cols))
	for i := range values {
		args[i] = &values[i]
	}
	sum := sha256.New()
	encoder := json.NewEncoder(sum)
	n := 0
	for rows.Next() {
		if err := rows.Scan(args...); err != nil {
			return 0, "", err
		}
		if err := encoder.Encode(values); err != nil {
			return 0, "", err
		}
		n++
	}
	return n, hex.EncodeToString(sum.Sum(nil)), rows.Err()
}

// MembraneRows checks a captured stream through the same projection as a live question.
func MembraneRows(ctx context.Context, homes Homes, input io.Reader) ([]parity.Row, error) {
	h, err := readHistory(ctx, homes, input, false)
	if err != nil {
		return nil, err
	}
	defer h.db.Close()
	return Rows(ctx, h.db)
}

// LiveRows are the rows of a home's database as the last sync left it.
func LiveRows(ctx context.Context, home string) (rows []parity.Row, err error) {
	s, err := Open(Homes{home}, nil).Read(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, s.Close()) }()
	return Rows(ctx, s.DB)
}

// ExportRows reads the exports of several devices in the order in which they are
// named, one import for each, and gives the rows. A device is called as its
// folder. The database is made in a folder that must not be there yet.
func ExportRows(ctx context.Context, work string, folders []string) (rows []parity.Row, err error) {
	if err := os.Mkdir(work, 0o700); err != nil {
		return nil, err
	}
	from := &exports{of: map[string]string{}}
	for _, folder := range folders {
		if err := from.add(folder); err != nil {
			return nil, err
		}
		if rows, err = read(ctx, openFrom(filepath.Join(work, "telemetry.db"), from, nil, &Took{})); err != nil {
			return nil, err
		}
	}
	return rows, nil
}

func read(ctx context.Context, db *store.Store) (rows []parity.Row, err error) {
	s, _, err := db.Sync(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, s.Close()) }()
	return Rows(ctx, s.DB)
}

// exports are folders that `legion telemetry export` made, one of each device.
type exports struct {
	all []journalFile
	of  map[string]string // the device of an origin
}

func (e *exports) files() ([]journalFile, error) { return e.all, nil }
func (e *exports) deviceOf(origin string) string { return e.of[origin] }

func (e *exports) add(folder string) (err error) {
	raw, err := os.ReadFile(filepath.Join(folder, rundb.ExportManifest))
	if err != nil {
		return err
	}
	var m rundb.Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return err
	}
	path := filepath.Join(folder, rundb.ExportRecords)
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	device, sum := filepath.Base(folder), sha256.New()
	lines := bufio.NewScanner(io.TeeReader(f, sum))
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var r struct {
			Origin string `json:"origin_id"`
		}
		if err := json.Unmarshal(lines.Bytes(), &r); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if was, known := e.of[r.Origin]; known && was != device {
			return fmt.Errorf("an origin is in the exports of both %s and %s", was, device)
		}
		e.of[r.Origin] = device
	}
	if err := lines.Err(); err != nil {
		return err
	}
	if hex.EncodeToString(sum.Sum(nil)) != m.SHA256 {
		return fmt.Errorf("%s is not what its manifest names", path)
	}
	info, err := f.Stat()
	if err != nil {
		return err
	}
	e.all = append(e.all, journalFile{JournalFile: rundb.JournalFile{Path: rundb.ExportRecords, Size: info.Size(), At: info.ModTime()}, in: rundb.Journal{Dir: folder}, key: path})
	return nil
}
