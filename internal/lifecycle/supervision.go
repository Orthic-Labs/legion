package lifecycle

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/Orthic-Labs/legion/internal/state"
)

// Ported from core/lib/supervision.py: single-use supervision of explicitly
// selected local worker commands. Hooks only inspect the receipt; only the
// foreground supervise command runs a plan.

// Supervision is the supervision status of a task.
type Supervision struct {
	State string
	// Record is the status record as stored (or a minimal one when pending
	// or stale); it is what lg-task prints.
	Record state.OMap
}

func (s *Store) projectRoot() string {
	if s.Proj != "" {
		return s.Proj
	}
	return state.ProjectRoot("", nil)
}

func (s *Store) supervisionDir(tid string) string {
	return filepath.Join(filepath.Dir(s.Path()), "supervision", state.SHA256Hex(tid))
}

func resolveLoose(path string) string {
	path = filepath.Clean(path)
	rest := ""
	cur := path
	for {
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			if rest == "" {
				return real
			}
			return filepath.Join(real, rest)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return path
		}
		if rest == "" {
			rest = filepath.Base(cur)
		} else {
			rest = filepath.Join(filepath.Base(cur), rest)
		}
		cur = parent
	}
}

func samePath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func relativeInside(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." {
		return false
	}
	return filepath.IsLocal(rel)
}

// artifactPath validates a project-relative evidence artifact name.
func artifactPath(root, name string) (string, error) {
	norm := strings.ReplaceAll(name, "\\", "/")
	if name == "" || filepath.IsAbs(name) || strings.HasPrefix(norm, "/") || strings.Contains(name, ":") {
		return "", errors.New("expected a project-relative artifact")
	}
	for _, part := range strings.Split(norm, "/") {
		if part == ".." {
			return "", errors.New("expected a project-relative artifact")
		}
	}
	path := filepath.Join(root, filepath.FromSlash(norm))
	if !samePath(resolveLoose(path), path) || !relativeInside(root, path) {
		return "", errors.New("artifact must stay inside project without links")
	}
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		if strings.EqualFold(part, ".git") {
			return "", errors.New("artifact may not be git metadata")
		}
	}
	return path, nil
}

const maxArtifactBytes = 4 * 1024 * 1024

// artifactDigest is the SHA-256 of a small regular evidence file, or "" when
// the file is missing or blank.
func artifactDigest(root, name string) (string, error) {
	path, err := artifactPath(root, name)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > maxArtifactBytes {
		return "", errors.New("expected a small regular evidence file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if strings.Trim(string(data), " \t\n\r\x0b\x0c") == "" {
		return "", nil
	}
	return state.SHA256Hex(string(data)), nil
}

func (s *Store) currentSupervision(tid string) (state.OMap, error) {
	row, err := s.Row("SELECT criteria_json, criteria_digest, scope_json FROM tasks WHERE id=? AND active=1", tid)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, errors.New("no active task")
	}
	ids := []any{}
	for _, c := range decodeCriteria(row.Str("criteria_json")) {
		ids = append(ids, c["id"])
	}
	scope := []any{}
	for _, item := range decodeScope(row.Str("scope_json")) {
		scope = append(scope, item)
	}
	return state.OMap{
		{Key: "task", Value: tid}, {Key: "criteria", Value: row.Str("criteria_digest")},
		{Key: "scope", Value: scope}, {Key: "ids", Value: ids},
	}, nil
}

func stale(tid string) Supervision {
	return Supervision{State: "stale", Record: state.OMap{{Key: "state", Value: "stale"}, {Key: "task", Value: tid}}}
}

func recordString(r state.OMap, key string) string {
	v, _ := r.Get(key)
	s, _ := v.(string)
	return s
}

// SupervisionStatus reads and validates the supervision record of a task.
func (s *Store) SupervisionStatus(tid string) (Supervision, error) {
	dir := s.supervisionDir(tid)
	if _, err := os.Stat(dir); err != nil {
		return Supervision{State: "pending", Record: state.OMap{{Key: "state", Value: "pending"}, {Key: "task", Value: tid}}}, nil
	}
	raw, err := os.ReadFile(filepath.Join(dir, "status.json"))
	if err != nil {
		return stale(tid), nil
	}
	parsed, err := state.DecodeOrdered(strings.TrimPrefix(string(raw), "\ufeff"))
	record, ok := parsed.(state.OMap)
	if err != nil || !ok {
		return stale(tid), nil
	}
	current, err := s.currentSupervision(tid)
	if err != nil {
		return stale(tid), nil
	}
	for _, kv := range current {
		got, found := record.Get(kv.Key)
		if !found || !state.ValuesEqual(got, kv.Value) {
			return stale(tid), nil
		}
	}
	if recordString(record, "state") == "running" {
		deadline, ok := recordNumber(record, "deadline")
		if !ok {
			return stale(tid), nil
		}
		if float64(time.Now().UnixNano())/1e9 >= deadline {
			record = record.Set("state", "expired")
		}
	}
	if recordString(record, "state") == "passed" {
		root, err := filepath.Abs(s.projectRoot())
		if err != nil {
			return stale(tid), nil
		}
		root = resolveLoose(root)
		if !samePath(root, recordString(record, "root")) {
			return stale(tid), nil
		}
		proofAny, _ := record.Get("proof")
		proof, okProof := proofAny.(state.OMap)
		idsAny, _ := record.Get("ids")
		ids, okIDs := idsAny.([]any)
		if !okProof || !okIDs || len(proof) != len(ids) {
			return stale(tid), nil
		}
		for _, id := range ids {
			name, _ := id.(string)
			if _, has := proof.Get(name); !has {
				return stale(tid), nil
			}
		}
		for _, kv := range proof {
			entry, ok := kv.Value.(state.OMap)
			if !ok {
				return stale(tid), nil
			}
			want := recordString(entry, "sha256")
			got, err := artifactDigest(root, recordString(entry, "artifact"))
			if want == "" || err != nil || got != want {
				return stale(tid), nil
			}
		}
	}
	return Supervision{State: recordString(record, "state"), Record: record}, nil
}

func recordNumber(r state.OMap, key string) (float64, bool) {
	v, ok := r.Get(key)
	if !ok {
		return 0, false
	}
	return state.AsFloat(v)
}

func positiveSeconds(v any) (float64, error) {
	if _, isBool := v.(bool); isBool {
		return 0, errors.New("positive finite seconds required")
	}
	f, ok := state.AsFloat(v)
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) || f <= 0 {
		return 0, errors.New("positive finite seconds required")
	}
	return f, nil
}

func argvOK(v any) ([]string, bool) {
	list, ok := state.AsStrings(v)
	if !ok || len(list) == 0 {
		return nil, false
	}
	exe := list[0]
	if !filepath.IsAbs(exe) {
		return nil, false
	}
	if info, err := os.Stat(exe); err != nil || !info.Mode().IsRegular() {
		return nil, false
	}
	switch strings.ToLower(filepath.Ext(exe)) {
	case ".cmd", ".bat":
		return nil, false
	}
	return list, true
}

type superviseJob struct {
	ID       string
	Timeout  float64
	Artifact string
	Workers  [][]string
	Verify   []string
}

type supervisePlan struct {
	Task     string
	Deadline float64
	// DeadlineRaw is the deadline exactly as the plan wrote it (int or float).
	DeadlineRaw any
	Interval    float64
	Slots       int
	Jobs        []superviseJob
}

func mapKey(m map[string]any, key string) (any, error) {
	v, ok := m[key]
	if !ok {
		return nil, fmt.Errorf("'%s'", key)
	}
	return v, nil
}

// parsePlan validates a supervision plan against the task and root.
func parsePlan(raw any, task state.OMap, root string) (*supervisePlan, error) {
	m, ok := raw.(map[string]any)
	if !ok {
		return nil, errors.New("plan is not an object")
	}
	plan := &supervisePlan{}
	taskID, err := mapKey(m, "task")
	if err != nil {
		return nil, err
	}
	want, _ := task.Get("task")
	if taskID != want {
		return nil, errors.New("wrong task")
	}
	plan.Task, _ = taskID.(string)
	dl, err := mapKey(m, "deadline")
	if err != nil {
		return nil, err
	}
	plan.DeadlineRaw = dl
	if plan.Deadline, err = positiveSeconds(dl); err != nil {
		return nil, err
	}
	plan.Interval = 900
	if iv, has := m["interval"]; has {
		if plan.Interval, err = positiveSeconds(iv); err != nil {
			return nil, err
		}
	}
	if plan.Interval < 0.1 {
		return nil, errors.New("checkpoint interval too short")
	}
	slotsAny, err := mapKey(m, "slots")
	if err != nil {
		return nil, err
	}
	slots, isInt := state.AsInt(slotsAny)
	if _, isBool := slotsAny.(bool); !isInt || isBool || slots < 1 || slots > 64 {
		return nil, errors.New("expected 1 to 64 slots")
	}
	plan.Slots = int(slots)
	jobsAny, err := mapKey(m, "jobs")
	if err != nil {
		return nil, err
	}
	jobs, _ := jobsAny.([]any)
	if len(jobs) == 0 {
		return nil, errors.New("cover every acceptance criterion exactly once")
	}
	var planIDs []string
	seen := map[string]bool{}
	for _, item := range jobs {
		jm, ok := item.(map[string]any)
		if !ok {
			return nil, errors.New("job is not an object")
		}
		var job superviseJob
		idAny, err := mapKey(jm, "id")
		if err != nil {
			return nil, err
		}
		job.ID, _ = idAny.(string)
		planIDs = append(planIDs, job.ID)
		tmAny, err := mapKey(jm, "timeout")
		if err != nil {
			return nil, err
		}
		if job.Timeout, err = positiveSeconds(tmAny); err != nil {
			return nil, err
		}
		artAny, err := mapKey(jm, "artifact")
		if err != nil {
			return nil, err
		}
		job.Artifact, _ = artAny.(string)
		path, err := artifactPath(root, job.Artifact)
		if err != nil {
			return nil, err
		}
		key := strings.ToLower(path)
		if seen[key] {
			return nil, errors.New("duplicate artifact")
		}
		seen[key] = true
		workersAny, err := mapKey(jm, "workers")
		if err != nil {
			return nil, err
		}
		workers, ok := workersAny.([]any)
		if !ok || len(workers) == 0 {
			return nil, errors.New("missing workers")
		}
		for _, w := range workers {
			argv, ok := argvOK(w)
			if !ok {
				return nil, errors.New("expected argv array with absolute executable")
			}
			job.Workers = append(job.Workers, argv)
		}
		verifyAny, err := mapKey(jm, "verify")
		if err != nil {
			return nil, err
		}
		verify, ok := argvOK(verifyAny)
		if !ok {
			return nil, errors.New("expected argv array with absolute executable")
		}
		job.Verify = verify
		for _, w := range job.Workers {
			if strings.Join(w, "\x00") == strings.Join(verify, "\x00") && len(w) == len(verify) {
				return nil, errors.New("worker cannot be its own verifier")
			}
		}
		plan.Jobs = append(plan.Jobs, job)
	}
	idsAny, _ := task.Get("ids")
	taskIDs, _ := idsAny.([]any)
	var wantIDs []string
	for _, id := range taskIDs {
		s, _ := id.(string)
		wantIDs = append(wantIDs, s)
	}
	if !sameStringSet(planIDs, wantIDs) {
		return nil, errors.New("cover every acceptance criterion exactly once")
	}
	return plan, nil
}

func sameStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	counts := map[string]int{}
	for _, x := range a {
		counts[x]++
	}
	for _, x := range b {
		counts[x]--
	}
	for _, n := range counts {
		if n != 0 {
			return false
		}
	}
	return true
}

func saveRecord(dir string, record state.OMap) error {
	temp := filepath.Join(dir, "next.json")
	if err := os.WriteFile(temp, []byte(state.PyJSON(record, state.DefaultStyle)), 0o600); err != nil {
		return err
	}
	return os.Rename(temp, filepath.Join(dir, "status.json"))
}

type attemptProof struct {
	Artifact, SHA string
}

// attempt runs one worker then the verifier for a job; ok false carries why.
func attempt(root string, job superviseJob, index int, end time.Time, cancelled func() bool) (*attemptProof, string) {
	deadline := time.Now().Add(time.Duration(job.Timeout * float64(time.Second)))
	if end.Before(deadline) {
		deadline = end
	}
	before, err := artifactDigest(root, job.Artifact)
	if err != nil {
		return nil, err.Error()
	}
	code, err := RunOwned(job.Workers[index], root, deadline, cancelled)
	if err != nil {
		return nil, workerWhy(err)
	}
	if code != 0 {
		return nil, fmt.Sprintf("worker exit %d", code)
	}
	after, err := artifactDigest(root, job.Artifact)
	if err != nil {
		return nil, err.Error()
	}
	if after == "" || before == after {
		return nil, "missing or unchanged evidence"
	}
	code, err = RunOwned(job.Verify, root, deadline, cancelled)
	if err != nil {
		return nil, workerWhy(err)
	}
	final, derr := artifactDigest(root, job.Artifact)
	if code != 0 || derr != nil || after != final {
		return nil, fmt.Sprintf("verification failed (exit %d)", code)
	}
	if !time.Now().Before(deadline) {
		return nil, "timeout"
	}
	return &attemptProof{Artifact: job.Artifact, SHA: after}, ""
}

func workerWhy(err error) string {
	switch {
	case errors.Is(err, ErrWorkerTimeout):
		return "timeout"
	case errors.Is(err, ErrWorkerCancelled):
		return "cancelled"
	}
	return err.Error()
}

type queued struct {
	job   superviseJob
	index int
}

// runPlan ports supervision._run.
func (s *Store) runPlan(root, dir string, plan *supervisePlan, record state.OMap, stderr io.Writer) (state.OMap, error) {
	start := time.Now()
	wallDeadline := time.Unix(0, int64(plan.Deadline*float64(time.Second)))
	end := start.Add(time.Until(wallDeadline))
	check := start.Add(time.Duration(plan.Interval * float64(time.Second)))
	queue := make([]queued, 0, len(plan.Jobs))
	for _, j := range plan.Jobs {
		queue = append(queue, queued{j, 0})
	}
	pause := filepath.Join(dir, "pause")
	var stop bool
	var mu sync.Mutex
	cancelled := func() bool {
		mu.Lock()
		stopped := stop
		mu.Unlock()
		if stopped {
			return true
		}
		if _, err := os.Stat(pause); err == nil {
			return true
		}
		return !time.Now().Before(wallDeadline)
	}
	events, _ := record.Get("events")
	eventList, _ := events.([]any)
	event := func(kind string, details state.OMap) {
		entry := state.OMap{{Key: "event", Value: kind}, {Key: "at", Value: float64(time.Now().UnixNano()) / 1e9}}
		entry = append(entry, details...)
		eventList = append(eventList, entry)
		record = record.Set("events", eventList)
		_ = saveRecord(dir, record)
		if kind == "checkpoint" {
			fmt.Fprintln(stderr, state.PyJSON(entry, state.DefaultStyle))
		}
	}
	proofAny, _ := record.Get("proof")
	proof, _ := proofAny.(state.OMap)
	interrupted := func() string {
		if !time.Now().Before(end) || !time.Now().Before(wallDeadline) {
			return "expired"
		}
		if _, err := os.Stat(pause); err == nil {
			return "paused"
		}
		task, err := s.ActiveTask()
		wantTask, _ := record.Get("task")
		if err != nil || task == nil || task.ID != wantTask || task.CriteriaDigest != recordString(record, "criteria") {
			return "cancelled"
		}
		scopeAny, _ := record.Get("scope")
		if !state.ValuesEqual(scopeAny, anyStrings(task.Scope)) {
			return "cancelled"
		}
		cur, _ := s.StateOf(task.ID)
		if cur != "active" && cur != "implemented" && cur != "verifying" {
			return "cancelled"
		}
		return ""
	}

	type finished struct {
		item  queued
		proof *attemptProof
		why   string
	}
	results := make(chan finished, len(plan.Jobs)*8+8)
	active := map[string]queued{}
	var wg sync.WaitGroup
	event("registered", nil)
	schedule := func() string {
		for len(queue) > 0 || len(active) > 0 {
			if reason := interrupted(); reason != "" {
				return reason
			}
			for len(queue) > 0 && len(active) < plan.Slots && !cancelled() {
				item := queue[0]
				queue = queue[1:]
				if s.WaitingJob != nil {
					if why := s.WaitingJob(item.job.ID); why != "" {
						event("not-started", state.OMap{{Key: "id", Value: item.job.ID}, {Key: "reason", Value: why}})
						continue
					}
				}
				event("started", state.OMap{{Key: "id", Value: item.job.ID}, {Key: "attempt", Value: item.index + 1}})
				active[item.job.ID] = item
				wg.Add(1)
				go func(it queued) {
					defer wg.Done()
					p, why := attempt(root, it.job, it.index, end, cancelled)
					results <- finished{it, p, why}
				}(item)
			}
			now := time.Now()
			if !now.Before(check) {
				ids := []any{}
				for id := range active {
					ids = append(ids, id)
				}
				passed := []any{}
				for _, kv := range proof {
					passed = append(passed, kv.Key)
				}
				event("checkpoint", state.OMap{{Key: "active", Value: ids}, {Key: "queued", Value: len(queue)}, {Key: "passed", Value: passed}})
				check = now.Add(time.Duration(plan.Interval * float64(time.Second)))
			}
			wait := 200 * time.Millisecond
			if d := time.Until(check); d < wait {
				wait = d
			}
			if d := time.Until(end); d < wait {
				wait = d
			}
			if wait < 0 {
				wait = 0
			}
			select {
			case f := <-results:
				delete(active, f.item.job.ID)
				switch {
				case f.proof != nil:
					proof = proof.Set(f.item.job.ID, state.OMap{{Key: "artifact", Value: f.proof.Artifact}, {Key: "sha256", Value: f.proof.SHA}})
					record = record.Set("proof", proof)
					event("passed", state.OMap{{Key: "id", Value: f.item.job.ID}, {Key: "attempt", Value: f.item.index + 1}})
				case !cancelled() && f.item.index+1 < len(f.item.job.Workers):
					queue = append([]queued{{f.item.job, f.item.index + 1}}, queue...)
					event("reassigned", state.OMap{{Key: "id", Value: f.item.job.ID}, {Key: "attempt", Value: f.item.index + 2}, {Key: "reason", Value: f.why}})
				default:
					event("failed", state.OMap{{Key: "id", Value: f.item.job.ID}, {Key: "reason", Value: f.why}})
				}
			case <-time.After(wait):
			}
		}
		if len(proof) == len(plan.Jobs) {
			return "passed"
		}
		return "failed"
	}
	result := schedule()
	mu.Lock()
	stop = true
	mu.Unlock()
	wg.Wait()
	var finalErr error
	err := s.Tx(func() error {
		final := interrupted()
		if final == "" {
			final = result
		}
		record = record.Set("state", final)
		event(final, nil)
		return nil
	})
	if err != nil {
		finalErr = err
	}
	return record, finalErr
}

func anyStrings(items []string) []any {
	out := make([]any, len(items))
	for i, s := range items {
		out[i] = s
	}
	return out
}

// SupervisionCommand ports supervision.command. planPath is the plan file
// for "supervise"; pause selects "supervision --pause". It prints the final
// record as JSON on stdout and returns the exit status: 0 only when passed.
func (s *Store) SupervisionCommand(proj, planPath string, supervise, pause bool, stdout, stderr io.Writer) (int, error) {
	task, err := s.ActiveTask()
	if err != nil {
		return 1, err
	}
	if task == nil {
		return 1, refuse("no active supervised task")
	}
	ok, err := s.Supervised(task.ID)
	if err != nil {
		return 1, err
	}
	if !ok {
		return 1, refuse("no active supervised task")
	}
	tid := task.ID
	dir := s.supervisionDir(tid)
	wrap := func(err error) error {
		if err == nil || IsRefused(err) {
			return err
		}
		return refuse("supervision refused: %s", err.Error())
	}
	if supervise {
		raw, rerr := os.ReadFile(planPath)
		if rerr != nil {
			return 1, wrap(rerr)
		}
		parsed, perr := state.DecodeJSON(strings.TrimPrefix(string(raw), "\ufeff"))
		if perr != nil {
			return 1, wrap(perr)
		}
		abs, aerr := filepath.Abs(proj)
		if aerr != nil {
			return 1, wrap(aerr)
		}
		root := resolveLoose(abs)
		var record state.OMap
		var plan *supervisePlan
		txErr := s.Tx(func() error {
			cur, err := s.currentSupervision(tid)
			if err != nil {
				return err
			}
			p, err := parsePlan(parsed, cur, root)
			if err != nil {
				return err
			}
			plan = p
			if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
				return err
			}
			if err := os.Mkdir(dir, 0o700); err != nil {
				if errors.Is(err, os.ErrExist) {
					return refuse("supervision already claimed, restart refused")
				}
				return err
			}
			record = append(cur,
				state.KV{Key: "root", Value: root}, state.KV{Key: "deadline", Value: plan.DeadlineRaw},
				state.KV{Key: "events", Value: []any{}}, state.KV{Key: "proof", Value: state.OMap{}},
				state.KV{Key: "state", Value: "running"})
			return saveRecord(dir, record)
		})
		if txErr != nil {
			return 1, wrap(txErr)
		}
		final, runErr := s.runPlan(root, dir, plan, record, stderr)
		if runErr != nil {
			final = final.Set("state", "failed")
			_ = saveRecord(dir, final)
			return 1, wrap(runErr)
		}
	} else if pause {
		txErr := s.Tx(func() error {
			cur, err := s.SupervisionStatus(tid)
			if err != nil {
				return err
			}
			if cur.State == "running" || cur.State == "pending" {
				if err := os.MkdirAll(dir, 0o700); err != nil {
					return err
				}
				f, err := os.OpenFile(filepath.Join(dir, "pause"), os.O_CREATE|os.O_WRONLY, 0o600)
				if err != nil {
					return err
				}
				f.Close()
				if cur.State == "pending" {
					base, err := s.currentSupervision(tid)
					if err != nil {
						return err
					}
					return saveRecord(dir, base.Set("state", "paused"))
				}
			}
			return nil
		})
		if txErr != nil {
			return 1, wrap(txErr)
		}
	}
	result, err := s.SupervisionStatus(tid)
	if err != nil {
		return 1, wrap(err)
	}
	fmt.Fprintln(stdout, state.PyJSON(result.Record, state.DefaultStyle))
	if result.State == "passed" {
		return 0, nil
	}
	return 1, nil
}
