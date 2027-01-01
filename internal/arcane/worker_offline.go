package arcane

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Orthic-Labs/legion/internal/workorder"
)

// ScratchProof is the only result emitted by the offline patch prover. Dir is
// retained as evidence; Candidate is the SHA of a commit derived from the
// scratch Git worktree, never from the caller's claimed diff.
type ScratchProof struct {
	Dir            string `json:"dir"`
	Candidate      string `json:"candidate"` // SHA of retained scratch HEAD commit
	Tree           string `json:"tree"`
	CombinedDigest string `json:"combined_digest"`
}

// ProvePatch applies one frozen patch in a disposable clone and proves the
// candidate and all prior accepted orders on the exact resulting tree. It is
// deliberately offline: no shell, model, build, network, remote or owner
// checkout effect is available through this API.
func ProvePatch(ctx context.Context, repo, root, base string, o workorder.Order, previous []workorder.Order, patch []byte) (ScratchProof, error) {
	var proof ScratchProof
	if err := validatePatchOrder(o, patch); err != nil {
		return proof, err
	}
	if strings.TrimSpace(repo) == "" || strings.TrimSpace(root) == "" || strings.TrimSpace(base) == "" {
		return proof, fmt.Errorf("repo, scratch root and base are required")
	}
	if err := contextErr(ctx); err != nil {
		return proof, err
	}
	dir, err := os.MkdirTemp(root, "arcane-offline-")
	if err != nil {
		return proof, fmt.Errorf("scratch: %w", err)
	}
	proof.Dir = dir
	if err := cloneOffline(ctx, repo, dir, base); err != nil {
		return proof, err
	}
	baseCommit, err := gitContext(ctx, dir, "rev-parse", "HEAD")
	if err != nil {
		return proof, fmt.Errorf("scratch base: %w", err)
	}
	paths, err := patchPaths(patch)
	if err != nil {
		return proof, err
	}
	if err := exactCoverage(paths, o.Writes, o.AllowedFiles); err != nil {
		return proof, err
	}
	if err := applyPatch(ctx, dir, patch); err != nil {
		return proof, err
	}
	if err := contextErr(ctx); err != nil {
		return proof, err
	}
	tree, err := writeTree(ctx, dir)
	if err != nil {
		return proof, err
	}
	if err := verifyAcceptance(ctx, dir, tree, o); err != nil {
		return proof, fmt.Errorf("candidate acceptance: %w", err)
	}
	for _, prior := range previous {
		if prior.Target != o.Target {
			return proof, fmt.Errorf("combined acceptance %s r%d: target differs from current order", prior.ID, prior.Revision)
		}
		if err := verifyAcceptance(ctx, dir, tree, prior); err != nil {
			return proof, fmt.Errorf("combined acceptance %s r%d: %w", prior.ID, prior.Revision, err)
		}
	}
	files, err := gitContext(ctx, dir, "diff", "--cached", "--name-only", "-z", baseCommit)
	if err != nil {
		return proof, fmt.Errorf("candidate files: %w", err)
	}
	changed := splitNUL(files)
	if err := exactCoverage(changed, o.Writes, o.AllowedFiles); err != nil {
		return proof, fmt.Errorf("candidate coverage: %w", err)
	}
	if err := contextErr(ctx); err != nil {
		return proof, err
	}
	candidate, err := captureCandidateContext(ctx, dir, baseCommit, o.AllowedFiles)
	if err != nil {
		return proof, fmt.Errorf("candidate identity: %w", err)
	}
	commit, err := retainScratchCommit(ctx, dir, tree, baseCommit)
	if err != nil {
		return proof, err
	}
	if got, e := gitContext(ctx, dir, "rev-parse", "HEAD"); e != nil || got != commit {
		if errors.Is(e, errScratchCleanupUnconfirmed) {
			return proof, e
		}
		return proof, fmt.Errorf("scratch candidate HEAD mismatch")
	}
	_ = candidate // source-derived scope/ancestry validation above is required
	proof.Candidate, proof.Tree = commit, tree
	proof.CombinedDigest = combinedDigest(tree, append([]workorder.Order{o}, previous...)...)
	return proof, nil
}

func validatePatchOrder(o workorder.Order, patch []byte) error {
	if strings.TrimSpace(o.ID) == "" || o.Revision < 1 {
		return fmt.Errorf("order identity required")
	}
	if o.Method.Type != "patch" {
		return fmt.Errorf("order method must be patch")
	}
	expected := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(o.Method.InputHash)), "sha256:")
	if len(expected) != sha256.Size*2 {
		return fmt.Errorf("patch input_hash must be 64 hex characters")
	}
	if _, err := hex.DecodeString(expected); err != nil {
		return fmt.Errorf("patch input_hash: %w", err)
	}
	actual := sha256.Sum256(patch)
	if hex.EncodeToString(actual[:]) != expected {
		return fmt.Errorf("patch input hash mismatch")
	}
	if strings.TrimSpace(o.Target) == "" || len(o.Writes) == 0 || len(o.AllowedFiles) == 0 {
		return fmt.Errorf("order target, writes and allowed files are required")
	}
	for _, path := range append(append([]string{}, o.Writes...), o.AllowedFiles...) {
		if err := safeRelativePath(path); err != nil {
			return fmt.Errorf("order path: %w", err)
		}
	}
	return nil
}

func cloneOffline(ctx context.Context, repo, dir, base string) error {
	if err := runFixed(ctx, "", "git", "clone", "--no-local", "--no-hardlinks", "--no-checkout", repo, dir); err != nil {
		return fmt.Errorf("scratch clone: %w", err)
	}
	if err := runFixed(ctx, dir, "git", "checkout", "--detach", base); err != nil {
		return fmt.Errorf("scratch checkout: %w", err)
	}
	// A scratch prover never has a writable remote. Remove the clone's origin,
	// then verify that no remote remains before applying any input.
	if err := runFixed(ctx, dir, "git", "remote", "remove", "origin"); err != nil {
		if errors.Is(err, errScratchCleanupUnconfirmed) {
			return err
		}
		if remotes, e := gitContext(ctx, dir, "remote"); e != nil || strings.TrimSpace(remotes) != "" {
			if errors.Is(e, errScratchCleanupUnconfirmed) {
				return e
			}
			return fmt.Errorf("remove scratch remote: %w", err)
		}
	}
	remotes, err := gitContext(ctx, dir, "remote")
	if errors.Is(err, errScratchCleanupUnconfirmed) {
		return err
	}
	if err != nil || strings.TrimSpace(remotes) != "" {
		return fmt.Errorf("scratch has writable remote")
	}
	return nil
}

func applyPatch(ctx context.Context, dir string, patch []byte) error {
	f, err := os.CreateTemp(dir, ".arcane-patch-*")
	if err != nil {
		return fmt.Errorf("patch staging: %w", err)
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err := f.Write(patch); err != nil {
		f.Close()
		return fmt.Errorf("patch staging: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("patch staging: %w", err)
	}
	if err := runFixed(ctx, dir, "git", "apply", "--index", "--whitespace=nowarn", "--", name); err != nil {
		return fmt.Errorf("apply frozen patch: %w", err)
	}
	return nil
}

func runFixed(ctx context.Context, dir, name string, args ...string) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	var cmd *exec.Cmd
	if name == "git" {
		cmd = isolatedGitCommand(ctx, dir, args...)
	} else {
		cmd = exec.CommandContext(ctx, name, args...)
		if dir != "" {
			cmd.Dir = dir
		}
	}
	if out, err := scratchOutput(ctx, cmd, true); err != nil {
		if errors.Is(err, errScratchCleanupUnconfirmed) {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return contextErr(ctx)
}

func runFixedInput(ctx context.Context, dir, input, name string, args ...string) (string, error) {
	if err := contextErr(ctx); err != nil {
		return "", err
	}
	var cmd *exec.Cmd
	if name == "git" {
		cmd = isolatedGitCommand(ctx, dir, args...)
	} else {
		cmd = exec.CommandContext(ctx, name, args...)
		cmd.Dir = dir
	}
	cmd.Stdin = strings.NewReader(input)
	out, err := scratchOutput(ctx, cmd, false)
	if err != nil {
		if errors.Is(err, errScratchCleanupUnconfirmed) {
			return "", err
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("%s: %w", name, err)
	}
	if err := contextErr(ctx); err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func retainScratchCommit(ctx context.Context, dir, tree, parent string) (string, error) {
	commit, err := runFixedInput(ctx, dir, "offline Arcane scratch candidate\n", "git", "-c", "user.name=Arcane", "-c", "user.email=arcane@localhost", "commit-tree", tree, "-p", parent)
	if err != nil {
		return "", fmt.Errorf("retain scratch candidate: %w", err)
	}
	if len(commit) < 7 {
		return "", fmt.Errorf("retain scratch candidate: invalid commit")
	}
	if err := runFixed(ctx, dir, "git", "update-ref", "HEAD", commit, parent); err != nil {
		return "", fmt.Errorf("retain scratch HEAD: %w", err)
	}
	return commit, nil
}

func contextErr(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
		return nil
	}
}

func patchPaths(patch []byte) ([]string, error) {
	var paths []string
	for _, line := range strings.Split(string(patch), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.HasPrefix(line, "diff --git ") {
			rest := strings.TrimPrefix(line, "diff --git ")
			if !strings.HasPrefix(rest, "a/") {
				return nil, fmt.Errorf("patch has invalid diff path")
			}
			sep := strings.Index(rest, " b/")
			if sep < 0 {
				return nil, fmt.Errorf("patch missing destination path")
			}
			paths = append(paths, rest[2:sep])
			paths = append(paths, rest[sep+3:])
		}
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("patch has no git file paths")
	}
	uniq := map[string]bool{}
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "/dev/null" || p == "" {
			continue
		}
		if err := safeRelativePath(p); err != nil {
			return nil, err
		}
		uniq[filepath.ToSlash(filepath.Clean(p))] = true
	}
	paths = paths[:0]
	for p := range uniq {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	if len(paths) == 0 {
		return nil, fmt.Errorf("patch changes no repository file")
	}
	return paths, nil
}

func exactCoverage(actual, writes, allowed []string) error {
	want := pathSet(writes)
	allow := pathSet(allowed)
	got := pathSet(actual)
	if len(got) != len(actual) {
		return fmt.Errorf("duplicate or invalid changed path")
	}
	for p := range got {
		if !allow[p] || !want[p] {
			return fmt.Errorf("changed path %q is outside exact order scope", p)
		}
	}
	for p := range want {
		if !allow[p] || !got[p] {
			return fmt.Errorf("order write %q is not covered by patch", p)
		}
	}
	return nil
}

func pathSet(paths []string) map[string]bool {
	out := map[string]bool{}
	for _, p := range paths {
		p = filepath.ToSlash(filepath.Clean(strings.TrimSpace(p)))
		if p != "" && p != "." {
			out[p] = true
		}
	}
	return out
}

func splitNUL(s string) []string {
	var out []string
	for _, p := range strings.Split(s, "\x00") {
		if strings.TrimSpace(p) != "" {
			out = append(out, filepath.ToSlash(strings.TrimSpace(p)))
		}
	}
	return out
}

func writeTree(ctx context.Context, dir string) (string, error) {
	if err := runFixed(ctx, dir, "git", "add", "--all", "--", "."); err != nil {
		return "", fmt.Errorf("stage scratch tree: %w", err)
	}
	tree, err := gitContext(ctx, dir, "write-tree")
	if err != nil {
		return "", fmt.Errorf("write scratch tree: %w", err)
	}
	return tree, nil
}

func verifyAcceptance(ctx context.Context, dir, tree string, o workorder.Order) error {
	if strings.TrimSpace(o.Target) == "" {
		return fmt.Errorf("missing order target")
	}
	checks := o.Acceptance
	if o.QuickCheck != nil {
		checks = append(append([]workorder.Check(nil), checks...), *o.QuickCheck)
	}
	if len(checks) == 0 {
		return fmt.Errorf("order has no acceptance checks")
	}
	for _, path := range o.Writes {
		path = filepath.ToSlash(filepath.Clean(path))
		blob, err := gitContext(ctx, dir, "ls-tree", "-r", "--full-tree", tree, "--", path)
		if errors.Is(err, errScratchCleanupUnconfirmed) {
			return err
		}
		if err != nil || strings.TrimSpace(blob) == "" {
			return fmt.Errorf("write path %q absent from actual Git tree", path)
		}
	}
	covered := map[string]bool{}
	for _, check := range checks {
		if check.Manual {
			return fmt.Errorf("check %s is manual, not an offline proof", check.ID)
		}
		if check.Target != o.Target {
			return fmt.Errorf("check %s target %q differs from order target %q", check.ID, check.Target, o.Target)
		}
		if check.Kind != "sha256" {
			return fmt.Errorf("check %s kind %q is not permitted offline", check.ID, check.Kind)
		}
		fields := strings.Fields(check.Command)
		if len(fields) != 2 || len(fields[0]) != 64 {
			return fmt.Errorf("check %s command must be a SHA-256 digest followed by a path", check.ID)
		}
		path := filepath.ToSlash(filepath.Clean(fields[1]))
		if err := safeRelativePath(path); err != nil {
			return fmt.Errorf("check %s: %w", check.ID, err)
		}
		if !pathSet(o.AllowedFiles)[path] {
			return fmt.Errorf("check %s path %q outside allowed files", check.ID, path)
		}
		blob, err := gitContext(ctx, dir, "ls-tree", "-r", "--full-tree", tree, "--", path)
		if errors.Is(err, errScratchCleanupUnconfirmed) {
			return err
		}
		if err != nil || strings.TrimSpace(blob) == "" {
			return fmt.Errorf("check %s path %q absent from actual Git tree", check.ID, path)
		}
		parts := strings.Fields(blob)
		if len(parts) < 3 || parts[1] != "blob" {
			return fmt.Errorf("check %s path %q is not a Git blob", check.ID, path)
		}
		data, err := gitBytesContext(ctx, dir, "cat-file", "blob", parts[2])
		if err != nil {
			return fmt.Errorf("check %s Git blob: %w", check.ID, err)
		}
		h := sha256.Sum256(data)
		gotSHA := hex.EncodeToString(h[:])
		expected := strings.ToLower(fields[0])
		covered[path] = true
		if _, err := hex.DecodeString(expected); err != nil || gotSHA != expected {
			return fmt.Errorf("check %s SHA-256 mismatch", check.ID)
		}
	}
	for _, file := range o.Writes {
		if !covered[file] {
			return fmt.Errorf("no independent hash check for %s", file)
		}
	}
	return contextErr(ctx)
}

func combinedDigest(tree string, orders ...workorder.Order) string {
	copyOrders := append([]workorder.Order(nil), orders...)
	sort.Slice(copyOrders, func(i, j int) bool {
		if copyOrders[i].ID != copyOrders[j].ID {
			return copyOrders[i].ID < copyOrders[j].ID
		}
		return copyOrders[i].Revision < copyOrders[j].Revision
	})
	var b strings.Builder
	b.WriteString(tree)
	for _, o := range copyOrders {
		b.WriteByte(0)
		b.WriteString(o.ID)
		b.WriteByte(0)
		b.WriteString(fmt.Sprint(o.Revision))
		for _, c := range o.Acceptance {
			b.WriteByte(0)
			b.WriteString(c.ID)
			b.WriteByte(0)
			b.WriteString(c.Kind)
			b.WriteByte(0)
			b.WriteString(c.Target)
			b.WriteByte(0)
			b.WriteString(c.Command)
		}
	}
	h := sha256.Sum256([]byte(b.String()))
	return "sha256:" + hex.EncodeToString(h[:])
}
