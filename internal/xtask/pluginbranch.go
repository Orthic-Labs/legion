package xtask

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	PluginBranchKind       = "legion-plugin-branch"
	PluginBranchDefaultRef = "plugin"
	pluginBranchRecord     = "plugin-branch.json"
	pluginBranchIdentity   = "legion-release.json"
)

type PluginBranchOptions struct {
	Repo       string
	Tree       string
	Out        string
	Ref        string
	Repository string
	Force      bool
}

type PluginBranchResult struct {
	SchemaVersion  int    `json:"schemaVersion"`
	Kind           string `json:"kind"`
	ReleaseVersion string `json:"releaseVersion"`
	SourceRevision string `json:"sourceRevision"`
	Repository     string `json:"repository"`
	Ref            string `json:"ref"`
	Files          int    `json:"files"`
	TreeSHA256     string `json:"treeSha256"`
	Branch         string `json:"branch"`
	Marketplace    string `json:"marketplace"`
}

var (
	pluginBranchRefPattern  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,99}$`)
	pluginBranchRepoPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*/[A-Za-z0-9][A-Za-z0-9._-]*$`)
	pluginBranchPrograms    = [][]byte{{0x7f, 'E', 'L', 'F'}, {'M', 'Z'}, {0xfe, 0xed, 0xfa, 0xce}, {0xfe, 0xed, 0xfa, 0xcf}, {0xce, 0xfa, 0xed, 0xfe}, {0xcf, 0xfa, 0xed, 0xfe}, {0xca, 0xfe, 0xba, 0xbe}, {0xca, 0xfe, 0xba, 0xbf}, {0xbe, 0xba, 0xfe, 0xca}, {0xbf, 0xba, 0xfe, 0xca}, {0x00, 'a', 's', 'm'}}
)

func pluginBranchIsProgram(path string) (bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer file.Close()
	head := make([]byte, 4)
	n, err := io.ReadFull(file, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return false, err
	}
	for _, magic := range pluginBranchPrograms {
		if n >= len(magic) && bytes.Equal(head[:len(magic)], magic) {
			return true, nil
		}
	}
	return false, nil
}

func pluginBranchDigest(dir string) (string, int, error) {
	var names []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("plugin-branch: %s is a symlink or special file", path)
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		names = append(names, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return "", 0, err
	}
	sort.Strings(names)
	whole := sha256.New()
	for _, name := range names {
		path := filepath.Join(dir, filepath.FromSlash(name))
		program, err := pluginBranchIsProgram(path)
		if err != nil {
			return "", 0, err
		}
		if program {
			return "", 0, fmt.Errorf("plugin-branch: %s is a compiled program; the branch holds the plugin folder and no program", name)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return "", 0, err
		}
		sum := sha256.Sum256(raw)
		fmt.Fprintf(whole, "%s\x00%s\n", name, hex.EncodeToString(sum[:]))
	}
	return hex.EncodeToString(whole.Sum(nil)), len(names), nil
}

func pluginBranchReadRecord(out string) (PluginBranchResult, error) {
	var result PluginBranchResult
	raw, err := os.ReadFile(filepath.Join(out, pluginBranchRecord))
	if err != nil {
		return result, fmt.Errorf("plugin-branch: %w", err)
	}
	if err := json.Unmarshal(raw, &result); err != nil || result.Kind != PluginBranchKind || result.Branch != "branch" || result.Marketplace != "marketplace.json" {
		return result, fmt.Errorf("plugin-branch: %s is not a plugin branch record", filepath.Join(out, pluginBranchRecord))
	}
	return result, nil
}

func pluginBranchWindowsTree(plugin string) (bool, error) {
	raw, err := os.ReadFile(filepath.Join(plugin, filepath.FromSlash(assembleClaudeHooksRel)))
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return bytes.Contains(raw, []byte(`legion-hook.cmd`)), nil
}

func PluginBranch(opts PluginBranchOptions) (PluginBranchResult, error) {
	result := PluginBranchResult{SchemaVersion: 1, Kind: PluginBranchKind, Ref: opts.Ref, Repository: opts.Repository}
	if result.Ref == "" {
		result.Ref = PluginBranchDefaultRef
	}
	if !pluginBranchRefPattern.MatchString(result.Ref) || strings.Contains(result.Ref, "..") || strings.HasSuffix(result.Ref, "/") || result.Ref == "main" {
		return result, fmt.Errorf("plugin-branch: %q is not a branch name for the plugin (it is never main)", result.Ref)
	}
	if !pluginBranchRepoPattern.MatchString(result.Repository) {
		return result, fmt.Errorf("plugin-branch: %q is not an owner/name repository", result.Repository)
	}
	if opts.Tree == "" || opts.Out == "" {
		return result, errors.New("plugin-branch: a release tree and an output directory are required")
	}
	plugin := filepath.Join(opts.Tree, "plugin")
	raw, err := os.ReadFile(filepath.Join(plugin, pluginBranchIdentity))
	if err != nil {
		return result, fmt.Errorf("plugin-branch: %s is not an assembled release tree: %w", opts.Tree, err)
	}
	var identity struct {
		Kind     string `json:"kind"`
		Version  string `json:"releaseVersion"`
		Revision string `json:"sourceRevision"`
	}
	if err := json.Unmarshal(raw, &identity); err != nil || identity.Kind != "legion-plugin-release" || identity.Version == "" || identity.Revision == "" {
		return result, fmt.Errorf("plugin-branch: %s/%s names no release", plugin, pluginBranchIdentity)
	}
	result.ReleaseVersion, result.SourceRevision = identity.Version, identity.Revision
	windows, err := pluginBranchWindowsTree(plugin)
	if err != nil {
		return result, err
	}
	if windows {
		return result, errors.New("plugin-branch: this tree was assembled for Windows; the branch serves every system and is made from a macOS or Linux tree")
	}
	for _, need := range []string{".claude-plugin/plugin.json", "core/hooks/legion-hook", "core/hooks/legion-hook.cmd", assembleClaudeHooksRel} {
		if info, err := os.Stat(filepath.Join(plugin, filepath.FromSlash(need))); err != nil || !info.Mode().IsRegular() {
			return result, fmt.Errorf("plugin-branch: the plugin has no %s", need)
		}
	}
	if _, err := os.Stat(opts.Out); err == nil {
		if !opts.Force {
			return result, fmt.Errorf("plugin-branch: %s exists; pass --force to replace it", opts.Out)
		}
		if _, err := pluginBranchReadRecord(opts.Out); err != nil {
			return result, fmt.Errorf("plugin-branch: %s was not made by this command and is not replaced", opts.Out)
		}
		if err := os.RemoveAll(opts.Out); err != nil {
			return result, err
		}
	}
	branch := filepath.Join(opts.Out, "branch")
	if err := assembleCopyTree(plugin, branch, assembleDefaultFilter()); err != nil {
		return result, err
	}
	digest, files, err := pluginBranchDigest(branch)
	if err != nil {
		_ = os.RemoveAll(opts.Out)
		return result, err
	}
	result.TreeSHA256, result.Files = digest, files
	market, err := assembleReadObject(filepath.Join(opts.Repo, ".claude-plugin", "marketplace.json"))
	if err != nil {
		_ = os.RemoveAll(opts.Out)
		return result, err
	}
	if err := assembleSetPluginSource(market, func(entry map[string]any) {
		entry["source"] = map[string]any{"source": "github", "repo": result.Repository, "ref": result.Ref}
		entry["version"] = result.ReleaseVersion
	}); err != nil {
		_ = os.RemoveAll(opts.Out)
		return result, err
	}
	result.Branch, result.Marketplace = "branch", "marketplace.json"
	if err := assembleWriteJSON(filepath.Join(opts.Out, result.Marketplace), market); err != nil {
		return result, err
	}
	if err := assembleWriteJSON(filepath.Join(opts.Out, pluginBranchRecord), result); err != nil {
		return result, err
	}
	return result, nil
}

func VerifyPluginBranch(out string) (PluginBranchResult, error) {
	result, err := pluginBranchReadRecord(out)
	if err != nil {
		return result, err
	}
	digest, files, err := pluginBranchDigest(filepath.Join(out, result.Branch))
	if err != nil {
		return result, err
	}
	if digest != result.TreeSHA256 || files != result.Files {
		return result, errors.New("plugin-branch: the branch folder does not match its record")
	}
	for _, kept := range []string{"bin", "share"} {
		if _, err := os.Stat(filepath.Join(out, result.Branch, kept)); err == nil {
			return result, fmt.Errorf("plugin-branch: the branch folder holds %s; it holds the plugin only", kept)
		}
	}
	market, err := assembleReadObject(filepath.Join(out, result.Marketplace))
	if err != nil {
		return result, err
	}
	found := false
	plugins, _ := market["plugins"].([]any)
	for _, p := range plugins {
		entry, _ := p.(map[string]any)
		if entry == nil || entry["name"] != "legion" {
			continue
		}
		source, _ := entry["source"].(map[string]any)
		found = source != nil && source["source"] == "github" && source["repo"] == result.Repository && source["ref"] == result.Ref && entry["version"] == result.ReleaseVersion
	}
	if !found {
		return result, errors.New("plugin-branch: the marketplace file does not point at the branch by ref")
	}
	return result, nil
}
