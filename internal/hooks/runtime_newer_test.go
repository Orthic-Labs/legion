package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"modernc.org/sqlite"

	"github.com/Orthic-Labs/legion/internal/state"
)

// newerRepoStore creates the repository store of project (not a git
// repository, so it lives under home) and marks its schema as written by a
// later release. It returns the store's path.
func newerRepoStore(t *testing.T, home, project string, version int) string {
	t.Helper()
	ctx := context.Background()
	st, err := state.CreateOrOpenRepo(ctx, &sqlite.Driver{}, state.HostPlatform(), home, project, "")
	if err != nil {
		t.Fatal(err)
	}
	path := st.Path
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	if _, err := raw.Exec("UPDATE schema_version SET version = ? WHERE id = 1", version); err != nil {
		t.Fatal(err)
	}
	return path
}

func repoStoreCount(t *testing.T, path, query string) int {
	t.Helper()
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	var n int
	if err := raw.QueryRow(query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func userStoreCount(t *testing.T, home, query string) int {
	t.Helper()
	st, err := state.CreateOrOpenUser(context.Background(), &sqlite.Driver{}, state.HostPlatform(), home)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var n int
	if err := st.DB.QueryRow(query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func squeezeRequest(t *testing.T, project string) DispatchRequest {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"session_id": "s1", "cwd": project, "hook_event_name": "PostToolUse", "tool_name": "Bash",
		"tool_input":    map[string]any{"command": "printf lines"},
		"tool_response": map[string]any{"stdout": strings.Repeat("normal line\n", 2000), "stderr": ""},
	})
	if err != nil {
		t.Fatal(err)
	}
	return DispatchRequest{Host: HostClaude, Hook: "post_tool", Input: raw}
}

func promptRequest(t *testing.T, host, project string) DispatchRequest {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"session_id": "s1", "cwd": project, "hook_event_name": "UserPromptSubmit", "prompt": "hello"})
	if err != nil {
		t.Fatal(err)
	}
	return DispatchRequest{Host: host, Hook: "prompt", Input: raw}
}

// A repository store written by a newer Legion is read-only here: no
// repo-store writer is handed it, the stateless handlers keep running, and the
// degradation is shown once, on an event every host renders, before it is
// recorded as reported.
func TestNewerRepoStoreIsNotWrittenAndIsReportedOnce(t *testing.T) {
	home, project := t.TempDir(), t.TempDir()
	path := newerRepoStore(t, home, project, 99)

	dispatch := func(req DispatchRequest) DispatchResponse {
		t.Helper()
		response, err := DispatchWithRuntime(context.Background(), req, LiveDependencies(), &sqlite.Driver{}, home, project, "")
		for _, failure := range HandlerFailures(err) {
			if strings.Contains(failure.Error, "readonly") || strings.Contains(failure.Error, "schema-newer") {
				t.Fatalf("a newer store must not surface as a failure: %+v", failure)
			}
		}
		return response
	}

	tool := dispatch(squeezeRequest(t, project))
	if tool.Result.ReplaceOutput == nil {
		t.Fatalf("a stateless handler (squeeze) must still run on a newer store: %+v", tool.Result)
	}
	if strings.Contains(tool.Output, "state database is schema") {
		t.Fatalf("a tool event is not where the notice goes (some hosts drop it there): %q", tool.Output)
	}
	if n := userStoreCount(t, home, "SELECT COUNT(*) FROM hook_errors WHERE module = 'store'"); n != 0 {
		t.Fatalf("nothing is recorded as reported before it is shown, got %d", n)
	}

	for _, host := range []string{HostCodex, HostClaude} {
		first := dispatch(promptRequest(t, host, project))
		if host == HostClaude {
			if strings.Contains(first.Output, "state database is schema") {
				t.Fatalf("the notice is shown once across hosts, not again on %s: %q", host, first.Output)
			}
			continue
		}
		for _, want := range []string{"schema 99", "supports schema 1", "loop guard", "read-only", "nothing was migrated or downgraded"} {
			if !strings.Contains(first.Output, want) {
				t.Fatalf("the rendered %s prompt output must say %q: %q", host, want, first.Output)
			}
		}
		if got := strings.Count(first.Output, "state database is schema 99"); got != 1 {
			t.Fatalf("exactly one notice, got %d: %q", got, first.Output)
		}
	}
	if n := userStoreCount(t, home, "SELECT COUNT(*) FROM hook_errors WHERE module = 'store'"); n != 1 {
		t.Fatalf("one recorded row for the repeated condition, got %d", n)
	}
	if n := repoStoreCount(t, path, "SELECT COUNT(*) FROM events"); n != 0 {
		t.Fatalf("nothing may be written to a newer store, events=%d", n)
	}
	if n := repoStoreCount(t, path, "SELECT version FROM schema_version WHERE id = 1"); n != 99 {
		t.Fatalf("the store must be neither migrated nor downgraded, version=%d", n)
	}
}

func TestNewerRepoStoreIsNotHandedToHandlers(t *testing.T) {
	home, project := t.TempDir(), t.TempDir()
	newerRepoStore(t, home, project, 99)
	stores, err := OpenRuntimeStore(context.Background(), &sqlite.Driver{}, home, project, "")
	if err != nil {
		t.Fatal(err)
	}
	defer stores.Close()
	if stores.Repo == nil || !stores.Repo.Newer {
		t.Fatalf("the fixture must open as a newer store: %+v", stores.Repo)
	}
	deps, err := stores.Dependencies(LiveDependencies(), project)
	if err != nil {
		t.Fatal(err)
	}
	if deps.DB != nil || deps.Repo != nil {
		t.Fatalf("a newer repository store must not reach handlers: DB=%v Repo=%v", deps.DB, deps.Repo)
	}
	if deps.User == nil {
		t.Fatal("the user store is independent of the repository store's schema")
	}
}

// A working directory from another platform is not a repository here. With no
// trusted mapping there is no project: no repository store is created.
func TestOpenRuntimeStoreWithoutAProjectOpensOnlyTheUserStore(t *testing.T) {
	home := t.TempDir()
	stores, err := OpenRuntimeStore(context.Background(), &sqlite.Driver{}, home, "", "")
	if err != nil {
		t.Fatal(err)
	}
	defer stores.Close()
	if stores.Repo != nil || stores.User == nil || len(stores.diagnostics) != 0 {
		t.Fatalf("repo=%v user=%v diagnostics=%v", stores.Repo, stores.User, stores.diagnostics)
	}
	if _, err := os.Stat(filepath.Join(home, ".legion", "nogit")); !os.IsNotExist(err) {
		t.Fatalf("no repository store directory may be created: %v", err)
	}
	if _, err := OpenRuntimeStore(context.Background(), &sqlite.Driver{}, home, `D:\claude\legion`, ""); stateHostIsPOSIX() && err == nil {
		t.Fatal("a foreign-platform path given as a project must still be rejected, not normalised")
	}
}

func stateHostIsPOSIX() bool { return filepath.Separator == '/' }

func TestDispatchClearsAForeignWorkingDirectoryWhenThereIsNoProject(t *testing.T) {
	if !stateHostIsPOSIX() {
		t.Skip("D:\\ is a local path on Windows")
	}
	raw := []byte(`{"session_id":"s1","cwd":"D:\\claude\\legion","hook_event_name":"UserPromptSubmit","prompt":"hello"}`)
	var seen Envelope
	_, err := Dispatch(context.Background(), DispatchRequest{Host: HostClaude, Hook: "prompt", Input: raw}, DispatchDependencies{
		Generic: func(_ context.Context, _ string, env Envelope) (HookResult, bool, error) {
			seen = env
			return HookResult{}, false, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if seen.Cwd != "" || seen.ProjectRoot != "" {
		t.Fatalf("a foreign path must not be used as a directory here: cwd=%q project=%q", seen.Cwd, seen.ProjectRoot)
	}
}

func TestHostTimeoutIsTheHostsLimitForTheEvent(t *testing.T) {
	for event, want := range map[string]int{"stop": 20, "pre_tool": 8, "session_start": 10, "no_such_event": 0} {
		if got := HostTimeout(event); got != time.Duration(want)*time.Second {
			t.Errorf("%s: %v, want %ds", event, got, want)
		}
	}
}
