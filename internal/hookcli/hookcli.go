// Package hookcli is `legion hook`, the one-shot host adapter for Claude Code,
// Codex, agy, Muse and CodeRight. It reads exactly one JSON request from stdin
// and writes one host decision.
package hookcli

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Orthic-Labs/legion/internal/hooks"
	"github.com/Orthic-Labs/legion/internal/state"
	"github.com/Orthic-Labs/legion/internal/telemetry"
	"modernc.org/sqlite"
)

const defaultTimeout = 20 * time.Second

// Run is `legion hook`; args are what follows the subcommand.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return run(args, stdin, stdout, stderr)
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 1 && args[0] == "identity" {
		raw, err := json.MarshalIndent(hooks.CurrentHookIdentity(), "", "  ")
		if err != nil {
			fmt.Fprintln(stderr, "legion hook: "+err.Error())
			return 1
		}
		fmt.Fprintln(stdout, string(raw))
		return 0
	}
	fs := flag.NewFlagSet("legion hook", flag.ContinueOnError)
	fs.SetOutput(stderr)
	timeout := fs.Duration("timeout", defaultTimeout, "maximum hook duration")
	home := fs.String("home", "", "state home (defaults to user home)")
	project := fs.String("project", "", "project root (defaults to current directory)")
	common := fs.String("common-dir", "", "optional shared repository state directory")
	if err := fs.Parse(args); err != nil || fs.NArg() != 2 {
		fmt.Fprintln(stderr, "usage: legion hook [--timeout duration] [--home path] [--project path] [--common-dir path] <claude|codex|agy|muse|coderight|grok> <event>\n       legion hook identity")
		return 2
	}
	if *timeout <= 0 {
		fmt.Fprintln(stderr, "timeout must be positive")
		return 2
	}
	if *home == "" {
		var err error
		*home, err = os.UserHomeDir()
		if err != nil {
			fmt.Fprintln(stderr, "cannot resolve home")
			return 1
		}
	}
	explicitProject := *project != ""
	if *project == "" {
		var err error
		*project, err = os.Getwd()
		if err != nil {
			fmt.Fprintln(stderr, "cannot resolve project")
			return 1
		}
	}
	*home = filepath.Clean(*home)
	*project = filepath.Clean(*project)
	if *common != "" {
		*common = filepath.Clean(*common)
	}

	started := time.Now()
	signals, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithDeadline(signals, started.Add(hooks.HostLimit(fs.Arg(0), fs.Arg(1), nil, *timeout)))
	defer cancel()
	// A host reports its own working directory (agy runs hooks in the plugin
	// directory), so the project comes from the payload unless --project says
	// otherwise. The payload is read once here and handed on unchanged.
	if hooks.EventInEnvironment(fs.Arg(0)) {
		stdin = nil
	}
	projectUnavailable := false
	if stdin != nil {
		raw, readErr := hooks.ReadHostInput(ctx, stdin)
		if readErr != nil {
			stdin = failedReader{readErr}
		} else {
			stdin = bytes.NewReader(raw)
			// The limit is the one of the call just read, still counted from the start.
			var cancel context.CancelFunc
			ctx, cancel = context.WithDeadline(signals, started.Add(hooks.HostLimit(fs.Arg(0), fs.Arg(1), raw, *timeout)))
			defer cancel()
			if cwd := hooks.PayloadCwd(fs.Arg(0), raw); !explicitProject && cwd != "" {
				native := filepath.FromSlash(cwd)
				if !filepath.IsAbs(native) {
					// The host named a directory that is not a path on this
					// machine (a Windows path on a POSIX host, or the reverse).
					// It is not a local repository, and no trusted mapping
					// resolves it, so there is no project: the process
					// directory is not a stand-in for it.
					projectUnavailable = true
				} else if info, statErr := os.Stat(native); statErr == nil && info.IsDir() {
					*project = filepath.Clean(native)
				}
			}
		}
	}
	if projectUnavailable {
		*project, *common = "", ""
	}
	// modernc's driver is pure Go and its zero-value driver has no optional
	// registrations; this keeps one process per request and no global state.
	if *common == "" && *project != "" {
		if raw, ok := state.RepoFact(ctx, *project, []string{"rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir"}); ok {
			paths := strings.Split(strings.TrimRight(raw, "\r\n"), "\n")
			if len(paths) == 2 && filepath.IsAbs(paths[0]) && filepath.IsAbs(paths[1]) {
				*project = filepath.Clean(strings.TrimSuffix(paths[0], "\r"))
				*common = filepath.Clean(paths[1])
			}
		}
	}
	deps := hooks.LiveDependencies()
	deps.Disabled = os.Getenv("LEGION_HOOK_OFF")
	deps.SessionPin = hooks.LiveSessionPin
	deps.Telemetry = telemetry.New(*home, started)
	return hooks.RunHost(ctx, fs.Args(), stdin, stdout, stderr, deps, &sqlite.Driver{}, *home, *project, *common)
}

// failedReader reports a payload read failure to RunHost unchanged.
type failedReader struct{ err error }

func (r failedReader) Read([]byte) (int, error) { return 0, r.err }
