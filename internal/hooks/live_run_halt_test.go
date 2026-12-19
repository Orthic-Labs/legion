package hooks

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"os"
	"testing"

	"github.com/Orthic-Labs/legion/internal/state"
	_ "modernc.org/sqlite"
)

func TestLiveRunHaltIgnoresNonSubmission(t *testing.T) {
	for _, command := range []string{"pwd", "go build ./...", "go test ./...", "go install ./...", "cargo build", "pnpm test", "python3 -m unittest", "gate preflight .", "gate preflight . --json", "gate status", "gate wait", "gate fetch ."} {
		got, err := liveRunHalt(context.Background(), nil, Envelope{Tool: &Tool{Kind: "shell", Command: &command}})
		if err != nil || got.Decision != "" {
			t.Fatalf("%q is not a submission: %+v, %v", command, got, err)
		}
	}
}

func TestLiveRunHaltDeniesSubmissionWithoutDatabase(t *testing.T) {
	for _, command := range []string{"rustright cargo build", "gate build . --workspace root", "gate build . --workspace root --to package", "gate ci . --workspace root", "gate remote .", "gh workflow run ci.yml", "cd repo && ./run-batch.sh nightly"} {
		got, err := liveRunHalt(context.Background(), nil, Envelope{Tool: &Tool{Kind: "shell", Command: &command}})
		if err != nil || got.Decision != "deny" || got.Code != "run_halt" {
			t.Fatalf("%q without a database = %+v, %v", command, got, err)
		}
	}
}

func TestSubmissionKindMatchesTheReference(t *testing.T) {
	cfg := DefaultHookConfig()
	hgSetPath(cfg, "run_halt.submit", []any{map[string]any{"match": `\bdeploy\s+(\w+)`, "kind": `deploy:\1`}})
	for command, want := range map[string]string{
		"gate build . --workspace root":              "gate:build",
		"gate build . --workspace root --to package": "gate:package",
		"gate build . --to=package --workspace root": "gate:package",
		"gate ci . --workspace root":                 "gate:ci",
		"gate remote .":                              "gate:remote",
		"rustright cargo nextest":                    "cargo:nextest",
		"rustright adapter tauri":                    "adapter:tauri",
		"gh run rerun 12":                            "ci",
		"deploy staging":                             "deploy:staging",
		"go vet ./... && rustright cargo build":      "cargo:build",
		"gate preflight .":                           "",
		"gate status":                                "",
		"gate stored":                                "",
		"go test ./...":                              "",
		"echo gate build . --workspace root":         "",
	} {
		if got := hgSubmissionKind(command, cfg, ParseShellEntries(command)); got != want {
			t.Fatalf("%q: kind %q, want %q", command, got, want)
		}
	}
}

func liveRunResultDB(t *testing.T, command, session string) (*sql.DB, Envelope, liveRunIdentity) {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err = state.PrepareRepoSchema(context.Background(), db); err != nil {
		db.Close()
		t.Fatal(err)
	}
	project, err := os.Getwd()
	if err != nil {
		db.Close()
		t.Fatal(err)
	}
	identity, err := readLiveRunIdentity(context.Background(), project)
	if err != nil {
		db.Close()
		t.Fatal(err)
	}
	digest := sha256.Sum256([]byte(command + "\x00" + identity.commit))
	if _, err = db.Exec("INSERT INTO runs (id, repo_key, kind, commit_sha, tree, status, request_digest, session,dedupe_key,source,submitted_at) VALUES (1, ?, 'cargo:build', ?, ?, 'submitted', ?, ?, 'test', 'submission', 1)", identity.repoKey, identity.commit, identity.tree, hex.EncodeToString(digest[:]), session); err != nil {
		db.Close()
		t.Fatal(err)
	}
	return db, Envelope{Event: "post_tool", ProjectRoot: project, Session: session, Tool: &Tool{Kind: "shell", Command: &command}}, identity
}

func TestLiveRunResultBindsUnboundSubmission(t *testing.T) {
	command, session := "rustright cargo build", "session-1"
	db, env, _ := liveRunResultDB(t, command, session)
	defer db.Close()
	output := `rustright-result {"requestId":"job-1","exit":0}`
	env.Tool.Output = &output
	if _, err := liveRunHalt(context.Background(), db, env); err != nil {
		t.Fatal(err)
	}
	var status, job string
	if err := db.QueryRow("SELECT status, job_id FROM runs WHERE id = 1").Scan(&status, &job); err != nil {
		t.Fatal(err)
	}
	if status != "succeeded" || job != "job-1" {
		t.Fatalf("result = %s/%s", status, job)
	}
}

func TestLiveRunResultRejectsMalformedOrAmbiguousSubmission(t *testing.T) {
	command, session := "rustright cargo build", "session-2"
	db, env, identity := liveRunResultDB(t, command, session)
	defer db.Close()
	for _, output := range []string{
		`rustright-result {"requestId":"job-2"}`,
		`rustright-result {"requestId":"job-2","exit":1.5}`,
		`rustright-result {"requestId":"job-2","exit":"0"}`,
		`rustright-result {"requestId":"job-2","exit":null}`,
		`rustright-result {"requestId":"job-2","exit":0} trailing`,
	} {
		env.Tool.Output = &output
		if _, err := liveRunHalt(context.Background(), db, env); err != nil {
			t.Fatal(err)
		}
	}
	digest := sha256.Sum256([]byte(command + "\x00" + identity.commit))
	if _, err := db.Exec("INSERT INTO runs (id, repo_key, kind, commit_sha, tree, status, request_digest, session,dedupe_key,source,submitted_at) VALUES (2, ?, 'cargo:build', ?, ?, 'submitted', ?, ?, 'test', 'submission', 1)", identity.repoKey, identity.commit, identity.tree, hex.EncodeToString(digest[:]), session); err != nil {
		t.Fatal(err)
	}
	output := `rustright-result {"requestId":"job-2","exit":0}`
	env.Tool.Output = &output
	if _, err := liveRunHalt(context.Background(), db, env); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM runs WHERE status != 'submitted'").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("ambiguous result updated %d rows", count)
	}
}

func TestLiveRunResultRejectsStaleTree(t *testing.T) {
	command, session := "rustright cargo build", "session-stale"
	db, env, _ := liveRunResultDB(t, command, session)
	defer db.Close()
	if _, err := db.Exec("UPDATE runs SET tree = 'stale-tree' WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	output := `rustright-result {"requestId":"job-stale","exit":0}`
	env.Tool.Output = &output
	if _, err := liveRunHalt(context.Background(), db, env); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := db.QueryRow("SELECT status FROM runs WHERE id = 1").Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "submitted" {
		t.Fatalf("stale result changed status to %s", status)
	}
}

func TestLiveRunResultPreservesRefusalSemantics(t *testing.T) {
	command, session := "rustright cargo build", "session-3"
	db, env, _ := liveRunResultDB(t, command, session)
	defer db.Close()
	output := `rustright-result {"requestId":"job-3","code":"denied"}`
	env.Tool.Output = &output
	if _, err := liveRunHalt(context.Background(), db, env); err != nil {
		t.Fatal(err)
	}
	var status, outcome string
	var exit int
	if err := db.QueryRow("SELECT status, outcome, exit_code FROM runs WHERE id = 1").Scan(&status, &outcome, &exit); err != nil {
		t.Fatal(err)
	}
	if status != "refused" || outcome != "refused" || exit != 125 {
		t.Fatalf("refusal = %s/%s/%d", status, outcome, exit)
	}
}
