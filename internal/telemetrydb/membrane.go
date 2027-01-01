package telemetrydb

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"runtime"

	"github.com/bogusyogi/rightkit/rundb"

	"github.com/Orthic-Labs/legion/internal/state"
	"github.com/Orthic-Labs/legion/internal/telemetry"
)

const streamSchema = "membrane.run-history-legion-events/1"
const legacyRecords = "stored+legacy"

// history holds one query's working tables. Only Membrane opens its run store.
type historyRead struct {
	db         *sql.DB
	waiting    int64
	took       Took
	standalone bool
}

type streamHeader struct {
	Schema  string
	Origins []string
	Count   *int64
	Pending *int64 `json:"pending_bytes"`
	Records string
	Runs    *int64 `json:"legacy_runs"`
}

type envelope struct {
	ID     *int64  `json:"legacy_id"`
	Label  *string `json:"repo_label"`
	Record json.RawMessage
}

func installedHistory(ctx context.Context, homes Homes, exporting bool) (*historyRead, error) {
	account, err := user.Current()
	if err != nil {
		return nil, err
	}
	// telemetryHomes keeps an independent home apart from the OS account.
	// Never send its data to the account's importer or open that account's history.
	if len(homes) == 1 && filepath.Clean(account.HomeDir) != filepath.Clean(homes[0]) {
		return standaloneHistory(ctx, homes)
	}
	base, name := "", "membrane-run-history"
	switch runtime.GOOS {
	case "windows":
		base, name = os.Getenv("LOCALAPPDATA"), name+".exe"
	case "darwin":
		base = filepath.Join(account.HomeDir, "Library", "Application Support")
	default:
		return standaloneHistory(ctx, homes)
	}
	if !filepath.IsAbs(base) || len(homes) == 0 || filepath.Clean(account.HomeDir) != filepath.Clean(homes[0]) {
		return nil, errors.New("Membrane requires the enrolled primary account")
	}
	root := filepath.Join(base, "Orthic Labs")
	profile := filepath.Join(root, "Pulse")
	// A new installation has no historical run labels. Never silently discard
	// them on a migrated installation, even if a worker fails.
	_, sideErr := os.Stat(filepath.Join(profile, "run-history.legion-legacy.ndjson"))
	_, oldErr := os.Stat(filepath.Join(account.HomeDir, ".legion", "telemetry.db"))
	args := []string{"legion-events", "--state", profile, "--home", account.HomeDir}
	legacy := !os.IsNotExist(oldErr) || !os.IsNotExist(sideErr)
	if legacy {
		args = append(args, "--with-legacy")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := state.Command(ctx, root, filepath.Join(root, "Membrane", "bin", name), args...)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start Membrane run history: %w", err)
	}
	h, err := readStream(ctx, homes, pipe, exporting, legacy)
	if err != nil {
		cancel()
	}
	if wait := cmd.Wait(); wait != nil {
		if h != nil {
			h.db.Close()
		}
		return nil, errors.Join(err, fmt.Errorf("Membrane legion-events: %w", wait))
	}
	return h, err
}

// A portable home with no account service has its journal but no persistent index.
// A failure of an enrolled Membrane profile must never take this path.
func standaloneHistory(ctx context.Context, homes Homes) (*historyRead, error) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	h := &historyRead{db: db, standalone: true}
	if _, err = db.ExecContext(ctx, "pragma temp_store=memory;"+schema); err == nil {
		err = fill(ctx, db, homes, homes.origins(), &h.took)
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	return h, nil
}

func (s streamHeader) check(homes Homes, legacy bool) (map[string]bool, error) {
	if s.Schema != streamSchema || (legacy && s.Records != legacyRecords) || s.Count == nil || *s.Count < 0 ||
		s.Pending == nil || *s.Pending < 0 || s.Runs == nil || *s.Runs < 0 || *s.Runs > *s.Count {
		return nil, errors.New("invalid Membrane history header")
	}
	here := homes.origins()
	if len(here) != len(homes) || len(here) != len(s.Origins) || len(here) == 0 || s.Origins[0] != telemetry.Origin(homes[0]) {
		return nil, errors.New("Membrane and Legion profile enrollment differs")
	}
	seen := map[string]bool{}
	for _, id := range s.Origins {
		if _, err := hex.DecodeString(id); err != nil || seen[id] || !here[id] {
			return nil, errors.New("unexpected Membrane origin")
		}
		seen[id] = true
	}
	return here, nil
}

func readHistory(ctx context.Context, homes Homes, input io.Reader, exporting bool) (*historyRead, error) {
	return readStream(ctx, homes, input, exporting, true)
}

func readStream(ctx context.Context, homes Homes, input io.Reader, exporting, legacy bool) (*historyRead, error) {
	scan := bufio.NewScanner(input)
	scan.Buffer(make([]byte, 64<<10), 1<<20)
	var header streamHeader
	if !scan.Scan() || json.Unmarshal(scan.Bytes(), &header) != nil {
		return nil, errors.New("missing Membrane history header")
	}
	if !legacy {
		if header.Records != "stored" || header.Runs != nil {
			return nil, errors.New("unexpected Membrane history format")
		}
		header.Runs = new(int64)
	}
	here, err := header.check(homes, legacy)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	h := &historyRead{db: db, waiting: *header.Pending}
	if err := h.project(ctx, scan, header, here, exporting); err != nil {
		db.Close()
		return nil, err
	}
	return h, nil
}

// project applies Legion's run, check and recovery rules in Membrane's order.
// No query or export sees an unconfirmed prefix.
func (h *historyRead) project(ctx context.Context, scan *bufio.Scanner, header streamHeader, here map[string]bool, exporting bool) error {
	if _, err := h.db.ExecContext(ctx, "pragma temp_store=memory;"+schema); err != nil {
		return err
	}
	all, err := loadFaults(ctx, h.db, here)
	if err != nil {
		return err
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	s, err := prepare(ctx, tx)
	if err != nil {
		return err
	}
	s.names = map[string]string{}
	days := daily{}
	if exporting {
		if _, err := tx.ExecContext(ctx, "create table export_records(line blob not null)"); err != nil {
			return err
		}
	}
	var order runOrder
	part := make([]event, 0, 512)
	for i := int64(0); i < *header.Count; i++ {
		var e envelope
		if !scan.Scan() {
			return errors.New("incomplete Membrane history")
		}
		if header.Records == legacyRecords {
			if json.Unmarshal(scan.Bytes(), &e) != nil {
				return errors.New("invalid Membrane envelope")
			}
		} else {
			e.Record = scan.Bytes()
		}
		r, err := rundb.Decode(e.Record)
		if err != nil || r.Producer != "legion" || !here[r.OriginID] || !order.accept(e, r) {
			return fmt.Errorf("invalid Membrane record at position %d", i+1)
		}
		if e.Label != nil {
			r.Repo = *e.Label
		} else {
			r.Repo = s.repoName(r.Repo)
		}
		if exporting {
			if _, err := tx.ExecContext(ctx, "insert into export_records values (?)", []byte(e.Record)); err != nil {
				return err
			}
		}
		digest := short(e.Record)
		if err := s.record(ctx, r, digest, all, days, &h.took); err != nil {
			return err
		}
		h.took.Records++
		part = append(part, event{r, digest})
		if len(part) == cap(part) || i+1 == *header.Count {
			if err := keep(ctx, tx, part); err != nil {
				return err
			}
			part = part[:0]
			for run := range s.held {
				if err := s.begin(ctx, run, &h.took); err != nil {
					return err
				}
			}
		}
	}
	var end struct {
		Schema string
		End    bool
		Count  *int64
	}
	if !scan.Scan() || json.Unmarshal(scan.Bytes(), &end) != nil || !end.End || end.Schema != streamSchema ||
		end.Count == nil || *end.Count != *header.Count || order.n != *header.Runs || scan.Scan() || scan.Err() != nil {
		return errors.New("Membrane history receipt does not match its records")
	}
	if err := errors.Join(all.save(ctx, tx), days.save(ctx, tx)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return finishHistory(ctx, h.db, here)
}

type runOrder struct {
	id, n             int64
	origin, run, repo string
	unmapped          bool
}

func (o *runOrder) accept(e envelope, r rundb.Record) bool {
	if e.ID == nil {
		o.unmapped = true
		return e.Label == nil
	}
	if o.unmapped || *e.ID <= 0 || *e.ID < o.id || e.Label == nil || r.RunID == "" {
		return false
	}
	if *e.ID == o.id {
		return r.OriginID == o.origin && r.RunID == o.run && *e.Label == o.repo
	}
	o.id, o.origin, o.run, o.repo = *e.ID, r.OriginID, r.RunID, *e.Label
	o.n++
	return true
}
