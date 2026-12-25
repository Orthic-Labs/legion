package telemetrydb

import (
	"cmp"
	"context"
	"database/sql"
	"maps"
	"math"
	"slices"
	"strings"
)

// day is a group of finished runs, or of their checks, whose times are close.
// A finished run belongs to the UTC day on which it ended. A question reads whole
// days from these totals, and single runs only for the day in which it begins.
type day struct {
	Day, What, Name, Version, Repo, Outcome, Decision string
	Bucket                                            int
}

type total struct {
	count   int
	longest float64
}

type daily map[day]total

const perDoubling = 8 // buckets: a time read from one is at most 4.5% off

func bucketOf(ms float64) int { return int(math.Round(perDoubling * math.Log2(max(ms, 0.1)))) }

func (d daily) add(g day, ms float64) {
	g.Bucket = bucketOf(ms)
	d.put(g, total{1, ms})
}

func (d daily) put(g day, more total) {
	was := d[g]
	d[g] = total{was.count + more.count, max(was.longest, more.longest)}
}

func (d daily) save(ctx context.Context, tx *sql.Tx) error {
	if len(d) == 0 {
		return nil
	}
	put, err := tx.PrepareContext(ctx, `insert into daily values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		on conflict do update set count = count + excluded.count, longest = max(longest, excluded.longest)`)
	if err != nil {
		return err
	}
	for g, t := range d {
		if _, err := put.ExecContext(ctx, g.Day, g.What, g.Name, g.Version, g.Repo, g.Outcome, g.Decision, g.Bucket, t.count, t.longest); err != nil {
			return err
		}
	}
	clear(d)
	return nil
}

// finished adds up the finished runs of a scope, without their day and repository.
func finished(ctx context.Context, db *sql.DB, s Scope) (daily, error) {
	all := daily{}
	first := "" // the day of which only a part is in the scope
	if len(s.Since) > 10 {
		first = s.Since[:10]
	}
	detail, err := detailFrom(ctx, db)
	if err != nil {
		return nil, err
	}
	from := first
	if first < detail {
		first = "" // its single runs are gone: the whole day counts
	} else if first != "" {
		from += "~" // after that day
	}
	rows, err := db.QueryContext(ctx, `select what, name, version, outcome, decision, bucket, sum(count), max(longest) from daily
		where day >= ? and (? = '' or repo = ?) group by 1, 2, 3, 4, 5, 6`, from, s.Repo, s.Repo)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var g day
		var t total
		if err := rows.Scan(&g.What, &g.Name, &g.Version, &g.Outcome, &g.Decision, &g.Bucket, &t.count, &t.longest); err != nil {
			return nil, err
		}
		all[g] = t
	}
	if err := rows.Err(); err != nil || first == "" {
		return all, err
	}
	single, err := db.QueryContext(ctx, `select 'run', name, version, outcome, decision, duration_ms from runs where replaced = 0 and day = ? and at >= ? and (? = '' or repo = ?)
		union all select 'check', name, version, outcome, decision, duration_ms from steps where day = ? and at >= ? and (? = '' or repo = ?)`,
		first, s.Since, s.Repo, s.Repo, first, s.Since, s.Repo, s.Repo)
	if err != nil {
		return nil, err
	}
	defer single.Close()
	for single.Next() {
		var g day
		var ms float64
		if err := single.Scan(&g.What, &g.Name, &g.Version, &g.Outcome, &g.Decision, &ms); err != nil {
			return nil, err
		}
		all.add(g, ms)
	}
	return all, single.Err()
}

// counts gives the finished runs by one of their fields, or the "unended" ones.
func (d daily) counts(what string, field func(day) string) map[string]int {
	by := map[string]int{}
	for g, t := range d {
		if g.What == what {
			by[field(g)] += t.count
		}
	}
	return by
}

func ranked(by map[string]int) []Count {
	all := []Count{}
	for _, name := range slices.Sorted(maps.Keys(by)) {
		all = append(all, Count{name, by[name]})
	}
	slices.SortStableFunc(all, func(a, b Count) int { return cmp.Compare(b.Count, a.Count) })
	return all
}

// slowest gives the hooks, commands and checks with the longest times first.
func (d daily) slowest(most int) []Slow {
	type key struct{ what, name, version string }
	buckets, longest := map[key]map[int]int{}, map[key]float64{}
	for g, t := range d {
		if g.What == "unended" {
			continue
		}
		k := key{g.What, g.Name, g.Version}
		if buckets[k] == nil {
			buckets[k] = map[int]int{}
		}
		buckets[k][g.Bucket] += t.count
		longest[k] = max(longest[k], t.longest)
	}
	all := []Slow{}
	for k, by := range buckets {
		one := Slow{What: k.what, Name: k.name, Version: k.version, Longest: longest[k]}
		for _, n := range by {
			one.Count += n
		}
		at := func(share int) float64 {
			seen, want := 0, (one.Count*share+99)/100
			for _, b := range slices.Sorted(maps.Keys(by)) {
				if seen += by[b]; seen >= want {
					return min(math.Exp2(float64(b)/perDoubling), one.Longest)
				}
			}
			return one.Longest
		}
		one.Middle, one.P95 = at(50), at(95)
		all = append(all, one)
	}
	slices.SortFunc(all, func(a, b Slow) int {
		return cmp.Or(cmp.Compare(b.P95, a.P95), strings.Compare(a.Name, b.Name), strings.Compare(a.Version, b.Version), strings.Compare(a.What, b.What))
	})
	return all[:min(most, len(all))]
}
