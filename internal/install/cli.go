package install

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Orthic-Labs/legion/internal/host"

	plugininstall "github.com/bogusyogi/rightkit/plugin-install"
)

// supersededCommands are `legion install` commands whose work moved to `legion
// setup`, which registers every harness from one descriptor list, or to the
// installer itself.
var supersededCommands = map[string]string{
	"codex":   "legion setup install --client codex",
	"agy":     "legion setup install --client antigravity",
	"muse":    "legion setup install --client muse",
	"claude":  "legion setup install --client claude-code",
	"library": "the skill library ships inside the installed payload (share/legion/assets/skills); there is nothing to install separately",
	"app":     "run the Legion installer; it activates the release and registers every harness",
}

const usageText = `usage: legion install <command>

  doctor                          check the install, change nothing
  refresh-hosts                   register or refresh every harness (legion setup refresh --confirm)
  refresh-git [--json]            rewrite Legion's git hooks in every repository they were installed in, one result each
  path [--dir D] [--style sh|cmd] [--dry-run]
                                  write the launcher for legion, and remove the lg-* launchers an earlier release wrote
  git [--repo D] [--repair] [--rollback] [--dry-run]
                                  chain Legion's git hooks in front of the repository's own
  uninstall <git|path|codex|agy|muse|claude> [--repo D] [--dir D] [--style S] [--dry-run]
  rollback [--list] [--id ID]     reverse a recorded install`

func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet("legion install "+name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

// Main runs one `legion install` invocation and returns its exit code.
func Main(args []string, env *Env) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		env.println("%s", usageText)
		return 0
	}
	cmd, rest := args[0], args[1:]
	if hint, ok := supersededCommands[cmd]; ok {
		env.errorln("legion install %s is superseded: %s", cmd, hint)
		return 2
	}
	switch cmd {
	case "doctor":
		return env.Doctor()
	case "refresh-hosts":
		return env.refreshHosts()
	case "refresh-git":
		fs := newFlagSet(cmd)
		asJSON := fs.Bool("json", false, "print the per-repository results as JSON")
		if err := fs.Parse(rest); err != nil || fs.NArg() != 0 {
			env.errorln("usage: legion install refresh-git [--json]")
			return 2
		}
		return env.RefreshGitHooks(*asJSON)
	case "path":
		fs := newFlagSet(cmd)
		dir := fs.String("dir", "", "launcher directory")
		style := fs.String("style", "", "sh or cmd")
		dry := fs.Bool("dry-run", false, "show what would change")
		if err := fs.Parse(rest); err != nil || fs.NArg() != 0 {
			env.errorln("usage: legion install path [--dir D] [--style sh|cmd] [--dry-run]")
			return 2
		}
		return env.report(env.PathInstall(*dir, *style, *dry))
	case "git", "git-hooks":
		fs := newFlagSet(cmd)
		repo := fs.String("repo", "", "repository")
		repair := fs.Bool("repair", false, "rewrite an existing install")
		rollback := fs.Bool("rollback", false, "restore the previous hooks")
		dry := fs.Bool("dry-run", false, "show what would change")
		if err := fs.Parse(rest); err != nil || fs.NArg() != 0 {
			env.errorln("usage: legion install git [--repo D] [--repair] [--rollback] [--dry-run]")
			return 2
		}
		return env.report(env.gitCommand(*repo, *repair, *rollback, *dry))
	case "uninstall":
		return env.uninstall(rest)
	case "rollback":
		fs := newFlagSet(cmd)
		list := fs.Bool("list", false, "list recorded installs")
		id := fs.String("id", "", "install id")
		if err := fs.Parse(rest); err != nil || fs.NArg() != 0 {
			env.errorln("usage: legion install rollback [--list] [--id ID]")
			return 2
		}
		return env.Rollback(*list, *id)
	}
	env.errorln("legion install: unknown command %q", cmd)
	env.errorln("%s", usageText)
	return 2
}

func (e *Env) report(err error) int {
	if err != nil {
		e.errorln("legion install: %v", err)
		return 1
	}
	return 0
}

func (e *Env) gitCommand(repo string, repair, rollback, dry bool) error {
	start := repo
	if start == "" {
		start = e.Cwd
	} else if abs, err := filepath.Abs(start); err == nil {
		start = abs
	}
	top, err := e.repoTop(start)
	if err != nil {
		return err
	}
	if rollback {
		return e.GitRollback(top, false)
	}
	txn := e.NewTxn("git", slash(top), dry)
	if err := e.GitInstall(top, repair, dry, txn); err != nil {
		return err
	}
	return txn.Commit()
}

func (e *Env) uninstall(args []string) int {
	if len(args) == 0 {
		e.errorln("usage: legion install uninstall <git|path|codex|agy|muse|claude> [--repo D] [--dir D] [--style S] [--dry-run]")
		return 2
	}
	target, rest := args[0], args[1:]
	fs := newFlagSet("uninstall " + target)
	repo := fs.String("repo", "", "repository")
	dir := fs.String("dir", "", "launcher directory")
	fs.String("style", "", "sh or cmd (accepted for compatibility)")
	fs.String("project", "", "accepted for compatibility")
	dry := fs.Bool("dry-run", false, "show what would change")
	if err := fs.Parse(rest); err != nil || fs.NArg() != 0 {
		e.errorln("usage: legion install uninstall %s [--repo D] [--dir D] [--dry-run]", target)
		return 2
	}
	switch target {
	case "git":
		start := *repo
		if start == "" {
			start = e.Cwd
		}
		return e.report(e.GitRollback(start, false))
	case "path":
		return e.report(e.PathUninstall(*dir, *dry))
	case "codex", "agy", "muse", "claude":
		if e.HostEnv == nil {
			e.errorln("legion install: host registration is not available here")
			return 1
		}
		return e.hostOperation(plugininstall.OpUninstall, target, !*dry)
	}
	e.errorln("legion install: cannot uninstall %q", target)
	return 2
}

func (e *Env) refreshHosts() int {
	if e.HostEnv == nil {
		e.errorln("legion install: host registration is not available here")
		return 1
	}
	return e.hostOperation(plugininstall.OpRefresh, "", true)
}

func (e *Env) hostOperation(op, client string, confirm bool) int {
	opts := plugininstall.HostOperationOptions{Confirm: confirm}
	if client != "" {
		opts.Only = []string{client}
	}
	result, err := plugininstall.RunHostOperation(host.DefaultHosts(), e.HostEnv(), op, opts)
	if err != nil {
		e.errorln("legion install: %v", err)
		return 1
	}
	for _, s := range result.Steps {
		switch {
		case len(s.Argv) > 0:
			e.println("%-9s %s: %v", s.Status, s.Host, s.Argv)
		case s.Kind == "edit":
			e.println("%-9s %s: %s %s", s.Status, s.Host, s.File, s.Detail)
		default:
			e.println("%-9s %s: %s", s.Status, s.Host, s.Detail)
		}
	}
	e.println("%s", fmt.Sprintf("hosts: %s", result.Status))
	if result.Status == "failed" {
		return 1
	}
	return 0
}

// RunCLI is `legion install`; args are what follows the subcommand. The
// installed payload root is the parent of the bin directory holding the running
// program, and empty when the program does not run from an installed release.
func RunCLI(args []string, stdout, stderr io.Writer) int {
	root := ""
	if exe, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		if dir := filepath.Dir(exe); filepath.Base(dir) == "bin" {
			root = filepath.Dir(dir)
		}
	}
	env, err := NewEnv(root, stdout, stderr)
	if err != nil {
		fmt.Fprintln(stderr, "legion install: "+err.Error())
		return 1
	}
	return Main(args, &env)
}
