package telemetrydb

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/Orthic-Labs/legion/internal/hooks"
	"github.com/Orthic-Labs/legion/internal/telemetry"
)

// skillKinds are the actions about a skill, in the order in which they can come.
var skillKinds = []string{telemetry.SkillRequested, telemetry.SkillSuggested, telemetry.SkillSuppressed, telemetry.SkillCalled, telemetry.SkillFileRead, telemetry.SkillLoaded}

const (
	noReads = "Legion's hooks do not cover file reads"
	noLoad  = "no harness confirms that a skill was loaded"
)

// unseen says what Legion cannot observe in a harness, and why. What is not
// here is observed.
func unseen(harness, event string) string {
	switch event {
	case telemetry.SkillFileRead:
		return noReads
	case telemetry.SkillLoaded:
		return noLoad
	case telemetry.SkillCalled:
		if harness != hooks.HostClaude {
			return "its hooks do not cover the Skill tool"
		}
	case "squeeze":
		switch harness {
		case hooks.HostCodeRight:
			return "it does not send tool results to hooks"
		case hooks.HostAgy, hooks.HostGrok:
			return "Legion does not shorten outputs there"
		}
	}
	return ""
}

var harnesses = []string{hooks.HostClaude, hooks.HostCodex, hooks.HostAgy, hooks.HostMuse, hooks.HostCodeRight, hooks.HostGrok}

func saveCoverage(ctx context.Context, db *sql.DB) error {
	for _, harness := range harnesses {
		for _, event := range append([]string{"squeeze"}, skillKinds...) {
			why := unseen(harness, event)
			if _, err := db.ExecContext(ctx, `insert into coverage values (?, ?, ?, ?) on conflict do update set observed = excluded.observed, why = excluded.why
				where observed <> excluded.observed or why <> excluded.why`, harness, event, why == "", why); err != nil {
				return err
			}
		}
	}
	return nil
}

// Skill is how often something happened with one skill in one harness. NotSeen
// has the kinds that Legion cannot observe there, with the reason.
type Skill struct {
	Harness string            `json:"harness"`
	Name    string            `json:"skill"`
	Counts  map[string]int    `json:"counts"`
	NotSeen map[string]string `json:"not_observed"`
}

func skills(ctx context.Context, db *sql.DB, s Scope) ([]Skill, error) {
	type row struct {
		harness, skill, kind string
		count                int
	}
	args := s.args()
	for _, kind := range skillKinds {
		args = append(args, kind)
	}
	rows, err := collect(ctx, db, func(rows *sql.Rows) (r row, err error) { return r, rows.Scan(&r.harness, &r.skill, &r.kind, &r.count) },
		"select harness, code, kind, count(*) from actions where"+inScope+"and kind in (?"+strings.Repeat(", ?", len(skillKinds)-1)+") group by 1, 2, 3 order by 1, 2", args...)
	if err != nil {
		return nil, err
	}
	all := []Skill{}
	for _, r := range rows {
		if n := len(all); n == 0 || all[n-1].Harness != r.harness || all[n-1].Name != r.skill {
			all = append(all, Skill{r.harness, r.skill, map[string]int{}, map[string]string{}})
		}
		all[len(all)-1].Counts[r.kind] = r.count
	}
	hidden, err := collect(ctx, db, func(rows *sql.Rows) (r [3]string, err error) { return r, rows.Scan(&r[0], &r[1], &r[2]) }, "select harness, event, why from coverage where observed = 0")
	if err != nil {
		return nil, err
	}
	for _, skill := range all {
		for _, h := range hidden {
			if h[0] == skill.Harness && strings.HasPrefix(h[1], "skill.") {
				skill.NotSeen[h[1]] = h[2]
			}
		}
	}
	return all, nil
}

func showSkills(say func(string, ...any), all []Skill) {
	if len(all) == 0 {
		say("Nothing was recorded about skills.")
		return
	}
	line, reasons := "HARNESS\tSKILL", map[string]bool{}
	for _, kind := range skillKinds {
		line += "\t" + strings.ToUpper(strings.TrimPrefix(kind, "skill."))
	}
	say("%s", line)
	for _, s := range all {
		cells := []any{s.Harness, s.Name}
		for _, kind := range skillKinds {
			if why := s.NotSeen[kind]; why != "" {
				cells, reasons[s.Harness+", "+strings.TrimPrefix(kind, "skill.")+": "+why] = append(cells, "not observed"), true
			} else {
				cells = append(cells, s.Counts[kind])
			}
		}
		say("%v"+strings.Repeat("\t%v", len(cells)-1), cells...)
	}
	say("\nNot observed:")
	for _, harness := range harnesses {
		for _, kind := range skillKinds {
			if line := harness + ", " + strings.TrimPrefix(kind, "skill.") + ": " + unseen(harness, kind); reasons[line] {
				say("  %s", line)
			}
		}
	}
}

// Found is a text that a search met, once for each place and name.
type Found struct {
	LastAt string `json:"last_at"`
	Where  string `json:"where"`
	Name   string `json:"name"`
	Count  int    `json:"count"`
	Text   string `json:"text"`
}

func find(ctx context.Context, db *sql.DB, s Scope, text string) ([]Found, error) {
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("there is nothing to look for")
	}
	like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(text) + "%"
	var args []any
	for range 4 {
		args = append(append(args, s.args()...), like, like, like)
	}
	return collect(ctx, db, func(rows *sql.Rows) (f Found, err error) {
		return f, rows.Scan(&f.LastAt, &f.Where, &f.Name, &f.Count, &f.Text)
	},
		`select max(at), 'check', name, count(*), trim(code || ' ' || says) from steps where`+inScope+`and (code like ? escape '\' or says like ? escape '\' or name like ? escape '\') group by name, code, says
		union all select max(at), 'action', kind, count(*), trim(code || ' ' || reason) from actions where`+inScope+`and (code like ? escape '\' or reason like ? escape '\' or kind like ? escape '\') group by kind, code, reason
		union all select max(at), 'output', program, count(*), source_ref from outputs where`+inScope+`and (sha256 like ? escape '\' or program like ? escape '\' or source_ref like ? escape '\') group by program, source_ref
		union all select max(last_at), 'problem', module, sum(count), example from (select last_at as at, * from faults) where`+inScope+`and (example like ? escape '\' or module like ? escape '\' or signature like ? escape '\') group by module, example
		order by 1 desc limit 50`, args...)
}
