package install

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// GitHooksOwn are the hooks Legion installs itself; every other hook the
// previous directory holds is passed through.
var GitHooksOwn = []string{"pre-commit", "pre-push", "post-commit"}

// GitHookNames is git's full hook list, used to pick which hooks of the
// previous directory to chain.
var GitHookNames = []string{
	"applypatch-msg", "pre-applypatch", "post-applypatch", "pre-commit", "pre-merge-commit", "prepare-commit-msg",
	"commit-msg", "post-commit", "pre-rebase", "post-checkout", "post-merge", "pre-push", "pre-receive", "update",
	"proc-receive", "post-receive", "post-update", "reference-transaction", "push-to-checkout", "pre-auto-gc",
	"post-rewrite", "sendemail-validate", "fsmonitor-watchman", "p4-changelist", "p4-prepare-changelist",
	"p4-post-changelist", "p4-pre-submit", "post-index-change",
}

// Chain is chain.json: how to undo and what to run after Legion's own check.
type Chain struct {
	V                 int     `json:"v"`
	PreviousLocal     *string `json:"previous_local"`
	PreviousEffective string  `json:"previous_effective"`
	InstalledAt       int64   `json:"installed_at"`
}

// HookRecordFile is the sidecar of chain.json in Legion's hook directory. It
// holds the sha256 of the exact text Legion last wrote for each hook, so that a
// later refresh can tell a hook it wrote and nobody touched from one a person
// edited. chain.json is left as it is: an earlier release reads and rewrites it.
const HookRecordFile = "written.json"

// hookRecord is written.json.
type hookRecord struct {
	V      int               `json:"v"`
	SHA256 map[string]string `json:"sha256"`
}

func hookDigest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// readHookRecord returns the recorded digests of dir, hook name to sha256. A
// directory with no record, or one that does not parse, has an empty map: no hook
// is then owned by its digest.
func readHookRecord(dir string) map[string]string {
	out := map[string]string{}
	raw, err := os.ReadFile(filepath.Join(dir, HookRecordFile))
	if err != nil {
		return out
	}
	var rec hookRecord
	if json.Unmarshal(raw, &rec) != nil {
		return out
	}
	for hook, sum := range rec.SHA256 {
		out[hook] = sum
	}
	return out
}

func encodeHookRecord(sums map[string]string) ([]byte, error) {
	encoded, err := json.MarshalIndent(hookRecord{V: 1, SHA256: sums}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(encoded, '\n'), nil
}

func shQuote(text string) string { return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'" }

// shUnquote reverses shQuote: text must be exactly one single-quoted word.
func shUnquote(text string) (string, bool) {
	if len(text) < 2 || text[0] != '\'' || text[len(text)-1] != '\'' {
		return "", false
	}
	parts := strings.Split(text[1:len(text)-1], `'\''`)
	for _, part := range parts {
		if strings.Contains(part, "'") {
			return "", false
		}
	}
	return strings.Join(parts, "'"), true
}

func (e Env) exeName(name string) string {
	if e.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func (e Env) git(dir string, args ...string) (string, int, error) {
	if e.Git == nil {
		return "", 127, fmt.Errorf("git runner is not configured")
	}
	return e.Git(dir, args...)
}

func (e Env) gitOut(dir string, args ...string) (string, bool) {
	out, code, err := e.git(dir, args...)
	if err != nil || code != 0 {
		return "", false
	}
	return strings.TrimSpace(out), true
}

func (e Env) repoTop(start string) (string, error) {
	top, ok := e.gitOut(start, "rev-parse", "--show-toplevel")
	if !ok || top == "" {
		return "", fmt.Errorf("%s is not inside a git repository", slash(start))
	}
	return filepath.Clean(filepath.FromSlash(top)), nil
}

func (e Env) commonDir(top string) (string, error) {
	raw, ok := e.gitOut(top, "rev-parse", "--git-common-dir")
	if !ok || raw == "" {
		return "", fmt.Errorf("git common directory not found in %s", slash(top))
	}
	raw = filepath.FromSlash(raw)
	if !filepath.IsAbs(raw) {
		raw = filepath.Join(top, raw)
	}
	return filepath.Clean(raw), nil
}

func (e Env) hooksDir(top string) (string, error) {
	common, err := e.commonDir(top)
	if err != nil {
		return "", err
	}
	return filepath.Join(common, "legion", "hooks"), nil
}

// configValue reads core.hooksPath at scope (--local or --global). ok is false
// when unset.
func (e Env) configValue(top, scope string, asPath bool) (string, bool) {
	args := []string{"config"}
	if asPath {
		args = append(args, "--path")
	}
	args = append(args, scope, "--get", "core.hooksPath")
	return e.gitOut(top, args...)
}

func (e Env) absHooksPath(top, value string) string {
	value = filepath.FromSlash(value)
	if !filepath.IsAbs(value) {
		value = filepath.Join(top, value)
	}
	return slash(filepath.Clean(value))
}

func (e Env) resolvePrevious(top string) (*string, string, error) {
	var previousLocal *string
	if v, ok := e.configValue(top, "--local", false); ok {
		previousLocal = &v
	}
	for _, scope := range []string{"--local", "--global"} {
		if v, ok := e.configValue(top, scope, true); ok && v != "" {
			return previousLocal, e.absHooksPath(top, v), nil
		}
	}
	common, err := e.commonDir(top)
	if err != nil {
		return nil, "", err
	}
	return previousLocal, slash(filepath.Join(common, "hooks")), nil
}

func (e Env) readChain(top string) (*Chain, error) {
	dir, err := e.hooksDir(top)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Join(dir, "chain.json"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var chain Chain
	if err := json.Unmarshal(raw, &chain); err != nil {
		return nil, fmt.Errorf("%s does not parse: %w", slash(filepath.Join(dir, "chain.json")), err)
	}
	return &chain, nil
}

func previousHookNames(previous string) []string {
	entries, err := os.ReadDir(filepath.FromSlash(previous))
	if err != nil {
		return nil
	}
	var names []string
	for _, ent := range entries {
		name := ent.Name()
		if !contains(GitHookNames, name) || contains(GitHooksOwn, name) {
			continue
		}
		if info, err := os.Stat(filepath.Join(filepath.FromSlash(previous), name)); err == nil && info.Mode().IsRegular() {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

func contains(list []string, value string) bool {
	for _, x := range list {
		if x == value {
			return true
		}
	}
	return false
}

// GitHookMark tags every hook Legion generates, so a later refresh can tell its
// own file from one a person wrote or edited into the same place.
const GitHookMark = "LG_GIT_HOOK=legion"

// gitShimHead is the preamble every Legion hook shares. It names both layouts'
// programs and picks one when the hook runs, not when it is written: the hook
// outlives the release that wrote it, and a downgrade or an upgrade made by an
// installer that does not refresh the hooks must not leave it calling a
// program the active release does not have. The release identity decides, as in
// ProgramsOfEarlierLayout (layout.go); lg_old below is that function.
func (e Env) gitShimHead(hook, previous string) []string {
	return []string{
		"#!/bin/sh",
		"# " + GitHookMark + ": written by legion install git; legion update refreshes it, and it is left alone when edited",
		"LG_ROOT=" + shQuote(slash(e.Root)),
		"LG_LEGION=" + shQuote(slash(filepath.Join(e.Root, "bin", e.exeName("legion")))),
		"LG_OLD_GUARD=" + shQuote(slash(filepath.Join(e.Root, "bin", e.exeName("lg-guard")))),
		"LG_OLD_VERIFY=" + shQuote(slash(filepath.Join(e.Root, "bin", e.exeName("lg-verify")))),
		"LG_OLD_DECIDE=" + shQuote(slash(filepath.Join(e.Root, "bin", e.exeName("lg-decide")))),
		"LG_PREVIOUS=" + shQuote(previous),
		"LG_HOOK=" + hook,
		`here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)`,
		"lg_old() {",
		`  lg_ver=$(sed -n 's/.*"releaseVersion"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$LG_ROOT/share/legion/release.json" 2>/dev/null | sed -n 1p)`,
		"  lg_ver=${lg_ver#v}",
		"  lg_core=${lg_ver%%[-+]*}",
		`  case "$lg_core" in`,
		`    ""|*[!0-9.]*|.*|*..*|*.|*.*.*.*) ;;`,
		"    *.*.*)",
		"      lg_major=${lg_core%%.*}; lg_rest=${lg_core#*.}; lg_minor=${lg_rest%%.*}; lg_patch=${lg_rest#*.}",
		`      if [ "$lg_major" -gt 1 ] || { [ "$lg_major" -eq 1 ] && { [ "$lg_minor" -gt 0 ] || [ "$lg_patch" -ge 10 ]; }; }; then return 1; fi`,
		`      if [ "$lg_major" -ge 1 ]; then return 0; fi;;`,
		"  esac",
		`  [ -f "$LG_OLD_GUARD" ]`,
		"}",
		"if lg_old; then",
		// An earlier release's own hooks ran `lg-verify --status --for commit|push`;
		// 1.0.8 has no `lg-guard commit-check`, so the earlier layout runs that.
		`  lg_guard=$LG_OLD_VERIFY; lg_decide=$LG_OLD_DECIDE; lg_decide_sub=`,
		`  lg_commit_check() { "$LG_OLD_VERIFY" --status --for commit </dev/null; }`,
		`  lg_push_check() { "$LG_OLD_VERIFY" --status --for push </dev/null; }`,
		"else",
		`  lg_guard=$LG_LEGION; lg_decide=$LG_LEGION; lg_decide_sub=decide`,
		`  lg_commit_check() { "$LG_LEGION" guard commit-check </dev/null; }`,
		`  lg_push_check() { "$LG_LEGION" guard push-check; }`,
		"fi",
	}
}

var gitShimTail = []string{
	`if [ -n "$LG_PREVIOUS" ] && [ "$LG_PREVIOUS" != "$here" ] && [ -x "$LG_PREVIOUS/$LG_HOOK" ]; then`,
	`  exec "$LG_PREVIOUS/$LG_HOOK" "$@"`,
	"fi",
	"exit 0",
	"",
}

// GitShim returns the text of one of Legion's own hooks. The checks are the
// active release's guard and decide: `legion guard` and `legion decide` from
// 1.0.10, the lg-guard and lg-decide programs before it. No interpreter is
// involved.
func (e Env) GitShim(hook, previous string) string {
	head := e.gitShimHead(hook, previous)
	switch hook {
	case "post-commit":
		body := []string{
			`if [ -f "$lg_decide" ]; then`,
			`  ( "$lg_decide" ${lg_decide_sub:+"$lg_decide_sub"} commit --rev HEAD </dev/null >/dev/null 2>&1 & )`,
			"fi",
		}
		return strings.Join(concat(head, body, gitShimTail), "\n")
	case "pre-push":
		return strings.Join(concat(head, prePushLines()), "\n")
	}
	body := []string{
		`lg_unverified() { mkdir -p "$HOME/.legion" && printf '%s unverified git-hook %s: %s\n' "$(date +%s)" "$LG_HOOK" "$1" >> "$HOME/.legion/hook-errors.log"; }`,
		`if [ -f "$lg_guard" ]; then`,
		"  lg_commit_check",
		"  code=$?",
		`  if [ "$code" -ne 0 ]; then exit "$code"; fi`,
		"else",
		`  lg_unverified "no-${lg_guard##*/}"`,
		"fi",
	}
	return strings.Join(concat(head, body, gitShimTail), "\n")
}

func concat(parts ...[]string) []string {
	var out []string
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// prePushLines hands the refs git pushes to the active release's `guard
// push-check`, which asks the gate for each outgoing commit. A push whose every
// remote ref is under refs/heads/backup/ is not checked: it only preserves
// source. When the program is missing the push goes with a logged warning.
// Previous-hook chaining is static.
func prePushLines() []string {
	return []string{
		"lg_sentinel=__LEGION_PRE_PUSH_SENTINEL__",
		`lg_refs=$(cat; printf '%s' "$lg_sentinel")`,
		"lg_refs=${lg_refs%$lg_sentinel}",
		"lg_backup=0",
		"lg_backup_only() {",
		"  lg_seen=0",
		`  while IFS= read -r lg_line || [ -n "$lg_line" ]; do`,
		`    case "$lg_line" in *"$(printf '\r')") lg_line=${lg_line%"$(printf '\r')"};; esac`,
		"    IFS=' \t'",
		`    set -- $lg_line`,
		`    if [ "$#" -ne 4 ]; then return 1; fi`,
		`    case "$3" in refs/heads/backup/?*) ;; *) return 1;; esac`,
		"    lg_seen=1",
		"  done",
		`  [ "$lg_seen" -eq 1 ]`,
		"}",
		"set -f",
		`if [ -n "$lg_refs" ] && printf '%s' "$lg_refs" | lg_backup_only; then`,
		"  lg_backup=1",
		"fi",
		`if [ "$lg_backup" -ne 1 ]; then`,
		`  if [ -f "$lg_guard" ]; then`,
		`    printf '%s' "$lg_refs" | lg_push_check`,
		"    code=$?",
		`    if [ "$code" -ne 0 ]; then exit "$code"; fi`,
		"  else",
		`    mkdir -p "$HOME/.legion" && printf '%s unverified git-hook %s: %s\n' "$(date +%s)" "$LG_HOOK" "no-${lg_guard##*/}" >> "$HOME/.legion/hook-errors.log"`,
		`    printf 'legion pre-push: not checked: the Legion root %s has no bin/%s. Reinstall Legion, then run legion install git --repair here.\n' "$LG_ROOT" "${lg_guard##*/}" >&2`,
		"  fi",
		"fi",
		`if [ -n "$LG_PREVIOUS" ] && [ "$LG_PREVIOUS" != "$here" ] && [ -x "$LG_PREVIOUS/$LG_HOOK" ]; then`,
		`  if [ -z "$lg_refs" ]; then exec "$LG_PREVIOUS/$LG_HOOK" "$@" </dev/null; fi`,
		`  printf '%s' "$lg_refs" | "$LG_PREVIOUS/$LG_HOOK" "$@"`,
		"  exit $?",
		"fi",
		"exit 0",
		"",
	}
}

// PassthroughShim chains a hook of the previous directory Legion does not own.
func PassthroughShim(hook, previous string) string {
	return strings.Join([]string{
		"#!/bin/sh",
		"LG_PREVIOUS=" + shQuote(previous),
		"LG_HOOK=" + hook,
		`here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)`,
		`if [ -n "$LG_PREVIOUS" ] && [ "$LG_PREVIOUS" != "$here" ] && [ -x "$LG_PREVIOUS/$LG_HOOK" ]; then`,
		`  exec "$LG_PREVIOUS/$LG_HOOK" "$@"`,
		"fi",
		"exit 0",
		"",
	}, "\n")
}

// GitInstall points core.hooksPath at Legion's hook directory in top, chaining
// whatever hooks the repository already used. repair rewrites an existing
// install without re-reading the previous configuration.
func (e *Env) GitInstall(top string, repair, dry bool, txn *Txn) error {
	legionDir, err := e.hooksDir(top)
	if err != nil {
		return err
	}
	legionSlash := slash(legionDir)
	chain, err := e.readChain(top)
	if err != nil {
		return err
	}
	localNow, hasLocal := e.configValue(top, "--local", true)
	inside := hasLocal && localNow != "" && e.absHooksPath(top, localNow) == legionSlash
	if repair && chain == nil {
		return fmt.Errorf("legion git hooks are not installed in %s; run legion install git first", slash(top))
	}
	if inside && chain == nil {
		return fmt.Errorf("core.hooksPath already points at %s but chain.json is missing; nothing was changed", legionSlash)
	}
	var previousLocal *string
	var previous string
	if chain != nil && (inside || repair) {
		previousLocal, previous = chain.PreviousLocal, chain.PreviousEffective
	} else {
		if previousLocal, previous, err = e.resolvePrevious(top); err != nil {
			return err
		}
		if slash(previous) == legionSlash {
			return fmt.Errorf("the previous hook directory resolves to the legion directory; nothing was changed")
		}
	}
	installedAt := e.now().Unix()
	if chain != nil {
		installedAt = chain.InstalledAt
	}
	info := Chain{V: 1, PreviousLocal: previousLocal, PreviousEffective: previous, InstalledAt: installedAt}
	chained := previousHookNames(previous)
	// A file already in Legion's directory that Legion did not write, or that was
	// edited since, is not replaced, repair or not: the hook is a person's.
	known := []string{previous}
	if chain != nil {
		known = append(known, chain.PreviousEffective)
	}
	for _, hook := range append(append([]string{}, GitHooksOwn...), chained...) {
		if _, exists, owned, err := e.gitHookFile(legionDir, hook, known...); err != nil {
			return err
		} else if exists && !owned {
			return fmt.Errorf("%s is not a hook Legion wrote, or it was edited since; move it aside, then run legion install git again. Nothing was changed", slash(filepath.Join(legionDir, hook)))
		}
	}
	written := readHookRecord(legionDir)
	for _, hook := range GitHooksOwn {
		text := e.GitShim(hook, previous)
		if err := txn.WriteFile(filepath.Join(legionDir, hook), []byte(text), 0o755); err != nil {
			return err
		}
		written[hook] = hookDigest(text)
	}
	for _, hook := range chained {
		text := PassthroughShim(hook, previous)
		if err := txn.WriteFile(filepath.Join(legionDir, hook), []byte(text), 0o755); err != nil {
			return err
		}
		written[hook] = hookDigest(text)
	}
	record, err := encodeHookRecord(written)
	if err != nil {
		return err
	}
	if err := txn.WriteFile(filepath.Join(legionDir, HookRecordFile), record, 0); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return err
	}
	if err := txn.WriteFile(filepath.Join(legionDir, "chain.json"), append(encoded, '\n'), 0); err != nil {
		return err
	}
	shown := "unset"
	if previousLocal != nil {
		shown = *previousLocal
	}
	if dry {
		e.println("would set core.hooksPath to %s (previous: %s)", legionSlash, shown)
		return nil
	}
	if out, code, err := e.git(top, "config", "--local", "core.hooksPath", legionSlash); err != nil || code != 0 {
		return fmt.Errorf("git config failed: %s", strings.TrimSpace(out))
	}
	txn.NoteGit(top)
	e.println("core.hooksPath -> %s", legionSlash)
	e.println("previous core.hooksPath: %s", shown)
	e.println("previous hooks run after legion passes: %s", slash(previous))
	if len(chained) > 0 {
		e.println("chained hooks: %s", strings.Join(chained, ", "))
	}
	return nil
}

// GitRollback restores the repository's previous core.hooksPath and removes
// Legion's hook directory. quiet suppresses output and tolerates "not installed".
func (e *Env) GitRollback(repo string, quiet bool) error {
	top, err := e.repoTop(repo)
	if err != nil {
		return err
	}
	chain, err := e.readChain(top)
	if err != nil {
		return err
	}
	if chain == nil {
		if quiet {
			return nil
		}
		return fmt.Errorf("legion git hooks are not installed in %s", slash(top))
	}
	if chain.PreviousLocal == nil {
		e.git(top, "config", "--local", "--unset-all", "core.hooksPath")
	} else if out, code, err := e.git(top, "config", "--local", "core.hooksPath", *chain.PreviousLocal); err != nil || code != 0 {
		return fmt.Errorf("git config failed: %s", strings.TrimSpace(out))
	}
	dir, err := e.hooksDir(top)
	if err != nil {
		return err
	}
	os.RemoveAll(dir)
	after, hasAfter := e.configValue(top, "--local", false)
	if hasAfter != (chain.PreviousLocal != nil) || hasAfter && after != *chain.PreviousLocal {
		return fmt.Errorf("core.hooksPath is %q after rollback, expected %q", after, derefOr(chain.PreviousLocal, "unset"))
	}
	if !quiet {
		effective, ok := e.gitOut(top, "config", "--get", "core.hooksPath")
		if !ok {
			effective = "unset"
		}
		e.println("core.hooksPath restored: %s", derefOr(chain.PreviousLocal, "unset"))
		e.println("effective core.hooksPath: %s", effective)
	}
	return nil
}

func derefOr(p *string, fallback string) string {
	if p == nil {
		return fallback
	}
	return *p
}

// RecordedGitRepos lists the repositories whose git hooks this installation
// wrote, newest first and without repeats, from the install history.
func (e Env) RecordedGitRepos() []string {
	st, err := e.LoadState()
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var repos []string
	for i := len(st.History) - 1; i >= 0; i-- {
		for _, a := range st.History[i].Actions {
			if a.Op != "git" || a.Repo == "" || seen[a.Repo] {
				continue
			}
			seen[a.Repo] = true
			repos = append(repos, a.Repo)
		}
	}
	return repos
}

// StaleGitHooks names the hooks of Legion's own in dir that still call the
// lg-guard and lg-decide programs of an earlier release directly. The hooks this
// release writes pick the program of whichever release is active; those do not,
// so once the release is one program they check nothing: they let the commit or
// the push go with a logged warning.
func StaleGitHooks(dir string) []string {
	var stale []string
	for _, hook := range GitHooksOwn {
		raw, err := os.ReadFile(filepath.Join(dir, hook))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(raw), "\n") {
			if strings.HasPrefix(line, "LG_GUARD=") || strings.HasPrefix(line, "LG_DECIDE=") {
				stale = append(stale, hook)
				break
			}
		}
	}
	return stale
}

// gitHookOwned reports whether text is a hook Legion wrote for hook and nobody
// has edited since. Owned means unedited, whatever the file looks like: a hook
// someone changed, even one that keeps Legion's marker and its structure, is
// theirs and is never overwritten. text is owned when
//   - its sha256 is the one recorded in written.json for hook, the exact text
//     Legion last wrote there;
//   - it is the text this release writes for hook, chained to one of previous;
//   - it is, byte for byte, a form an earlier release wrote (earlierReleaseWrote),
//     which has no record.
func (e Env) gitHookOwned(text, hook string, record map[string]string, previous ...string) bool {
	if text == "" {
		return false
	}
	if sum, ok := record[hook]; ok && sum == hookDigest(text) {
		return true
	}
	own := contains(GitHooksOwn, hook)
	for _, p := range previous {
		if own && text == e.GitShim(hook, p) || !own && text == PassthroughShim(hook, p) {
			return true
		}
	}
	return earlierReleaseWrote(text, hook)
}

// earlierReleaseWrote reports whether text is, byte for byte, what a release
// before this one (every tag from v1.0.1 to v1.0.8 shares the one generator)
// wrote for hook. Only the quoted values of LG_ROOT and LG_PREVIOUS differ from
// one install to the next, so they are read from text and the hook is generated
// again from them: any other difference, a changed line, an added line, a changed
// path to the programs, makes the text an edit.
func earlierReleaseWrote(text, hook string) bool {
	values := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		for _, key := range []string{"LG_ROOT=", "LG_PREVIOUS="} {
			if !strings.HasPrefix(line, key) {
				continue
			}
			if _, seen := values[key]; seen {
				continue
			}
			value, ok := shUnquote(line[len(key):])
			if !ok {
				return false
			}
			values[key] = value
		}
	}
	previous, ok := values["LG_PREVIOUS="]
	if !ok {
		return false
	}
	if !contains(GitHooksOwn, hook) {
		return text == PassthroughShim(hook, previous)
	}
	root, ok := values["LG_ROOT="]
	if !ok {
		return false
	}
	return text == earlierReleaseShim(root, hook, previous, "") || text == earlierReleaseShim(root, hook, previous, ".exe")
}

// earlierReleaseShim is the text of one of Legion's own hooks as the releases
// before the one-program layout wrote it (internal/install/githooks.go at
// v1.0.8), with root as the quoted install root and exe the suffix of its
// programs. It is kept only to recognise those hooks: nothing writes it.
func earlierReleaseShim(root, hook, previous, exe string) string {
	head := []string{
		"#!/bin/sh",
		"LG_ROOT=" + shQuote(root),
		"LG_VERIFY=" + shQuote(path.Join(root, "bin", "lg-verify"+exe)),
		"LG_DECIDE=" + shQuote(path.Join(root, "bin", "lg-decide"+exe)),
		"LG_PREVIOUS=" + shQuote(previous),
		"LG_HOOK=" + hook,
		`here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)`,
	}
	switch hook {
	case "post-commit":
		body := []string{
			`if [ -f "$LG_DECIDE" ]; then`,
			`  ( "$LG_DECIDE" commit --rev HEAD </dev/null >/dev/null 2>&1 & )`,
			"fi",
		}
		return strings.Join(concat(head, body, gitShimTail), "\n")
	case "pre-push":
		return strings.Join(concat(head, earlierPrePushLines()), "\n")
	}
	body := []string{
		`lg_unverified() { mkdir -p "$HOME/.legion" && printf '%s unverified git-hook %s: %s\n' "$(date +%s)" "$LG_HOOK" "$1" >> "$HOME/.legion/hook-errors.log"; }`,
		`if [ -f "$LG_VERIFY" ]; then`,
		`  "$LG_VERIFY" --status --for commit </dev/null`,
		"  code=$?",
		`  if [ "$code" -ne 0 ]; then exit "$code"; fi`,
		"else",
		"  lg_unverified no-lg-verify",
		"fi",
	}
	return strings.Join(concat(head, body, gitShimTail), "\n")
}

// earlierPrePushLines is the pre-push body of those releases: a push fails
// closed when lg-verify is missing.
func earlierPrePushLines() []string {
	return []string{
		"lg_sentinel=__LEGION_PRE_PUSH_SENTINEL__",
		`lg_refs=$(cat; printf '%s' "$lg_sentinel")`,
		"lg_refs=${lg_refs%$lg_sentinel}",
		"lg_backup=0",
		"lg_backup_only() {",
		"  lg_seen=0",
		`  while IFS= read -r lg_line || [ -n "$lg_line" ]; do`,
		`    case "$lg_line" in *"$(printf '\r')") lg_line=${lg_line%"$(printf '\r')"};; esac`,
		"    IFS=' \t'",
		`    set -- $lg_line`,
		`    if [ "$#" -ne 4 ]; then return 1; fi`,
		`    case "$3" in refs/heads/backup/?*) ;; *) return 1;; esac`,
		"    lg_seen=1",
		"  done",
		`  [ "$lg_seen" -eq 1 ]`,
		"}",
		"set -f",
		`if [ -n "$lg_refs" ] && printf '%s' "$lg_refs" | lg_backup_only; then`,
		"  lg_backup=1",
		"fi",
		"lg_refuse() {",
		`  mkdir -p "$HOME/.legion" && printf '%s refused git-hook %s: %s\n' "$(date +%s)" "$LG_HOOK" "$1" >> "$HOME/.legion/hook-errors.log"`,
		`  printf 'legion pre-push: refused: %s.\n' "$2" >&2`,
		`  printf '  rule: Legion checks a push before it leaves this machine; when the check cannot run, the push does not go (B02).\n' >&2`,
		`  printf '  remedy: %s\n' "$3" >&2`,
		`  printf '  a push whose every ref is under refs/heads/backup/ still goes: it only preserves source.\n' >&2`,
		"  exit 1",
		"}",
		`if [ "$lg_backup" -ne 1 ]; then`,
		`  if [ ! -f "$LG_VERIFY" ]; then`,
		`    lg_refuse no-lg-verify "the Legion root $LG_ROOT has no bin/lg-verify" "reinstall Legion, then run lg-install git --repair in this repository"`,
		"  fi",
		`  "$LG_VERIFY" --status --for push </dev/null`,
		"  code=$?",
		`  if [ "$code" -ne 0 ]; then exit "$code"; fi`,
		"fi",
		`if [ -n "$LG_PREVIOUS" ] && [ "$LG_PREVIOUS" != "$here" ] && [ -x "$LG_PREVIOUS/$LG_HOOK" ]; then`,
		`  if [ -z "$lg_refs" ]; then exec "$LG_PREVIOUS/$LG_HOOK" "$@" </dev/null; fi`,
		`  printf '%s' "$lg_refs" | "$LG_PREVIOUS/$LG_HOOK" "$@"`,
		"  exit $?",
		"fi",
		"exit 0",
		"",
	}
}

// gitHookFile reads one hook in dir, Legion's hook directory: its text, whether
// it is there, and whether it is a regular file Legion wrote for hook and nobody
// edited since (gitHookOwned, with the digests recorded in dir).
func (e Env) gitHookFile(dir, hook string, previous ...string) (text string, exists, owned bool, err error) {
	file := filepath.Join(dir, hook)
	info, err := os.Lstat(file)
	if os.IsNotExist(err) {
		return "", false, false, nil
	}
	if err != nil {
		return "", true, false, err
	}
	if !info.Mode().IsRegular() {
		return "", true, false, nil
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return "", true, false, err
	}
	return string(raw), true, e.gitHookOwned(string(raw), hook, readHookRecord(dir), previous...), nil
}

// gitHookChains reports whether the hook runs previous after Legion's check.
func gitHookChains(text, previous string) bool {
	want := "LG_PREVIOUS=" + shQuote(previous)
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSuffix(line, "\r") == want {
			return true
		}
	}
	return false
}

// The outcomes of refreshing one repository's hooks.
const (
	GitRefreshed        = "refreshed"
	GitSkippedNotOwned  = "skipped-not-owned"
	GitFailed           = "failed"
	GitSkippedMissing   = "skipped-missing"
	GitSkippedNoInstall = "skipped-not-installed"
)

// GitHookResult is what the refresh did in one recorded repository. Hooks names
// the hook files the status is about: the ones written for refreshed, the ones
// left alone for skipped-not-owned.
type GitHookResult struct {
	Repo   string   `json:"repo"`
	Status string   `json:"status"`
	Hooks  []string `json:"hooks,omitempty"`
	Detail string   `json:"detail,omitempty"`
	Repair string   `json:"repair,omitempty"`
}

// Degraded reports whether the result leaves a repository whose hooks are not
// the ones this release writes, which a person has to look at. A repository
// that no longer exists, or whose hooks were rolled back, has nothing to fix.
func (r GitHookResult) Degraded() bool {
	return r.Status == GitFailed || r.Status == GitSkippedNotOwned
}

// RefreshGitRepos rewrites Legion's own hooks of every recorded repository that
// still has them installed, so that they pick the program of the release that is
// active. It changes no git configuration and adds nothing to the history: the
// hooks are generated files, and the chain of the repository's own hooks is
// kept exactly as chain.json holds it. A hook file that Legion did not write is
// left as it is. Every recorded repository has a result; none is passed over
// without one.
func (e *Env) RefreshGitRepos() []GitHookResult {
	results := []GitHookResult{}
	for _, repo := range e.RecordedGitRepos() {
		results = append(results, e.refreshGitRepo(repo))
	}
	return results
}

func (e *Env) refreshGitRepo(repo string) GitHookResult {
	res := GitHookResult{Repo: repo}
	fail := func(format string, args ...any) GitHookResult {
		res.Status = GitFailed
		res.Detail = fmt.Sprintf(format, args...)
		res.Repair = "legion install git --repair --repo " + shQuote(repo)
		return res
	}
	if _, err := os.Stat(filepath.FromSlash(repo)); err != nil {
		res.Status = GitSkippedMissing
		res.Detail = "the repository is not at this path any more"
		return res
	}
	top, err := e.repoTop(filepath.FromSlash(repo))
	if err != nil {
		return fail("%v", err)
	}
	chain, err := e.readChain(top)
	if err != nil {
		return fail("%v", err)
	}
	dir, err := e.hooksDir(top)
	if err != nil {
		return fail("%v", err)
	}
	if chain == nil {
		res.Status = GitSkippedNoInstall
		res.Detail = "Legion's git hooks are not installed here (no chain.json)"
		return res
	}
	var write, foreign []string
	for _, hook := range GitHooksOwn {
		text, exists, owned, err := e.gitHookFile(dir, hook, chain.PreviousEffective)
		switch {
		case err != nil:
			return fail("%s: %v", slash(filepath.Join(dir, hook)), err)
		case exists && !owned:
			foreign = append(foreign, hook)
		case exists && !gitHookChains(text, chain.PreviousEffective):
			// Its chain is not the one chain.json records. Rewriting it would
			// change what runs after Legion's check, so it is left as it is.
			foreign = append(foreign, hook)
		default:
			write = append(write, hook)
		}
	}
	written := readHookRecord(dir)
	for _, hook := range write {
		file := filepath.Join(dir, hook)
		text := e.GitShim(hook, chain.PreviousEffective)
		if err := writeAtomic(file, []byte(text), 0o755); err != nil {
			return fail("%s: %v", slash(file), err)
		}
		if err := os.Chmod(file, 0o755); err != nil {
			return fail("%s: %v", slash(file), err)
		}
		written[hook] = hookDigest(text)
	}
	if len(write) > 0 {
		record, err := encodeHookRecord(written)
		if err == nil {
			err = writeAtomic(filepath.Join(dir, HookRecordFile), record, 0o644)
		}
		if err != nil {
			return fail("%s: %v", slash(filepath.Join(dir, HookRecordFile)), err)
		}
	}
	res.Hooks = write
	if len(foreign) > 0 {
		res.Status = GitSkippedNotOwned
		res.Hooks = foreign
		res.Detail = fmt.Sprintf("%s in %s is not a hook Legion wrote, was edited since, or chains somewhere else than chain.json; it was left as it is, so Legion's check is not in force in that hook", strings.Join(foreign, ", "), slash(dir))
		if len(write) > 0 {
			res.Detail += "; rewritten: " + strings.Join(write, ", ")
		}
		res.Repair = "move that file aside, then run legion install git --repair --repo " + shQuote(repo)
		return res
	}
	res.Status = GitRefreshed
	if now, ok := e.configValue(top, "--local", true); !ok || e.absHooksPath(top, now) != slash(dir) {
		res.Detail = "core.hooksPath no longer points at Legion's hooks, so git does not run them; legion install git --repair restores it"
	}
	return res
}

// RefreshGitHooks is `legion install refresh-git`: it refreshes the hooks of
// every recorded repository, prints one line for each, and returns 1 when any
// repository is left degraded. With asJSON the report is one JSON document on
// stdout, which the updater reads.
func (e *Env) RefreshGitHooks(asJSON bool) int {
	results := e.RefreshGitRepos()
	degraded := 0
	for _, r := range results {
		if r.Degraded() {
			degraded++
		}
	}
	if asJSON {
		raw, err := json.MarshalIndent(map[string]any{"kind": "legion-git-hooks-refresh", "repos": results, "degraded": degraded}, "", "  ")
		if err != nil {
			e.errorln("legion install: %v", err)
			return 1
		}
		e.println("%s", raw)
	} else {
		refreshed := 0
		for _, r := range results {
			if r.Status == GitRefreshed {
				refreshed++
			}
			line := r.Repo + ": " + r.Status
			if r.Detail != "" {
				line += ": " + r.Detail
			}
			if r.Degraded() {
				e.errorln("legion install: %s", line)
				e.errorln("  repair: %s", r.Repair)
			} else {
				e.println("%s", line)
			}
		}
		e.println("git hooks refreshed in %d of %d recorded repositories", refreshed, len(results))
	}
	if degraded > 0 {
		return 1
	}
	return 0
}

// InstalledGitRepos lists, as their top directories, the recorded repositories
// that still have Legion's git hooks installed: the repository exists and its
// hook directory holds a chain.json.
func (e *Env) InstalledGitRepos() []string {
	var tops []string
	for _, repo := range e.RecordedGitRepos() {
		top, err := e.repoTop(filepath.FromSlash(repo))
		if err != nil {
			continue
		}
		if chain, err := e.readChain(top); err == nil && chain != nil {
			tops = append(tops, top)
		}
	}
	return tops
}
