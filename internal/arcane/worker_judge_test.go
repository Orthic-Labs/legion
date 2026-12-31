package arcane

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestHelperArcaneCommand(t *testing.T) {
	if os.Getenv("ARCANE_HELPER") == "" {
		return
	}
	if os.Getenv("ARCANE_HELPER") == "worker" {
		if err := os.WriteFile(filepath.Join("src", "worker.txt"), []byte("candidate"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if os.Getenv("ARCANE_HELPER") == "mutate" {
		if err := os.WriteFile(filepath.Join("src", "judge.txt"), []byte("changed"), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestJudgeRejectsWrongScopeAndBindsReceipt(t *testing.T) {
	d := t.TempDir()
	runGit(t, d, "init")
	os.WriteFile(filepath.Join(d, "base.txt"), []byte("base"), 0600)
	runGit(t, d, "add", "base.txt")
	runGit(t, d, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "-m", "base")
	r := Judge(context.Background(), JudgeSpec{CheckID: "check", OrderID: "o", OrderRevision: 1, AttemptID: "a", Candidate: Candidate{Base: "HEAD", Commit: "abc", Tree: "tree", Files: []string{"outside.txt"}}, Host: Host{ID: "h", OS: "linux", Architecture: "amd64"}, Dir: d, Command: []string{"true"}, AllowedWrites: []string{"inside.txt"}})
	if r.Result != "blocked" || !strings.Contains(r.Reason, "outside declared scope") {
		t.Fatalf("%+v", r)
	}
}

func TestRunWorkerCapturesCandidateAndStopsOnBadPacket(t *testing.T) {
	r := RunWorker(context.Background(), WorkerSpec{AttemptID: "", OrderID: "o", OrderRevision: 1, Lease: "l", Dir: t.TempDir(), Command: []string{"true"}})
	if r.State != "failed" {
		t.Fatalf("%+v", r)
	}
}

func TestRunBoundedAttemptSuccessfulEndToEnd(t *testing.T) {
	repo := t.TempDir()
	runGit(t, repo, "init")
	if err := os.Mkdir(filepath.Join(repo, "src"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "src", "base.txt"), []byte("base"), 0600); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", ".")
	runGit(t, repo, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "-m", "base")
	exe, err := filepath.Abs(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	result := RunBoundedAttempt(context.Background(), AttemptSpec{
		Repo: repo, Base: "HEAD", ScratchRoot: t.TempDir(), TrustedExecutables: []string{exe},
		Worker: WorkerSpec{AttemptID: "a", OrderID: "o", OrderRevision: 1, Lease: "l", Command: []string{exe, "-test.run=TestHelperArcaneCommand"}, Env: []string{"ARCANE_HELPER=worker"}, AllowedWrites: []string{"src"}},
		Judge:  JudgeSpec{CheckID: "check", OrderID: "o", OrderRevision: 1, AttemptID: "a", Host: Host{ID: "h", OS: "test", Architecture: "amd64"}, Command: []string{exe, "-test.run=TestHelperArcaneCommand"}, AllowedWrites: []string{"src"}},
	})
	if result.State != "pass" || result.Worker.State != "candidate" || result.Judge.Result != "pass" {
		t.Fatalf("%+v", result)
	}
	if result.Scratch == "" {
		t.Fatal("missing scratch evidence")
	}
}

func TestRunBoundedAttemptBlocksJudgeMutation(t *testing.T) {
	repo := t.TempDir()
	runGit(t, repo, "init")
	if err := os.Mkdir(filepath.Join(repo, "src"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "src", "base.txt"), []byte("base"), 0600); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", ".")
	runGit(t, repo, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "-m", "base")
	exe, err := filepath.Abs(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	result := RunBoundedAttempt(context.Background(), AttemptSpec{
		Repo: repo, Base: "HEAD", ScratchRoot: t.TempDir(), TrustedExecutables: []string{exe},
		Worker: WorkerSpec{AttemptID: "a", OrderID: "o", OrderRevision: 1, Lease: "l", Command: []string{exe, "-test.run=TestHelperArcaneCommand"}, Env: []string{"ARCANE_HELPER=worker"}, AllowedWrites: []string{"src"}},
		Judge:  JudgeSpec{CheckID: "check", OrderID: "o", OrderRevision: 1, AttemptID: "a", Host: Host{ID: "h", OS: "test", Architecture: "amd64"}, Command: []string{exe, "-test.run=TestHelperArcaneCommand"}, Env: []string{"ARCANE_HELPER=mutate"}, AllowedWrites: []string{"src"}},
	})
	if result.State != "blocked" || !strings.Contains(result.Judge.Reason, "changed candidate identity") {
		t.Fatalf("%+v", result)
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	c := exec.Command("git", args...)
	c.Dir = dir
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
}
