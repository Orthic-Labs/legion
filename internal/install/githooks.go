package install

import (
	"encoding/json"
	"fmt"
	"os"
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

func shQuote(text string) string { return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'" }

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

// gitShimHead is the preamble every Legion hook shares.
func (e Env) gitShimHead(hook, previous string) []string {
	return []string{
		"#!/bin/sh",
		"LG_ROOT=" + shQuote(slash(e.Root)),
		"LG_VERIFY=" + shQuote(slash(filepath.Join(e.Root, "bin", e.exeName("lg-verify")))),
		"LG_DECIDE=" + shQuote(slash(filepath.Join(e.Root, "bin", e.exeName("lg-decide")))),
		"LG_PREVIOUS=" + shQuote(previous),
		"LG_HOOK=" + hook,
		`here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)`,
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
// installed Go binaries lg-verify and lg-decide; no interpreter is involved.
func (e Env) GitShim(hook, previous string) string {
	head := e.gitShimHead(hook, previous)
	switch hook {
	case "post-commit":
		body := []string{
			`if [ -f "$LG_DECIDE" ]; then`,
			`  ( "$LG_DECIDE" commit --rev HEAD </dev/null >/dev/null 2>&1 & )`,
			"fi",
		}
		return strings.Join(concat(head, body, gitShimTail), "\n")
	case "pre-push":
		return strings.Join(concat(head, prePushLines()), "\n")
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

func concat(parts ...[]string) []string {
	var out []string
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// prePushLines is B02: a push fails closed. Without lg-verify the check cannot
// run, so the push is refused with the rule and the remedy. The one exception
// is a push whose every remote ref is under refs/heads/backup/: it only
// preserves source. Previous-hook chaining is static.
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
		return fmt.Errorf("legion git hooks are not installed in %s; run lg-install git first", slash(top))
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
	for _, hook := range GitHooksOwn {
		if err := txn.WriteFile(filepath.Join(legionDir, hook), []byte(e.GitShim(hook, previous)), 0o755); err != nil {
			return err
		}
	}
	for _, hook := range chained {
		if err := txn.WriteFile(filepath.Join(legionDir, hook), []byte(PassthroughShim(hook, previous)), 0o755); err != nil {
			return err
		}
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
