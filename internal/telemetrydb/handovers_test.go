package telemetrydb

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/bogusyogi/rightkit/rundb"

	"github.com/Orthic-Labs/legion/internal/telemetry"
)

func handover(kind, to string, answered *bool, at time.Time) rundb.Record {
	r := recordOf("here", "this", kind, at, "")
	r.Data, _ = json.Marshal(telemetry.Handover{Name: "gate", To: to, Answered: answered})
	return r
}

func TestAHandedOverCallCountsOnce(t *testing.T) {
	at, yes, no := time.Now().Add(-time.Hour), true, false
	older := func(parent string, ended bool) []rundb.Record {
		all := []rundb.Record{recordOf("here", "older", telemetry.Started, at, "")}
		if ended {
			all = append(all, recordOf("here", "older", telemetry.Finished, at.Add(time.Second), rundb.Pass))
		}
		for i := range all {
			all[i].ParentRunID = parent
		}
		return all
	}
	this := []rundb.Record{recordOf("here", "this", telemetry.Started, at, ""), recordOf("here", "this", telemetry.Finished, at.Add(2*time.Second), rundb.Fail)}
	join := func(parts ...[]rundb.Record) (all []rundb.Record) {
		for _, p := range parts {
			all = append(all, p...)
		}
		return all
	}
	handed := func(to string, answered *bool) []rundb.Record {
		all := []rundb.Record{handover(telemetry.Handed, to, nil, at)}
		if answered != nil {
			all = append(all, handover(telemetry.HandedBack, to, answered, at.Add(time.Second)))
		}
		return all
	}
	for name, c := range map[string]struct {
		records              []rundb.Record
		runs, passed, failed int
		want                 Handovers
	}{
		"1.0.30 answers":                        {join(handed("1.0.30", &yes), older("this", true)), 1, 1, 0, Handovers{Count: 1}},
		"1.0.29 answers":                        {join(handed("1.0.29", &yes), older("", true)), 1, 1, 0, Handovers{Count: 1}},
		"1.0.23 answers and keeps no record":    {handed("1.0.23", &yes), 0, 0, 0, Handovers{Count: 1, NoRecord: 1}},
		"1.0.30 answers and its record is lost": {handed("1.0.30", &yes), 0, 0, 0, Handovers{Count: 1, NoRecord: 1}},
		"1.0.30 hangs":                          {join(handed("1.0.30", &no), older("this", false), this), 1, 0, 1, Handovers{Count: 1, NoAnswer: 1}},
		"1.0.30 ends and hangs":                 {join(handed("1.0.30", &no), older("this", true), this), 1, 0, 1, Handovers{Count: 1, NoAnswer: 1}},
		"1.0.29 ends and hangs":                 {join(handed("1.0.29", &no), older("", true), this), 2, 1, 1, Handovers{Count: 1, NoAnswer: 1, MaybeTwice: 1}},
		"1.0.23 hangs":                          {join(handed("1.0.23", &no), this), 1, 0, 1, Handovers{Count: 1, NoAnswer: 1}},
		"a version that cannot be read":         {handed("odd", &yes), 0, 0, 0, Handovers{Count: 1, NoRecord: 1}},
		"this release ends while it waits":      {join(handed("1.0.30", nil), older("this", false)), 1, 0, 0, Handovers{Count: 1, Unknown: 1}},
	} {
		t.Run(name, func(t *testing.T) {
			for how := range 3 { // at once, one by one, and one by one backwards
				home := t.TempDir()
				db := open(Homes{home}, map[string]bool{"here": true}, &Took{})
				for i := range c.records {
					r := c.records[i]
					if how == 2 {
						r = c.records[len(c.records)-1-i]
					}
					put(t, home, r)
					if how == 0 && i < len(c.records)-1 {
						continue
					}
					s, _, err := db.Sync(t.Context())
					if err != nil {
						t.Fatal(err)
					}
					if i == len(c.records)-1 {
						for _, since := range []string{"", rundb.Stamp(at.Add(-time.Minute))} { // from the totals, and from single runs
							o, err := Look(t.Context(), s.DB, Homes{home}, "", Scope{Since: since})
							by := map[string]int{}
							for _, one := range o.Outcomes {
								by[one.Name] = one.Count
							}
							if err != nil || o.Runs != c.runs || by[rundb.Pass] != c.passed || by[rundb.Fail] != c.failed || o.Handovers != c.want {
								t.Errorf("way %d, since %q: %d runs, %v, %+v, %v", how, since, o.Runs, o.Outcomes, o.Handovers, err)
							}
						}
					}
					if err := s.Close(); err != nil {
						t.Fatal(err)
					}
				}
			}
		})
	}
}
