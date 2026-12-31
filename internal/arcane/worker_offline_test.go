package arcane

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/workorder"
)

func offlinePatchOrder(patch []byte, writes []string, checks []workorder.Check) workorder.Order {
	h := sha256.Sum256(patch)
	return workorder.Order{
		ID: "current", Revision: 1, Target: "linux", AllowedFiles: writes,
		Writes: writes, Method: workorder.Method{Type: "patch", InputHash: "sha256:" + hex.EncodeToString(h[:])},
		Acceptance: checks,
	}
}

func offlineCheck(id, path, target string) workorder.Check {
	contents := map[string][]byte{"main.txt": []byte("changed\n"), "old.txt": []byte("old\n")}
	h := sha256.Sum256(contents[path])
	return workorder.Check{ID: hex.EncodeToString(h[:]), Kind: "sha256", Command: hex.EncodeToString(h[:]) + " " + path, Target: target}
}

func makeOfflineRepo(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	runGit(t, d, "init")
	if err := os.WriteFile(filepath.Join(d, "main.txt"), []byte("base\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "old.txt"), []byte("old\n"), 0600); err != nil {
		t.Fatal(err)
	}
	runGit(t, d, "add", ".")
	runGit(t, d, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "-m", "base")
	return d
}

func TestProvePatchSuccessfulExactCandidateAndNoOwnerEffects(t *testing.T) {
	repo := makeOfflineRepo(t)
	base, err := git(repo, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	before, err := git(repo, "status", "--porcelain")
	if err != nil {
		t.Fatal(err)
	}
	patch := []byte("diff --git a/main.txt b/main.txt\n--- a/main.txt\n+++ b/main.txt\n@@ -1 +1 @@\n-base\n+changed\n")
	o := offlinePatchOrder(patch, []string{"main.txt"}, []workorder.Check{offlineCheck("current-check", "main.txt", "linux")})
	prior := workorder.Order{ID: "prior", Revision: 2, Target: "linux", AllowedFiles: []string{"old.txt"}, Writes: []string{"old.txt"}, Acceptance: []workorder.Check{offlineCheck("prior-check", "old.txt", "linux")}}
	proof, err := ProvePatch(context.Background(), repo, t.TempDir(), base, o, []workorder.Order{prior}, patch)
	if err != nil {
		t.Fatal(err)
	}
	if proof.Dir == "" || proof.Tree == "" || proof.CombinedDigest == "" || proof.Candidate == "" {
		t.Fatalf("incomplete proof: %+v", proof)
	}
	gotCandidate, err := git(proof.Dir, "rev-parse", "HEAD")
	if err != nil || gotCandidate != proof.Candidate {
		t.Fatalf("candidate binding: %q %v", proof.Candidate, err)
	}
	after, err := git(repo, "status", "--porcelain")
	if err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatalf("owner checkout changed: before %q after %q", before, after)
	}
	gotBase, err := git(repo, "rev-parse", "HEAD")
	if err != nil || gotBase != base {
		t.Fatalf("owner HEAD changed: %q %v", gotBase, err)
	}
}

func TestProvePatchRefusesHashAndCoverage(t *testing.T) {
	repo := makeOfflineRepo(t)
	base, _ := git(repo, "rev-parse", "HEAD")
	patch := []byte("diff --git a/main.txt b/main.txt\n--- a/main.txt\n+++ b/main.txt\n@@ -1 +1 @@\n-base\n+changed\n")
	badHash := offlinePatchOrder(patch, []string{"main.txt"}, []workorder.Check{offlineCheck("check", "main.txt", "linux")})
	badHash.Method.InputHash = "sha256:" + strings.Repeat("0", 64)
	if _, err := ProvePatch(context.Background(), repo, t.TempDir(), base, badHash, nil, patch); err == nil || !strings.Contains(err.Error(), "hash mismatch") {
		t.Fatalf("hash refusal: %v", err)
	}
	badCoverage := offlinePatchOrder(patch, []string{"other.txt"}, []workorder.Check{offlineCheck("check", "other.txt", "linux")})
	if _, err := ProvePatch(context.Background(), repo, t.TempDir(), base, badCoverage, nil, patch); err == nil || !strings.Contains(err.Error(), "outside exact order scope") {
		t.Fatalf("coverage refusal: %v", err)
	}
}

func TestProvePatchCombinedFailureRefusesPriorAcceptance(t *testing.T) {
	repo := makeOfflineRepo(t)
	base, _ := git(repo, "rev-parse", "HEAD")
	patch := []byte("diff --git a/main.txt b/main.txt\n--- a/main.txt\n+++ b/main.txt\n@@ -1 +1 @@\n-base\n+changed\n")
	o := offlinePatchOrder(patch, []string{"main.txt"}, []workorder.Check{offlineCheck("current-check", "main.txt", "linux")})
	prior := workorder.Order{ID: "prior", Revision: 1, Target: "linux", AllowedFiles: []string{"missing.txt"}, Writes: []string{"missing.txt"}, Acceptance: []workorder.Check{offlineCheck("prior-check", "missing.txt", "linux")}}
	_, err := ProvePatch(context.Background(), repo, t.TempDir(), base, o, []workorder.Order{prior}, patch)
	if err == nil || !strings.Contains(err.Error(), "combined acceptance prior") {
		t.Fatalf("combined failure: %v", err)
	}
}

func TestProvePatchRefusesWrongFrozenSHA(t *testing.T) {
	repo := makeOfflineRepo(t)
	base, _ := git(repo, "rev-parse", "HEAD")
	patch := []byte("diff --git a/main.txt b/main.txt\n--- a/main.txt\n+++ b/main.txt\n@@ -1 +1 @@\n-base\n+changed\n")
	wrong := workorder.Check{ID: strings.Repeat("0", 64), Kind: "sha256", Command: strings.Repeat("0", 64) + " main.txt", Target: "linux"}
	o := offlinePatchOrder(patch, []string{"main.txt"}, []workorder.Check{wrong})
	_, err := ProvePatch(context.Background(), repo, t.TempDir(), base, o, nil, patch)
	if err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
		t.Fatalf("wrong frozen SHA: %v", err)
	}
}

func TestProvePatchHonorsCancellationBeforeScratchGit(t *testing.T) {
	repo := makeOfflineRepo(t)
	base, _ := git(repo, "rev-parse", "HEAD")
	patch := []byte("diff --git a/main.txt b/main.txt\n--- a/main.txt\n+++ b/main.txt\n@@ -1 +1 @@\n-base\n+changed\n")
	o := offlinePatchOrder(patch, []string{"main.txt"}, []workorder.Check{offlineCheck("check", "main.txt", "linux")})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ProvePatch(ctx, repo, t.TempDir(), base, o, nil, patch); err != context.Canceled {
		t.Fatalf("cancellation error = %v", err)
	}
}

func TestContextBoundGitHelperStopsImmediately(t *testing.T) {
	d := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := gitContext(ctx, d, "status"); err != context.Canceled {
		t.Fatalf("git cancellation error = %v", err)
	}
	if _, err := gitBytesContext(ctx, d, "status"); err != context.Canceled {
		t.Fatalf("gitBytes cancellation error = %v", err)
	}
}
