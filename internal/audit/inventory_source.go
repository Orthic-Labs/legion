package audit

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/env"
)

const inventoryReadLimit = 32 * 1024 * 1024

// CollectAuditInventory creates the same schema-1, digest-bound inventory as
// the Rust filesystem source. It only reads files below root; symlinks are
// represented by their link text and are never followed.
func CollectAuditInventory(ctx context.Context, root, repositoryID, generation string) ([]byte, error) {
	return collectAuditInventory(ctx, root, repositoryID, generation, false, nil)
}

// ObserveFilesystemInventory derives its generation from the exact entries
// being returned. It supplies no execution authority or plan signature.
func ObserveFilesystemInventory(ctx context.Context, root string) ([]byte, error) {
	return observeFilesystem(ctx, root, nil)
}

func observeFilesystem(ctx context.Context, root string, capture func(string, []byte)) ([]byte, error) {
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil || !filepath.IsAbs(resolved) {
		return nil, fmt.Errorf("inventory requires an absolute repository root")
	}
	if _, err := os.Lstat(filepath.Join(resolved, ".legion-audit-snapshot")); !os.IsNotExist(err) {
		return nil, fmt.Errorf("snapshot requires a signed plan")
	}
	return collectAuditInventory(ctx, resolved, resolved, "", true, capture)
}

func collectAuditInventory(ctx context.Context, root, repositoryID, generation string, derive bool, capture func(string, []byte)) ([]byte, error) {
	if ctx == nil {
		return nil, fmt.Errorf("inventory context is nil")
	}
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, fmt.Errorf("could not resolve Audit root: %w", err)
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		if err != nil {
			return nil, fmt.Errorf("could not inspect Audit root: %w", err)
		}
		return nil, fmt.Errorf("Audit root must be a directory")
	}
	if strings.TrimSpace(repositoryID) == "" || (!derive && strings.TrimSpace(generation) == "") {
		return nil, fmt.Errorf("repository and generation are required")
	}
	rootDir, err := os.OpenRoot(resolved)
	if err != nil {
		return nil, fmt.Errorf("could not open Audit root: %w", err)
	}
	defer rootDir.Close()
	tracked, err := gitInventoryFiles(ctx, resolved)
	if err != nil {
		return nil, err
	}
	entries := make([]inventoryEntryDoc, 0)
	err = filepath.WalkDir(resolved, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return fmt.Errorf("could not inventory repository: %w", walkErr)
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if path != resolved && d.IsDir() && excludedInventoryDir(d.Name()) {
			return filepath.SkipDir
		}
		if path == resolved || (d.IsDir() && d.Type()&os.ModeSymlink == 0) {
			return nil
		}
		if d.IsDir() || d.Type()&os.ModeType != 0 && d.Type()&os.ModeSymlink == 0 {
			return nil
		}
		rel, err := filepath.Rel(resolved, path)
		if err != nil {
			return fmt.Errorf("inventory path escaped Audit root: %w", err)
		}
		rel = filepath.ToSlash(rel)
		if rel == ".legion-audit-snapshot" || rel == "" || strings.HasPrefix(rel, "../") || rel == ".." {
			return nil
		}
		if tracked != nil && !tracked[rel] {
			return nil
		}
		if !filepath.IsLocal(filepath.FromSlash(rel)) || strings.ContainsAny(rel, `\:`) {
			return fmt.Errorf("invalid inventory path %s", rel)
		}
		var data []byte
		var digest *string
		if d.Type()&os.ModeSymlink != 0 {
			before, e := rootDir.Lstat(filepath.FromSlash(rel))
			if e != nil || before.Mode()&os.ModeSymlink == 0 {
				return fmt.Errorf("inventory symlink changed: %s", rel)
			}
			target, err := os.Readlink(path)
			if err != nil {
				return fmt.Errorf("could not read inventory symlink %s: %w", path, err)
			}
			after, e := rootDir.Lstat(filepath.FromSlash(rel))
			if e != nil || !os.SameFile(before, after) {
				return fmt.Errorf("inventory symlink changed: %s", rel)
			}
			data = []byte(target)
		} else {
			st, err := rootDir.Lstat(filepath.FromSlash(rel))
			if err != nil {
				return fmt.Errorf("could not inspect inventory file %s: %w", path, err)
			}
			if !st.Mode().IsRegular() {
				return fmt.Errorf("inventory file %s is not regular", path)
			}
			if st.Size() > inventoryReadLimit {
				d, err := inventoryBlobDigest(ctx, rootDir, rel, st)
				if err != nil {
					return err
				}
				value := fmt.Sprintf("oversize:%d:%s", st.Size(), d)
				digest = &value
			} else {
				data, err = readInventoryFile(rootDir, rel, st)
				if err != nil {
					return fmt.Errorf("could not read inventory file %s: %w", path, err)
				}
				if capture != nil {
					capture(rel, data)
				}
			}
		}
		entry := inventoryEntryDoc{Path: rel, Symbols: []string{}, Dependencies: []string{}, PackageScripts: []string{}, SourceFile: inventorySourcePath(rel), Digest: digest}
		if digest == nil {
			sum := sha256.Sum256(data)
			value := "sha256:" + hex.EncodeToString(sum[:])
			entry.Digest = &value
			entry.Dependencies = inventoryDependencies(filepath.Base(rel), data)
			if filepath.Base(rel) == "package.json" {
				var doc struct {
					Scripts map[string]json.RawMessage `json:"scripts"`
				}
				if json.Unmarshal(data, &doc) == nil {
					for key := range doc.Scripts {
						entry.PackageScripts = append(entry.PackageScripts, key)
					}
					sort.Strings(entry.PackageScripts)
				}
			}
		}
		entries = append(entries, entry)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	if derive {
		digest, err := CanonicalEvidenceDigest(marshalRuntimeJSON(entries))
		if err != nil {
			return nil, err
		}
		generation = "filesystem:" + digest
	}
	doc := inventoryDoc{RepositoryID: repositoryID, Generation: generation, Entries: entries}
	sum := sha256.Sum256(canonicalInventoryTuple(&doc))
	doc.Digest = "sha256:" + hex.EncodeToString(sum[:])
	out, err := json.Marshal(struct {
		SchemaVersion int `json:"schemaVersion"`
		*inventoryDoc
	}{1, &doc})
	if err != nil {
		return nil, fmt.Errorf("could not encode inventory: %w", err)
	}
	if err := verifyInventoryDigest(out, doc.Digest); err != nil {
		return nil, err
	}
	return out, nil
}

func excludedInventoryDir(name string) bool {
	switch name {
	case ".git", ".audit", ".legion-cache", "node_modules", "target":
		return true
	}
	return false
}

func inventorySourcePath(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".astro", ".bash", ".c", ".cc", ".cjs", ".cpp", ".cs", ".cts", ".cxx", ".dart", ".erb", ".erl", ".ex", ".exs", ".fs", ".fsx", ".go", ".h", ".hh", ".hpp", ".hs", ".html", ".java", ".jl", ".js", ".jsx", ".kt", ".kts", ".lua", ".m", ".mjs", ".mm", ".mts", ".php", ".phtml", ".pl", ".pm", ".ps1", ".psm1", ".py", ".r", ".rb", ".rs", ".scala", ".sh", ".sql", ".svelte", ".swift", ".ts", ".tsx", ".vb", ".vue", ".zsh":
		return true
	}
	return false
}

func gitInventoryFiles(ctx context.Context, root string) (map[string]bool, error) {
	out, err := runInventoryGit(ctx, root, "rev-parse", "--is-inside-work-tree")
	if err != nil {
		if errors.Is(err, errNoInventoryGit) || strings.Contains(strings.ToLower(err.Error()), "not a git repository") {
			return nil, nil
		}
		return nil, fmt.Errorf("could not inspect git repository: %w", err)
	}
	if strings.TrimSpace(string(out)) != "true" {
		return nil, fmt.Errorf("git repository check returned invalid result")
	}
	out, err = runInventoryGit(ctx, root, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return nil, fmt.Errorf("could not list git inventory files: %w", err)
	}
	files := map[string]bool{}
	for _, raw := range strings.Split(string(out), "\x00") {
		if raw != "" {
			rel := filepath.ToSlash(raw)
			files[rel] = true
		}
	}
	return files, nil
}

func runInventoryGit(ctx context.Context, root string, args ...string) ([]byte, error) {
	gitCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	git, err := inventoryGitPath(root)
	if err != nil {
		return nil, err
	}
	gitArgs := []string{"--no-optional-locks"}
	for _, arg := range []string{"core.fsmonitor=false", "core.hooksPath=" + os.DevNull, "core.attributesFile=" + os.DevNull, "core.pager=cat", "core.untrackedCache=false", "gc.auto=0", "diff.external=", "core.quotePath=false", "core.sshCommand=", "core.askPass=", "core.gitProxy=", "credential.helper=", "uploadpack.packObjectsHook=", "protocol.allow=never", "protocol.ext.allow=never", "submodule.recurse=false", "diff.ignoreSubmodules=all", "status.submoduleSummary=false", "log.showSignature=false", "gpg.program=", "gpg.ssh.program=", "gpg.x509.program=", "gpg.ssh.allowedSignersFile=", "core.alternateRefsCommand=", "core.alternateRefsPrefixes="} {
		gitArgs = append(gitArgs, "-c", arg)
	}
	gitArgs = append(gitArgs, "-C", root)
	cmd := exec.CommandContext(gitCtx, git, append(gitArgs, args...)...)
	cmd.Env = []string{"LC_ALL=C", "GIT_NO_REPLACE_OBJECTS=1", "GIT_NO_LAZY_FETCH=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0"}
	host := env.Capture()
	for _, k := range []string{"SystemRoot", "TEMP", "TMP", "TMPDIR"} {
		if v, ok := host.NonEmpty(k); ok {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	cmd.WaitDelay = 2 * time.Second
	stdout, stderr := inventoryGitOutput{limit: 256 << 20}, inventoryGitOutput{limit: 64 << 10}
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	out := stdout.buf.Bytes()
	if stdout.overflow || stderr.overflow {
		return nil, fmt.Errorf("inventory git output exceeded bound")
	}
	if gitCtx.Err() != nil {
		return nil, gitCtx.Err()
	}
	if err != nil {
		msg := strings.TrimSpace(stderr.buf.String())
		if msg != "" {
			return nil, fmt.Errorf("%w: %s", err, msg)
		}
		return nil, err
	}
	return out, nil
}

func readInventoryFile(root *os.Root, rel string, expected os.FileInfo) ([]byte, error) {
	f, err := root.Open(filepath.FromSlash(rel))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(expected, opened) || !opened.Mode().IsRegular() || opened.Size() != expected.Size() {
		return nil, fmt.Errorf("inventory file changed while opening")
	}
	data, err := io.ReadAll(io.LimitReader(f, inventoryReadLimit+1))
	if err != nil || len(data) > inventoryReadLimit || int64(len(data)) != expected.Size() {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("inventory file changed while reading")
	}
	return data, nil
}

func inventoryBlobDigest(ctx context.Context, root *os.Root, rel string, expected os.FileInfo) (string, error) {
	path := filepath.FromSlash(rel)
	size := expected.Size()
	format := "sha1"
	out, err := runInventoryGit(ctx, root.Name(), "rev-parse", "--show-object-format")
	if err != nil && !errors.Is(err, errNoInventoryGit) && !strings.Contains(err.Error(), "not a git repository") {
		return "", err
	}
	if strings.TrimSpace(string(out)) == "sha256" {
		format = "sha256"
	}
	var h hash.Hash
	if format == "sha256" {
		h = sha256.New()
	} else {
		h = sha1.New()
	}
	io.WriteString(h, fmt.Sprintf("blob %d\x00", size))
	f, err := root.Open(path)
	if err != nil {
		return "", fmt.Errorf("could not read inventory file %s: %w", rel, err)
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(expected, opened) || !opened.Mode().IsRegular() || opened.Size() != size {
		return "", fmt.Errorf("inventory file %s changed while opening", rel)
	}
	if n, err := io.Copy(h, io.LimitReader(f, size+1)); err != nil {
		return "", fmt.Errorf("could not read inventory file %s: %w", rel, err)
	} else if n != size {
		return "", fmt.Errorf("inventory file %s changed while reading", rel)
	}
	return format + ":" + hex.EncodeToString(h.Sum(nil)), nil
}

type inventoryGitOutput struct {
	buf      bytes.Buffer
	limit    int
	overflow bool
}

func (b *inventoryGitOutput) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.buf.Len() {
		b.overflow = true
		return 0, fmt.Errorf("inventory git output exceeded bound")
	}
	return b.buf.Write(p)
}

var errNoInventoryGit = errors.New("trusted git unavailable")

func inventoryGitPath(root string) (string, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	names := []string{"/usr/bin/git", "/opt/homebrew/bin/git", "/usr/local/bin/git", "/bin/git"}
	name := "git"
	if runtime.GOOS == "windows" {
		names = []string{"C:/Program Files/Git/cmd/git.exe", "C:/Program Files (x86)/Git/cmd/git.exe"}
		name = "git.exe"
	}
	path, _ := env.Capture().Path()
	for _, dir := range filepath.SplitList(path) {
		if filepath.IsAbs(dir) {
			names = append(names, filepath.Join(dir, name))
		}
	}
	for _, candidate := range names {
		resolved, err := filepath.EvalSymlinks(candidate)
		if err != nil || !filepath.IsAbs(resolved) {
			continue
		}
		if rel, err := filepath.Rel(root, resolved); err == nil && filepath.IsLocal(rel) {
			continue
		}
		info, err := os.Stat(resolved)
		if err == nil && info.Mode().IsRegular() && (runtime.GOOS == "windows" || info.Mode()&0111 != 0) {
			return resolved, nil
		}
	}
	return "", errNoInventoryGit
}
