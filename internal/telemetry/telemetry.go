// Package telemetry records what Legion does in the journal that `legion
// telemetry` reads. A hook uses it, so it opens no database, takes no lock and
// tries nothing twice: when a record cannot be written, the work goes on.
package telemetry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/bogusyogi/rightkit/rundb"

	"github.com/Orthic-Labs/legion/internal/productstatus"
)

// Off is the variable that switches recording off with the value "off".
const Off = "LEGION_TELEMETRY"

// Kinds of the two records of a run, after "legion." and its source.
const (
	Started  = ".started"
	Finished = ".finished"
)

// Kinds of the two records of a hand-over: a hook call that an older release
// answers, because its session began under that one. The call is that release's
// run. This release records only that it was handed over and whether an answer came.
const (
	Handed     = ".handed"
	HandedBack = ".handed-back"
)

// ParentEnv tells the program that a call is handed to which run hands it over.
const ParentEnv = "LEGION_PARENT_RUN"

// What a run answered. It never says whether the run itself went well.
const (
	Allow = "allow"
	Deny  = "deny"
	Nudge = "nudge"
	None  = "none"
)

// shownStep is how long a check may take before it is recorded for that alone.
const shownStep = 50 * time.Millisecond

// Folder holds the journal and the id of this machine.
func Folder(home string) string { return filepath.Join(home, ".legion", "telemetry") }

// Journal is where runs are recorded.
func Journal(home string) rundb.Journal {
	return rundb.Journal{Dir: filepath.Join(Folder(home), "journal")}
}

// Who says which run it is.
type Who struct {
	Source, Name     string // hook, git-hook or cli, and the event or command
	Harness, Model   string
	Session, Agent   string
	Repo             string
	Tool, ToolCallID string
	GateRun          string // the id that Gate gave its run, never a guess
}

// Handover is the Data of the records of a hand-over.
type Handover struct {
	Name     string `json:"name"`
	To       string `json:"to_version"`
	Answered *bool  `json:"answered,omitempty"` // only of the second record
}

// Step is one check of a run that acted, failed or was slow.
type Step struct {
	Name     string  `json:"name"`
	MS       float64 `json:"ms"`
	Outcome  string  `json:"outcome"`
	Decision string  `json:"decision,omitempty"`
	Code     string  `json:"code,omitempty"`
	Says     string  `json:"says,omitempty"`
}

// Begun is the Data of the first record of a run.
type Begun struct {
	Name    string `json:"name"`
	Source  string `json:"source,omitempty"`
	Agent   string `json:"agent,omitempty"`
	Tool    string `json:"tool,omitempty"`
	PID     int    `json:"pid,omitempty"`
	Process int64  `json:"process_start,omitempty"`
}

// Ended is the Data of its second record. Passed names the checks that ran and
// had nothing to report: they show that a fault is gone.
type Ended struct {
	Name     string   `json:"name"`
	Source   string   `json:"source,omitempty"`
	Agent    string   `json:"agent,omitempty"`
	Tool     string   `json:"tool,omitempty"`
	Decision string   `json:"decision,omitempty"`
	Code     string   `json:"code,omitempty"`
	Exit     *int     `json:"exit_code,omitempty"`
	Says     string   `json:"says,omitempty"`
	Steps    []Step   `json:"steps,omitempty"`
	Passed   []string `json:"passed,omitempty"`
	acts
	Left int `json:"left_out,omitempty"` // steps and acts that did not fit
}

// Run is one run of Legion. A nil Run records nothing. Start, Step and End are
// called from one goroutine; what a check did may come from another.
type Run struct {
	home, file, origin string
	id, parent         string
	began              time.Time
	who                Who
	started, ended     bool
	steps              []Step
	passed             []string

	mu  sync.Mutex
	did acts
}

// New prepares the record of a run that began at a time, and writes nothing.
func New(home string, began time.Time) *Run {
	if home == "" || strings.EqualFold(os.Getenv(Off), "off") {
		return nil
	}
	r := &Run{home: home, id: rundb.NewID(), began: began}
	if parent := os.Getenv(ParentEnv); isID.MatchString(parent) {
		r.parent = parent
	}
	_ = os.Unsetenv(ParentEnv) // it is of this run, not of what this run starts
	return r
}

var isID = regexp.MustCompile(`^[0-9a-f]{32}$`)

// ID is the id of a run, "" when none is recorded.
func (r *Run) ID() string {
	if r == nil {
		return ""
	}
	return r.id
}

type key struct{}

// With hands a run to the code that does its work.
func With(ctx context.Context, r *Run) context.Context {
	if r == nil {
		return ctx
	}
	return context.WithValue(ctx, key{}, r)
}

// Start writes the first record. It is called once it is sure that this program
// does the work, and does nothing the second time.
func (r *Run) Start(who Who) {
	if r == nil || r.started {
		return
	}
	r.started = true
	r.of(who)
	pid := os.Getpid()
	r.write(r.record(Started, r.began, Begun{who.Name, who.Source, who.Agent, who.Tool, pid, rundb.ProcessStart(pid)}))
}

// of says whose run it is. Its repository is named as every machine names it.
func (r *Run) of(who Who) {
	r.who = who
	r.who.Repo = rundb.NameRepo(who.Repo)
	r.origin = origin(Folder(r.home))
	r.file = Journal(r.home).File(who.Session, r.began)
}

// Hand records that the work goes to the program of another release. It is no
// run: that program records its own, and Start follows here only when it gives
// no answer.
func (r *Run) Hand(who Who, to string) {
	if r == nil {
		return
	}
	r.of(who)
	r.write(r.record(Handed, time.Now(), Handover{Name: who.Name, To: to}))
}

// HandBack records whether that program answered.
func (r *Run) HandBack(to string, answered bool) {
	if r == nil {
		return
	}
	r.write(r.record(HandedBack, time.Now(), Handover{r.who.Name, to, &answered}))
}

// Step keeps how a check ended. acted says that it answered with something.
func (r *Run) Step(name string, took time.Duration, decision, code string, acted bool, err error) {
	if r == nil {
		return
	}
	outcome := OutcomeOf(err)
	if err == nil && !acted && took < shownStep {
		r.passed = append(r.passed, name)
		return
	}
	step := Step{Name: name, MS: ms(took), Outcome: outcome, Decision: decision, Code: code}
	if err != nil {
		step.Says = rundb.Cut(rundb.Redact(err.Error()), 300)
	}
	r.steps = append(r.steps, step)
}

// End writes the second record, once the answer was sent.
func (r *Run) End(decision, code string, exit int, err error) {
	if r == nil || !r.started || r.ended {
		return
	}
	r.ended = true
	outcome := OutcomeOf(err)
	data := Ended{Name: r.who.Name, Source: r.who.Source, Agent: r.who.Agent, Tool: r.who.Tool, Decision: decision, Code: code, Exit: &exit, Steps: r.steps, Passed: r.passed, acts: r.done()}
	failed := false
	for _, s := range r.steps {
		failed = failed || s.Outcome != rundb.Pass
	}
	if err != nil && !failed { // else its step says it
		data.Says = rundb.Excerpt(err.Error())
	}
	if err == nil && exit != 0 {
		outcome, data.Says = rundb.Fail, fmt.Sprint("it ended with exit code ", exit)
	}
	took := ms(time.Since(r.began))
	for {
		e := r.record(Finished, time.Now(), data)
		e.Outcome, e.DurationMS = outcome, &took
		if !errors.Is(r.write(e), rundb.ErrTooLong) {
			return
		}
		switch n := len(data.Steps); {
		case n > 0:
			data.Left += n - n/2
			data.Steps = data.Steps[:n/2]
		case data.Says != "" || data.Passed != nil:
			data.Says, data.Passed = "", nil
		default:
			left, more := data.drop()
			if !more {
				return
			}
			data.Left += left
		}
	}
}

// OutcomeOf gives the A4 outcome of a run or check that ended in this way.
func OutcomeOf(err error) string {
	switch {
	case err == nil:
		return rundb.Pass
	case errors.Is(err, context.DeadlineExceeded):
		return rundb.Timeout
	case errors.Is(err, context.Canceled):
		return rundb.Cancelled
	}
	return rundb.Fail
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func (r *Run) record(what string, at time.Time, data any) rundb.Record {
	raw, _ := json.Marshal(data)
	return rundb.Record{
		Schema: rundb.RecordVersion, Producer: "legion", ProducerVersion: productstatus.Version, OriginID: r.origin,
		EventID: rundb.NewID(), Kind: "legion." + r.who.Source + what, RunID: r.id, ParentRunID: r.parent, SessionID: r.who.Session,
		At: rundb.Stamp(at), Evidence: rundb.Observed, Repo: r.who.Repo, Harness: r.who.Harness, Model: r.who.Model,
		ToolCallID: r.who.ToolCallID, GateRunID: r.who.GateRun, Data: raw,
	}
}

func (r *Run) write(e rundb.Record) error { return rundb.Append(r.file, e) }

// Origin is the id of this machine, "" when nothing was recorded on it yet.
func Origin(home string) string {
	id, err := os.ReadFile(filepath.Join(Folder(home), "origin"))
	if err != nil || len(id) != 32 {
		return ""
	}
	return string(id)
}

// origin is the opaque id of this machine. The first run makes it: a link puts
// it in place whole, so that two first runs agree on one.
func origin(folder string) string {
	path := filepath.Join(folder, "origin")
	if id, err := os.ReadFile(path); err == nil && len(id) == 32 {
		return string(id)
	}
	part := path + "." + rundb.NewID()
	if os.MkdirAll(folder, 0o700) != nil || os.WriteFile(part, []byte(rundb.NewID()), 0o600) != nil {
		return ""
	}
	_ = os.Link(part, path)
	_ = os.Remove(part)
	id, err := os.ReadFile(path)
	if err != nil || len(id) != 32 {
		return ""
	}
	return string(id)
}
