package telemetrydb

import (
	"cmp"
	"context"
	"database/sql"

	"github.com/bogusyogi/rightkit/rundb"
)

type place struct{ module, repo, device string }

type fault struct {
	signature, module, repo, device, example string
	first, last, recovered                   string
	count                                    int
	dirty                                    bool
}

// faults holds every fault and the last pass of every check while a sync runs.
// Files are read in no order of time, so each step compares times and never
// takes the last one read for the newest. A pass says nothing about another
// repository or device.
type faults struct {
	bySignature map[place]*fault // a signature stands in module here
	byModule    map[place][]*fault
	passes      map[place]string
	newer       map[place]bool // passes to save
	here        map[string]bool
	name        func(origin string) string // of another device
}

// device is "" for this machine: each of its home folders has an id of its own.
// An origin of which no device is known is one by itself.
func (all *faults) device(origin string) string {
	if all.here[origin] {
		return ""
	}
	if all.name != nil {
		return cmp.Or(all.name(origin), origin)
	}
	return origin
}

func loadFaults(ctx context.Context, db *sql.DB, here map[string]bool) (*faults, error) {
	all := &faults{map[place]*fault{}, map[place][]*fault{}, map[place]string{}, map[place]bool{}, here, nil}
	rows, err := db.QueryContext(ctx, "select signature, repo, device, module, example, first_at, last_at, count, recovered_at from faults")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		f := &fault{}
		if err := rows.Scan(&f.signature, &f.repo, &f.device, &f.module, &f.example, &f.first, &f.last, &f.count, &f.recovered); err != nil {
			return nil, err
		}
		all.add(f)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	passes, err := db.QueryContext(ctx, "select module, repo, device, last_at from passes")
	if err != nil {
		return nil, err
	}
	defer passes.Close()
	for passes.Next() {
		var p place
		var at string
		if err := passes.Scan(&p.module, &p.repo, &p.device, &at); err != nil {
			return nil, err
		}
		all.passes[p] = at
	}
	return all, passes.Err()
}

func (all *faults) add(f *fault) {
	all.bySignature[place{f.signature, f.repo, f.device}] = f
	at := place{f.module, f.repo, f.device}
	all.byModule[at] = append(all.byModule[at], f)
}

// ended takes in how a check ended. A run that was cancelled says nothing about it.
func (all *faults) ended(module, repo, origin, at, outcome, says string) {
	device := all.device(origin)
	where := place{module, repo, device}
	switch outcome {
	case rundb.Pass:
		if at > all.passes[where] {
			all.passes[where], all.newer[where] = at, true
		}
		for _, f := range all.byModule[where] {
			if at > f.last && (f.recovered == "" || at < f.recovered) {
				f.recovered, f.dirty = at, true
			}
		}
	case rundb.Fail, rundb.Timeout:
		if says == "" {
			says = outcome
		}
		signature := rundb.SignatureOf(module + ": " + says)
		f := all.bySignature[place{signature, repo, device}]
		if f == nil {
			f = &fault{signature: signature, module: module, repo: repo, device: device, example: says, first: at, last: at}
			all.add(f)
		}
		f.count++
		f.dirty = true
		f.first, f.last = min(f.first, at), max(f.last, at)
		if f.recovered <= f.last {
			f.recovered = ""
		}
		if pass := all.passes[where]; f.recovered == "" && pass > f.last {
			f.recovered = pass
		}
	}
}

func (all *faults) save(ctx context.Context, tx *sql.Tx) error {
	for _, f := range all.bySignature {
		if !f.dirty {
			continue
		}
		if _, err := tx.ExecContext(ctx, "replace into faults values (?, ?, ?, ?, ?, ?, ?, ?, ?)", f.signature, f.repo, f.device, f.module, f.example, f.first, f.last, f.count, f.recovered); err != nil {
			return err
		}
		f.dirty = false
	}
	for p := range all.newer {
		if _, err := tx.ExecContext(ctx, "replace into passes values (?, ?, ?, ?)", p.module, p.repo, p.device, all.passes[p]); err != nil {
			return err
		}
	}
	clear(all.newer)
	return nil
}
