package hookcli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bogusyogi/rightkit/rundb"

	"github.com/Orthic-Labs/legion/internal/telemetry"
	"github.com/Orthic-Labs/legion/internal/testkit"
)

// recorded reads the journal of a home: for each run its start and end records.
func recorded(t *testing.T, home string) map[string][]rundb.Record {
	t.Helper()
	files, err := telemetry.Journal(home).Files()
	if err != nil {
		t.Fatal(err)
	}
	runs := map[string][]rundb.Record{}
	for _, file := range files {
		raw, err := os.ReadFile(filepath.Join(telemetry.Journal(home).Dir, filepath.FromSlash(file.Path)))
		if err != nil {
			t.Fatal(err)
		}
		for line := range bytes.Lines(raw) {
			if len(bytes.TrimSpace(line)) == 0 {
				continue
			}
			r, err := rundb.Decode(bytes.TrimSpace(line))
			if err != nil {
				t.Fatalf("%s: %v in %q", file.Path, err, line)
			}
			runs[r.RunID] = append(runs[r.RunID], r)
		}
	}
	return runs
}

// A scripted session of Claude and one of Codex, with the program as it ships.
func TestEveryHookRunHasOneStartAndOneEnd(t *testing.T) {
	home, project := realDir(t), realDir(t)
	if out, err := exec.Command("git", "init", "-q", project).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if err := os.MkdirAll(filepath.Join(home, ".legion"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".legion", "config.json"), []byte(`{"update":{"check":false}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	program := testkit.Program(t)
	start := func(env []string, stdin string, args ...string) (*exec.Cmd, *bytes.Buffer) {
		t.Helper()
		var out bytes.Buffer
		c := exec.Command(program, args...)
		c.Dir, c.Stdin, c.Stdout, c.Stderr = project, strings.NewReader(stdin), &out, &out
		c.Env = append(append(os.Environ(), "HOME="+home, "USERPROFILE="+home, "LEGION_HOOK_OFF=", "LEGION_UPDATE_CHECK=off"), env...)
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		return c, &out
	}
	payload := func(session string, more map[string]any) string {
		more["session_id"], more["cwd"] = session, project
		raw, err := json.Marshal(more)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	fired := 0
	for _, host := range []string{"claude", "codex"} {
		bash := map[string]any{"tool_name": "Bash", "tool_input": map[string]any{"command": "echo hello"}, "tool_use_id": "call-1"}
		for _, step := range []struct {
			event string
			more  map[string]any
		}{
			{"session_start", map[string]any{"source": "startup"}}, {"prompt", map[string]any{"prompt": "carry on"}},
			{"pre_tool", bash}, {"post_tool", bash}, {"stop", map[string]any{"last_assistant_message": "Hello."}},
		} {
			c, out := start(nil, payload(host+"-session", step.more), "hook", host, step.event)
			if err := c.Wait(); err != nil {
				t.Fatalf("%s %s: %v %s", host, step.event, err, out)
			}
			fired++
		}
	}
	c, _ := start([]string{telemetry.Off + "=off"}, payload("silent", map[string]any{"prompt": "carry on"}), "hook", "claude", "prompt")
	if err := c.Wait(); err != nil {
		t.Fatal(err)
	}
	runs := recorded(t, home)
	if len(runs) != fired {
		t.Errorf("%d runs are recorded, not %d", len(runs), fired)
	}
	for id, records := range runs {
		if len(records) != 2 || records[0].Kind != "legion.hook.started" || records[1].Kind != "legion.hook.finished" ||
			records[1].Outcome != rundb.Pass || records[1].DurationMS == nil || records[0].SessionID != records[0].Harness+"-session" || len(records[0].OriginID) != 32 {
			t.Errorf("%s: %+v", id, records)
		}
	}

	// A git that never answers holds the hook until it is killed.
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	bin, git := t.TempDir(), "git"
	if runtime.GOOS == "windows" {
		git += ".exe"
	}
	if err := os.WriteFile(filepath.Join(bin, git), body, 0o755); err != nil {
		t.Fatal(err)
	}
	children := filepath.Join(home, "hung-git")
	if err := os.Mkdir(children, 0o700); err != nil {
		t.Fatal(err)
	}
	c, out := start([]string{"PATH=" + bin, "LEGION_TEST_AS_HUNG_GIT=1", "LEGION_TEST_HUNG_GIT_DIR=" + children}, payload("killed", map[string]any{"source": "startup"}),
		"hook", "--project", project, "--common-dir", filepath.Join(project, ".git"), "claude", "session_start")
	// Stop the hook first, then release every git it launched. On Windows
	// wait for those processes before TempDir removes the copied executable.
	stopped := false
	stop := func() {
		if stopped {
			return
		}
		stopped = true
		if c.ProcessState == nil {
			_ = c.Process.Kill()
			_ = c.Wait()
		}
		var processes []*os.Process
		var entries []os.DirEntry
		entries, err := os.ReadDir(children)
		if err != nil {
			t.Error(err)
		}
		if runtime.GOOS == "windows" {
			for _, entry := range entries {
				pid, err := strconv.Atoi(entry.Name())
				if err != nil {
					t.Error(err)
					continue
				}
				process, err := os.FindProcess(pid)
				if err != nil {
					t.Error(err)
					continue
				}
				processes = append(processes, process)
			}
		}
		if err := os.WriteFile(filepath.Join(children, "release"), nil, 0o600); err != nil {
			t.Error(err)
		}
		for _, process := range processes {
			if _, err := process.Wait(); err != nil {
				t.Errorf("wait for fake git: %v", err)
			}
		}
		if runtime.GOOS != "windows" {
			until := time.Now().Add(5 * time.Second)
			for _, entry := range entries {
				for {
					if _, err := os.Stat(filepath.Join(children, entry.Name()+".done")); err == nil {
						break
					}
					if time.Now().After(until) {
						t.Errorf("fake git %s did not exit", entry.Name())
						break
					}
					time.Sleep(10 * time.Millisecond)
				}
			}
		}
	}
	defer stop()
	var pids []os.DirEntry
	for until := time.Now().Add(20 * time.Second); ; time.Sleep(2 * time.Millisecond) {
		var err error
		pids, err = os.ReadDir(children)
		if err != nil {
			t.Fatal(err)
		}
		if len(recorded(t, home)) > fired && len(pids) > 0 {
			break
		}
		if time.Now().After(until) {
			t.Fatalf("no start or hung git was observed: %s", out)
		}
	}
	if err := c.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = c.Wait()
	stop()

	query := func(args ...string) string {
		t.Helper()
		c, out := start(nil, "", append([]string{"telemetry"}, args...)...)
		if err := c.Wait(); err != nil {
			t.Fatalf("%v: %v %s", args, err, out)
		}
		return out.String()
	}
	query("sync")
	if got := query(); !strings.Contains(got, "11 runs since") || !strings.Contains(got, "10 pass, 1 interrupted") || !strings.Contains(got, "0 running, 1 interrupted, 0 with no known end") {
		t.Error(got)
	}
	if got := query("session", "killed"); !strings.Contains(got, "session_start") || !strings.Contains(got, "interrupted") {
		t.Error(got)
	}
	if got := len(recorded(t, home)); got != fired+1 {
		t.Errorf("a telemetry command recorded itself: %d runs", got)
	}
	repo := ""
	for _, records := range runs {
		repo = records[0].Repo
	}
	below := filepath.Join(project, "below")
	if err := os.Mkdir(below, 0o755); err != nil {
		t.Fatal(err)
	}
	c, out = start(nil, "", "controls", below, "too many")
	if err := c.Wait(); err == nil {
		t.Fatalf("a wrong call is accepted: %s", out)
	}
	found := false
	for _, records := range recorded(t, home) {
		if records[0].Kind == "legion.cli.started" {
			found = len(records) == 2 && records[1].Outcome == rundb.Fail && records[0].Repo == repo
			if !found {
				t.Errorf("%+v, and hooks say the repository is %q", records, repo)
			}
		}
	}
	if !found {
		t.Error("a command left no record")
	}
	if got := query("problems", "--sync", "--repo", below); !strings.Contains(got, "1 x controls, open") || !strings.Contains(got, "exit code 2") {
		t.Error(got)
	}
	if _, err := os.Stat(filepath.Join(home, ".legion", "telemetry.db")); !os.IsNotExist(err) {
		t.Fatal("telemetry queries created a persistent history database")
	}
}

// The stores cannot be opened, and a request cannot be read: both runs are
// recorded, the first with the session it belongs to.
func TestAHookThatFailsEarlyIsRecorded(t *testing.T) {
	home, project := realDir(t), realDir(t)
	common := filepath.Join(project, ".git")
	if err := os.Mkdir(common, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(common, "legion"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LEGION_HOOK_OFF", "")
	for _, input := range []string{`{"session_id":"early","cwd":` + quoted(project) + `,"prompt":"carry on"}`, "{"} {
		var out, diag bytes.Buffer
		run([]string{"--home", home, "--project", project, "--common-dir", common, "claude", "prompt"}, strings.NewReader(input), &out, &diag)
	}
	runs := recorded(t, home)
	sessions := map[string]string{}
	for _, records := range runs {
		if len(records) != 2 || records[1].Outcome != rundb.Fail {
			t.Fatalf("%+v", records)
		}
		sessions[records[0].SessionID] = records[0].Repo
	}
	if len(runs) != 2 || sessions["early"] == "" || sessions["early"] != rundb.RepoOf(project) {
		t.Fatalf("%d runs, %v", len(runs), sessions)
	}
}

func quoted(text string) string { raw, _ := json.Marshal(text); return string(raw) }
