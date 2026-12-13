package foundation

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"
)

const gitTimeout = 120 * time.Second

// gitResult is a finished git run.
type gitResult struct {
	code   int
	stdout []byte
}

// startMessage is io_message for a program that could not start.
func startMessage(err error) string {
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
		if runtime.GOOS == "windows" {
			return osError("The system cannot find the file specified", 2)
		}
		return osError("No such file or directory", 2)
	}
	return ioMessage(err)
}

// runGit is run_git: git with the repository variables removed, no stdin, no
// console window and a two-minute limit.
func runGit(root string, args ...string) (*gitResult, error) {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if strings.EqualFold(name, "GIT_DIR") || strings.EqualFold(name, "GIT_WORK_TREE") || strings.EqualFold(name, "GIT_INDEX_FILE") {
			continue
		}
		env = append(env, kv)
	}
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"--no-optional-locks", "-C", root}, args...)...)
	cmd.Env = env
	cmd.WaitDelay = 5 * time.Second
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	hideWindow(cmd)
	err := cmd.Run()
	if err == nil {
		return &gitResult{code: 0, stdout: stdout.Bytes()}, nil
	}
	if ctx.Err() == context.DeadlineExceeded {
		return nil, newReportError("git %s timed out", args[0])
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return &gitResult{code: exitErr.ExitCode(), stdout: stdout.Bytes()}, nil
	}
	return nil, newReportError("%s", startMessage(err))
}

// decodeReplace is bytes.decode("utf-8", "replace").
func decodeReplace(data []byte) string {
	if utf8.Valid(data) {
		return string(data)
	}
	return strings.ToValidUTF8(string(data), "�")
}

// strictRealPath is os.path.realpath(path, strict=True).
func strictRealPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", newReportError("%s", ioMessage(err))
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", newReportError("%s", ioMessage(err))
	}
	return resolved, nil
}

// revisionSnapshot is revision_snapshot: HEAD and whether the tree is clean.
func revisionSnapshot(root string) (string, bool, error) {
	head, err := runGit(root, "rev-parse", "HEAD")
	if err != nil {
		return "", false, err
	}
	if head.code != 0 {
		return "", false, newReportError("git rev-parse HEAD failed")
	}
	commit := pyStrip(decodeReplace(head.stdout))
	if !validCommitID(strings.ToLower(commit)) {
		return "", false, newReportError("git returned an invalid full commit ID")
	}
	rootPath, err := strictRealPath(root)
	if err != nil {
		return "", false, err
	}
	top, err := runGit(root, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", false, err
	}
	if top.code != 0 {
		return "", false, newReportError("git rev-parse --show-toplevel failed")
	}
	topPath, err := strictRealPath(pyStrip(decodeReplace(top.stdout)))
	if err != nil {
		return "", false, err
	}
	if normcase(rootPath) != normcase(topPath) {
		return "", false, newReportError("declared source root is not the repository root")
	}
	status, err := runGit(root, "status", "--porcelain", "--untracked-files=all")
	if err != nil {
		return "", false, err
	}
	if status.code != 0 {
		return "", false, newReportError("git status --porcelain failed")
	}
	return commit, len(status.stdout) == 0, nil
}

// observedRevision is one repository's snapshot.
type observedRevision struct {
	commit string
	clean  bool
}

// binding is Binding: revision-binding errors and the revisions seen.
type binding struct {
	errors        []string
	revisionBound bool
	declared      map[string]string
	observed      map[string]observedRevision
}

func newBinding() *binding {
	return &binding{declared: map[string]string{}, observed: map[string]observedRevision{}}
}

func revisionUnproven(format string, args ...any) string {
	return "REVISION_UNPROVEN: " + fmt.Sprintf(format, args...)
}

// collectReferencedRoots is collect_referenced_roots.
func collectReferencedRoots(rows []row, header []string, m *manifest, roots map[string]bool) {
	if column := indexOfHeader(header, "Repository"); column >= 0 {
		for _, r := range rows {
			repo := pyStrip(r.cells[column])
			if _, ok := m.repoRoots[repo]; ok {
				roots[repo] = true
			}
		}
	}
	if column := indexOfHeader(header, "Source evidence"); column >= 0 {
		for _, r := range rows {
			for _, c := range extractEvidenceCitations(r.cells[column]) {
				if _, ok := m.repoRoots[c.repo]; ok {
					roots[c.repo] = true
				}
			}
		}
	}
	if column := indexOfHeader(header, "Repository provenance"); column >= 0 {
		for _, r := range rows {
			for _, entry := range provenanceEntries(r.cells[column]) {
				if before, _, found := strings.Cut(entry, ":"); found {
					repo := pyStrip(before)
					if _, ok := m.repoRoots[repo]; ok {
						roots[repo] = true
					}
				}
			}
		}
	}
}

// collectScopeRoots is collect_scope_roots: it reports whether every report
// scope maps to source repositories.
func collectScopeRoots(rows []row, header []string, m *manifest, strict bool, b *binding, roots map[string]bool) bool {
	complete := true
	scopeColumn := -1
	for position, name := range header {
		if name == "Scope" || name == "Platform" {
			scopeColumn = position
			break
		}
	}
	if scopeColumn < 0 {
		return complete
	}
	for _, r := range rows {
		scope := r.cells[scopeColumn]
		repositories, ok := m.scopeRepos[scope]
		switch {
		case ok && len(repositories) > 0:
			for _, repo := range repositories {
				roots[repo] = true
			}
		case ok:
			complete = false
			if strict {
				b.errors = append(b.errors, revisionUnproven("manifest has no source repositories for report scope `%s`", scope))
			}
		default:
			complete = false
			if strict {
				b.errors = append(b.errors, revisionUnproven("manifest lacks source repository mapping for report scope `%s`", scope))
			}
		}
	}
	return complete
}

// bindReportRevisions is bind_report_revisions.
func bindReportRevisions(rows []row, header []string, mode string, opts *options) *binding {
	b := newBinding()
	m := opts.manifest
	if m == nil {
		if opts.requireRevisions {
			b.errors = append(b.errors, revisionUnproven("--require-revisions requires --manifest"))
		}
		return b
	}

	strict := opts.requireRevisions
	roots := map[string]bool{}
	scopeMappingComplete := true
	if mode == "repo-ledger" {
		if opts.repository != nil {
			roots[*opts.repository] = true
		}
	} else {
		scopeMappingComplete = collectScopeRoots(rows, header, m, strict, b, roots)
	}
	if m.productRootDeclared {
		roots[m.product] = true
	}
	collectReferencedRoots(rows, header, m, roots)

	if mode == "canon" && opts.ledgers != nil {
		ledgerHeader := headers["repo-ledger"]
		for _, ledger := range opts.ledgers {
			ledgerRows, err := readTableFile(ledger, ledgerHeader)
			if err != nil {
				continue
			}
			collectReferencedRoots(ledgerRows, ledgerHeader, m, roots)
		}
	} else if (mode == "mechanism-cards" || mode == "final") && opts.canon != nil {
		canonHeader := headers["canon"]
		if canonRows, err := readTableFile(*opts.canon, canonHeader); err == nil {
			collectReferencedRoots(canonRows, canonHeader, m, roots)
		}
	}

	if strict && len(roots) == 0 {
		b.errors = append(b.errors, revisionUnproven("--require-revisions found no source roots used by the report"))
		return b
	}

	allBound := len(roots) > 0 && scopeMappingComplete
	for _, repo := range sortedKeys(roots) {
		root, hasRoot := m.repoRoots[repo]
		declared, hasDeclared := m.repoRevisions[repo]
		if !hasDeclared {
			if strict {
				b.errors = append(b.errors, revisionUnproven("manifest lacks exact repository revision for `%s`", repo))
			}
			allBound = false
			continue
		}
		b.declared[repo] = declared
		if !validCommitID(declared) {
			b.errors = append(b.errors, revisionUnproven("manifest has invalid full commit ID for `%s`", repo))
			allBound = false
			continue
		}
		if !hasRoot {
			b.errors = append(b.errors, revisionUnproven("manifest lacks source root for revision-bound repository `%s`", repo))
			allBound = false
			continue
		}
		commit, clean, err := revisionSnapshot(root)
		if err != nil {
			b.errors = append(b.errors, revisionUnproven("could not inspect repository snapshot for `%s`: %s", repo, err.Error()))
			allBound = false
			continue
		}
		b.observed[repo] = observedRevision{commit: commit, clean: clean}
		if !validCommitID(strings.ToLower(commit)) {
			b.errors = append(b.errors, revisionUnproven("source snapshot returned invalid full commit ID for `%s`", repo))
			allBound = false
			continue
		}
		if strings.ToLower(commit) != strings.ToLower(declared) {
			b.errors = append(b.errors, revisionUnproven("repository `%s` revision mismatch: manifest declares %s, source is %s", repo, declared, commit))
			allBound = false
		}
		if !clean {
			if strict {
				b.errors = append(b.errors, revisionUnproven("repository `%s` source snapshot has tracked or untracked changes", repo))
			}
			allBound = false
		}
	}
	b.revisionBound = allBound && len(b.errors) == 0
	return b
}
