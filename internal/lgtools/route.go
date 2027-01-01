package lgtools

import (
	"fmt"
	"io"
	"strings"

	"github.com/Orthic-Labs/legion/internal/repoctx"
	"github.com/Orthic-Labs/legion/internal/route"
)

const routeUsage = "legion route [--line] [--no-record] [--cwd DIR] [PROMPT ...]  (reads the prompt from stdin when none is given)"

// routeObject is the JSON form of a route, with keys in classify's order.
func routeObject(r route.Route) repoctx.Object {
	var role any
	if r.Role != "" {
		role = r.Role
	}
	out := repoctx.Object{
		{Key: "role", Value: role},
		{Key: "intent", Value: r.Intent},
		{Key: "risk", Value: r.Risk},
		{Key: "conditions", Value: repoctx.Object{
			{Key: "domain", Value: r.Conditions.Domain},
			{Key: "critical_path", Value: r.Conditions.CriticalPath},
			{Key: "failure", Value: r.Conditions.Failure},
		}},
		{Key: "why", Value: r.Why},
		{Key: "tier_used", Value: r.TierUsed},
		{Key: "abstained", Value: r.Abstained},
	}
	if method := route.MethodHint(r); method != "" {
		out = append(out, repoctx.Field{Key: "skill", Value: method})
	}
	return out
}

// RunRoute is bin/lg-route: route one prompt and print it as JSON or one line.
// The host facts (active task, recorded failures) and the repository
// configuration are not read by this port yet, and the route event is not
// written; the route itself is the tier-0 classification.
// RouteDeps are what lg-route reads and writes outside the prompt: Classify
// routes the prompt for a project, and Record appends the route event to the
// project's repository store and reports whether it was written.
type RouteDeps struct {
	Classify func(proj, prompt string) (route.Route, error)
	Record   func(proj string, data map[string]any) bool
}

// RunRoute is lg-route without a project store: default configuration, no facts, no record.
func RunRoute(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return RunRouteWith(args, stdin, stdout, stderr, RouteDeps{})
}

// RunRouteWith is lg-route; the route event is recorded unless --no-record is given.
func RunRouteWith(args []string, stdin io.Reader, stdout, stderr io.Writer, deps RouteDeps) int {
	line, record := false, true
	cwd := ""
	var words []string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; a {
		case "-h", "--help", "help":
			fmt.Fprintln(stdout, routeUsage)
			return 0
		case "--line":
			line = true
		case "--no-record":
			record = false
		case "--cwd":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "--cwd takes a directory")
				return 2
			}
			i++
			cwd = args[i]
		default:
			words = append(words, a)
		}
	}
	var prompt string
	if len(words) > 0 {
		prompt = strings.Join(words, " ")
	} else {
		raw, err := io.ReadAll(stdin)
		if err != nil {
			return fail(stderr, "lg-route", err.Error())
		}
		prompt = repoctx.NormalizeText(string(raw))
	}
	if strings.TrimSpace(prompt) == "" {
		fmt.Fprintln(stderr, routeUsage)
		return 2
	}
	var proj string
	if cwd == "" {
		proj, _ = repoctx.ProjectRoot()
	} else {
		proj = repoctx.ProjectRootFor(cwd)
	}
	classify := deps.Classify
	if classify == nil {
		classify = func(_, prompt string) (route.Route, error) {
			rules, err := route.DefaultRules()
			if err != nil {
				return route.Route{}, err
			}
			return route.Classify(prompt, route.Config{}, rules, route.Facts{})
		}
	}
	r, err := classify(proj, prompt)
	if err != nil {
		return fail(stderr, "lg-route", err.Error())
	}
	if record {
		data := map[string]any{"role": routeRole(r.Role), "intent": r.Intent, "risk": r.Risk,
			"conditions": map[string]any{"domain": r.Conditions.Domain, "critical_path": r.Conditions.CriticalPath, "failure": r.Conditions.Failure},
			"why":        r.Why, "tier_used": r.TierUsed, "abstained": r.Abstained}
		if method := route.MethodHint(r); method != "" {
			data["skill"] = method
		}
		if deps.Record == nil || !deps.Record(proj, data) {
			fmt.Fprintln(stderr, "route event not recorded")
		}
	}
	if line {
		fmt.Fprintln(stdout, route.RouteLine(r))
		return 0
	}
	fmt.Fprintln(stdout, dumpValue(routeObject(r), 0))
	return 0
}

func routeRole(role string) any {
	if role == "" {
		return nil
	}
	return role
}
