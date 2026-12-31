package legioncli

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/Orthic-Labs/legion/internal/arcane"
	"github.com/Orthic-Labs/legion/internal/deliverybench"
	"github.com/Orthic-Labs/legion/internal/dependencyprogram"
	"github.com/Orthic-Labs/legion/internal/skillprofile"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Orthic-Labs/legion/internal/apple"
	"github.com/Orthic-Labs/legion/internal/council"
	"github.com/Orthic-Labs/legion/internal/foundation"
	"github.com/Orthic-Labs/legion/internal/gatecompletion"
	"github.com/Orthic-Labs/legion/internal/hookcli"
	"github.com/Orthic-Labs/legion/internal/hooks"
	"github.com/Orthic-Labs/legion/internal/host"
	"github.com/Orthic-Labs/legion/internal/install"
	"github.com/Orthic-Labs/legion/internal/lgtask"
	"github.com/Orthic-Labs/legion/internal/lgtools"
	"github.com/Orthic-Labs/legion/internal/regression"
	"github.com/Orthic-Labs/legion/internal/research"
	"github.com/Orthic-Labs/legion/internal/route"
	"github.com/Orthic-Labs/legion/internal/skillevidence"
	"github.com/Orthic-Labs/legion/internal/state"
	"github.com/Orthic-Labs/legion/internal/triage"
	"github.com/Orthic-Labs/legion/internal/verifyskills"
	"github.com/Orthic-Labs/legion/internal/workorder"
	"modernc.org/sqlite"
)

// tool is one Legion program that runs as a `legion` subcommand. It gets the
// arguments after the subcommand name untouched, so it parses its own flags,
// including --json, and reads its own standard input.
type tool func(args []string, stdin io.Reader, out, errOut io.Writer) int

// task wraps a lgtask command, which reads its streams from an Env.
func task(run func(*lgtask.Env, []string) int) tool {
	return func(args []string, stdin io.Reader, out, errOut io.Writer) int {
		env := lgtask.DefaultEnv(&sqlite.Driver{})
		env.Stdin, env.Stdout, env.Stderr = stdin, out, errOut
		return run(env, args)
	}
}

// plain wraps a command that takes no standard input.
func plain(run func([]string, io.Writer, io.Writer) int) tool {
	return func(args []string, _ io.Reader, out, errOut io.Writer) int { return run(args, out, errOut) }
}

func runRegression(args []string, out, errOut io.Writer) int {
	return regression.RunCLI(args, out, errOut, func(path string) (func(), error) {
		lock, err := acquireLifecycleFileLock(path)
		if err != nil {
			return nil, err
		}
		return lock.release, nil
	})
}

// tools maps each subcommand to the program it replaced: `legion guard` is the
// old lg-guard, and so on. There is one executable; none of these is a file.
var tools = map[string]tool{
	"qualification":      plain(arcane.QualificationCLI),
	"delivery-history":   plain(arcane.RunHistoryCLI),
	"dependency-program": plain(dependencyprogram.RunCLI),
	"skill-profile":      plain(skillprofile.RunCLI),
	"gate-completion":    plain(gatecompletion.RunCLI),
	"delivery-bench":     plain(deliverybench.RunCLI),
	"delivery":           plain(arcane.RunCLI),
	"hook":               hookcli.Run,
	"guard":              task(lgtask.RunGuard),
	"task":               task(lgtask.RunTask),
	"verify":             verifyTool,
	"ctx":                task(lgtask.RunCtx),
	"decide":             task(lgtask.RunDecide),
	"doctor":             task(lgtask.RunDoctor),
	"stats":              task(lgtask.RunStats),
	"telemetry":          plain(runTelemetry),
	"trace":              plain(runTrace),
	"orders":             task(lgtask.RunOrders),
	"handoff":            task(lgtask.RunHandoff),
	"files":              plain(lgtools.RunFiles),
	"hunks":              plain(lgtools.RunHunks),
	"risk":               plain(lgtools.RunRisk),
	"conflicts":          plain(lgtools.RunConflicts),
	"hotspots":           plain(lgtools.RunHotspots),
	"brand-identity":     plain(lgtools.RunBrandIdentity),
	"ci":                 runCITool,
	"squeeze":            lgtools.RunSqueeze,
	"mobile-build":       lgtools.RunMobile,
	"route":              runRouteTool,
	"seo":                runSEOTool,
	"council":            runCouncilTool,
	"designer":           runDesignerTool,
	"foundation":         plain(foundation.Run),
	"regression":         plain(runRegression),
	"research":           plain(research.RunCLI),
	"apple":              plain(apple.RunCLI),
	"install":            plain(install.RunCLI),
	"host":               plain(host.RunCLI),
	"skill-evidence":     plain(skillevidence.Run),
	"triage":             plain(triage.RunCLI),
	"verify-skills":      plain(verifyskills.Run),
	"workorder":          plain(workorder.Run),
}

func toolNames() []string {
	names := make([]string, 0, len(tools))
	for name := range tools {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func runCITool(args []string, _ io.Reader, out, errOut io.Writer) int {
	return lgtools.RunCI(args, out, errOut, lgtools.CIDeps{})
}

func runCouncilTool(args []string, stdin io.Reader, out, errOut io.Writer) int {
	return council.Run(args, council.Deps{Stdin: stdin, Stdout: out, Stderr: errOut})
}

// runRouteTool is `legion route`: the router decision for one prompt, recorded
// in the project's state store when one opens.
func runRouteTool(args []string, stdin io.Reader, out, errOut io.Writer) int {
	ctx := context.Background()
	home, _ := os.UserHomeDir()
	var stores []*state.Store
	open := func(proj string) *state.Store {
		if home == "" || proj == "" {
			return nil
		}
		st, err := state.OpenRepo(ctx, &sqlite.Driver{}, home, proj)
		if err != nil {
			return nil
		}
		stores = append(stores, st)
		return st
	}
	deps := lgtools.RouteDeps{
		Classify: func(proj, prompt string) (route.Route, error) {
			var db *sql.DB
			if st := open(proj); st != nil {
				db = st.DB
			}
			return hooks.RouteForProject(ctx, db, home, proj, prompt)
		},
		Record: func(proj string, data map[string]any) bool {
			st := open(proj)
			return st != nil && st.AppendEvent(ctx, "route", data, "", "", "")
		},
	}
	code := lgtools.RunRouteWith(args, stdin, out, errOut, deps)
	for _, st := range stores {
		st.Close()
	}
	return code
}

// runSEOTool is `legion seo`. The install root of a release, or the Legion
// checkout, is the parent of the directory holding this program; the skill's
// UPSTREAM record is found under it in either layout, and the arguments go to
// the upstream SEO tool.
func runSEOTool(args []string, stdin io.Reader, out, errOut io.Writer) int {
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintf(errOut, "legion seo: %v\n", err)
		return 1
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	root := filepath.Dir(filepath.Dir(exe))
	return lgtools.RunSEO(root, args, stdin, out, errOut)
}

// runDesignerTool is `legion designer`: the designer tools (design gate, review,
// anti-pattern detector, live browser). The tree they run from is found beside
// this program, as runSEOTool finds its record.
func runDesignerTool(args []string, stdin io.Reader, out, errOut io.Writer) int {
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintf(errOut, "legion designer: %v\n", err)
		return 1
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return lgtools.RunDesigner(exe, args, stdin, out, errOut)
}

func toolUsage() string {
	return "       legion <tool> [args]   tools: " + strings.Join(toolNames(), ", ")
}
