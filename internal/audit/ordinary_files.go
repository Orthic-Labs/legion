package audit

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	// OrdinaryFilesKind names the frozen file list of an ordinary audit run.
	OrdinaryFilesKind = "legion-audit-files"
	// MaxJudgedFileBytes is the largest file a reviewer is asked to read.
	MaxJudgedFileBytes = 1 << 20
	binarySniffBytes   = 8000
)

// FrozenFile is one file of the frozen list. Digest is the inventory digest taken when the list was frozen.
type FrozenFile struct {
	Path   string `json:"path"`
	Digest string `json:"digest"`
	Judged bool   `json:"judged"`
	Skip   string `json:"skip,omitempty"`
}

// FrozenFiles is the list of files an ordinary audit judges, fixed before any check runs.
type FrozenFiles struct {
	SchemaVersion int          `json:"schemaVersion"`
	Kind          string       `json:"kind"`
	Digest        string       `json:"digest"`
	Files         []FrozenFile `json:"files"`
}

// Judged returns the files a reviewer can read, in path order.
func (f FrozenFiles) Judged() []FrozenFile {
	out := make([]FrozenFile, 0, len(f.Files))
	for _, file := range f.Files {
		if file.Judged {
			out = append(out, file)
		}
	}
	return out
}

// SkipCounts counts the files that are not judged, by reason.
func (f FrozenFiles) SkipCounts() map[string]int {
	out := map[string]int{}
	for _, file := range f.Files {
		if !file.Judged {
			out[file.Skip]++
		}
	}
	return out
}

func frozenFilesDigest(files []FrozenFile) string {
	h := sha256.New()
	for _, f := range files {
		fmt.Fprintf(h, "%s\t%s\t%t\n", f.Path, f.Digest, f.Judged)
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

// FreezeFiles lists every inventory entry under root and marks the ones a reviewer can read.
func FreezeFiles(ctx context.Context, root string, inventory []byte) (FrozenFiles, error) {
	var doc inventoryDoc
	if err := json.Unmarshal(inventory, &doc); err != nil {
		return FrozenFiles{}, fmt.Errorf("cannot read inventory: %w", err)
	}
	files := make([]FrozenFile, 0, len(doc.Entries))
	for _, entry := range doc.Entries {
		if err := ctx.Err(); err != nil {
			return FrozenFiles{}, err
		}
		file := FrozenFile{Path: entry.Path}
		if entry.Digest != nil {
			file.Digest = *entry.Digest
		}
		file.Judged, file.Skip = classifyJudged(root, entry.Path, file.Digest)
		files = append(files, file)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return FrozenFiles{SchemaVersion: 1, Kind: OrdinaryFilesKind, Digest: frozenFilesDigest(files), Files: files}, nil
}

// Readable files no reviewer is asked to judge. The scanners still read them, and the report counts them by reason.
const (
	skipSample = "test sample"
	skipBundle = "minified bundle"
	skipRecord = "dated or archived record"
)

var recordPathRe = regexp.MustCompile(`(?i)(?:^|/)(?:archive|provenance)/`)

func unreviewedReason(p string) string {
	switch {
	case fixturePath(p):
		return skipSample
	case sampleOrBundle(p):
		return skipBundle
	}
	switch strings.ToLower(path.Ext(p)) {
	case ".md", ".json", ".jsonl", ".csv", ".txt":
		if recordPathRe.MatchString(p) || datedRecordRe.MatchString(p) {
			return skipRecord
		}
	}
	return ""
}

// readable reports a file whose bytes a scanner can use, whether or not a reviewer is asked to judge it.
func (f FrozenFile) readable() bool {
	return f.Judged || f.Skip == skipSample || f.Skip == skipBundle || f.Skip == skipRecord
}

func classifyJudged(root, rel, digest string) (bool, string) {
	if !strings.HasPrefix(digest, "sha256:") {
		return false, "oversize"
	}
	full := filepath.Join(root, filepath.FromSlash(rel))
	info, err := os.Lstat(full)
	switch {
	case err != nil:
		return false, "unreadable"
	case info.Mode()&os.ModeSymlink != 0:
		return false, "symlink"
	case !info.Mode().IsRegular():
		return false, "not-regular"
	case info.Size() > MaxJudgedFileBytes:
		return false, "oversize"
	}
	f, err := os.Open(full)
	if err != nil {
		return false, "unreadable"
	}
	defer f.Close()
	head := make([]byte, binarySniffBytes)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return false, "unreadable"
	}
	if bytes.IndexByte(head[:n], 0) >= 0 {
		return false, "binary"
	}
	if reason := unreviewedReason(rel); reason != "" {
		return false, reason
	}
	return true, ""
}

// WriteFrozenFiles writes files.json into the run folder; it never replaces an existing list.
func WriteFrozenFiles(dir string, files FrozenFiles) error {
	raw, err := json.MarshalIndent(files, "", "  ")
	if err != nil {
		return err
	}
	return writeRunFile(dir, "files.json", append(raw, '\n'))
}

// ReadFrozenFiles reads files.json and checks that its digest matches its list.
func ReadFrozenFiles(dir string) (FrozenFiles, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "files.json"))
	if err != nil {
		return FrozenFiles{}, err
	}
	var files FrozenFiles
	if err := json.Unmarshal(raw, &files); err != nil {
		return FrozenFiles{}, fmt.Errorf("files.json is not valid: %w", err)
	}
	if files.Kind != OrdinaryFilesKind || files.SchemaVersion != 1 {
		return FrozenFiles{}, errors.New("files.json is not a Legion frozen file list")
	}
	if frozenFilesDigest(files.Files) != files.Digest {
		return FrozenFiles{}, errors.New("files.json digest does not match its list")
	}
	for i, f := range files.Files {
		if !safeReasoningPath(f.Path) || !filepath.IsLocal(filepath.FromSlash(f.Path)) || i > 0 && files.Files[i-1].Path >= f.Path {
			return FrozenFiles{}, fmt.Errorf("files.json has a non-local, duplicate or out-of-order path at entry %d", i)
		}
	}
	return files, nil
}

// GitFacts is what git says about the folder before the run folder exists.
type GitFacts struct {
	Available bool   `json:"available"`
	Commit    string `json:"commit"`
	Tree      string `json:"tree"`
	Dirty     bool   `json:"dirty"`
}

// ObserveGitFacts reads the commit, the tree and whether the working tree differs from it. Anything under .audit is ignored.
func ObserveGitFacts(ctx context.Context, root string) GitFacts {
	commit, err := runInventoryGit(ctx, root, "rev-parse", "HEAD")
	if err != nil {
		return GitFacts{}
	}
	tree, err := runInventoryGit(ctx, root, "rev-parse", "HEAD^{tree}")
	if err != nil {
		return GitFacts{}
	}
	status, err := runInventoryGit(ctx, root, "status", "--porcelain=v1", "-z", "--untracked-files=normal", "--", ".", ":!.audit")
	if err != nil {
		return GitFacts{}
	}
	return GitFacts{Available: true, Commit: strings.TrimSpace(string(commit)), Tree: strings.TrimSpace(string(tree)), Dirty: len(bytes.TrimSpace(status)) > 0}
}

// ReadJudgedSources reads the given frozen files from root and refuses any whose bytes differ from the frozen digest.
func ReadJudgedSources(root string, files []FrozenFile) (map[string][]byte, error) {
	out := make(map[string][]byte, len(files))
	for _, f := range files {
		if !safeReasoningPath(f.Path) || !f.readable() {
			return nil, fmt.Errorf("unjudged or unsafe source path %q", f.Path)
		}
		data, err := os.OpenInRoot(root, filepath.FromSlash(f.Path))
		if err != nil {
			return nil, fmt.Errorf("%s cannot be read: %w", f.Path, err)
		}
		source, err := io.ReadAll(io.LimitReader(data, MaxJudgedFileBytes+1))
		data.Close()
		if err != nil || len(source) > MaxJudgedFileBytes {
			return nil, fmt.Errorf("%s is unreadable or exceeds the review limit", f.Path)
		}
		sum := sha256.Sum256(source)
		if "sha256:"+hex.EncodeToString(sum[:]) != f.Digest {
			return nil, fmt.Errorf("%s changed since the file list was frozen", f.Path)
		}
		out[f.Path] = source
	}
	return out, nil
}
