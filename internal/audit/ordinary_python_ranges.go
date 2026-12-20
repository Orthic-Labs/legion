package audit

import (
	"errors"
	"slices"
	"strings"
)

const uvInstall = "brew install uv or pipx install uv"

// Exact pins go straight to pip-audit. For ordinary numeric ranges, resolve
// only wheel metadata in an empty directory. The project file, its options and
// its Python environment are never passed to the resolver.
func planPythonDependencies(in toolPlanInput) ([]ToolInvocation, []string) {
	jobs, gaps := planPipAudit(in)
	var pending []string
	for _, gap := range gaps {
		p, ok := strings.CutPrefix(gap, "python-exact-pins-required:")
		if !ok {
			pending = append(pending, gap)
			continue
		}
		raw, ok := in.text(p)
		requirements, valid := numericRequirements(raw)
		if !ok || !valid {
			pending = append(pending, gap)
			continue
		}
		jobs = append(jobs, ToolInvocation{
			Exe: "uv", Source: p, RuleName: "requirements.in", Rules: strings.Join(requirements, "\n") + "\n",
			Args:     []string{"--no-config", "pip", "compile", "--no-build", "--no-sources", "--no-python-downloads", "--no-cache", "--quiet", "--no-header", "--no-annotate", "--default-index", "https://pypi.org/simple", toolRulesFile},
			Expected: requirements, OKExits: []int{0},
		})
	}
	return jobs, pending
}

// Narrow subset of PEP 440. Direct references, extras, markers, includes,
// editable packages, index directives and environment expansion stay a GAP.
func numericRequirements(raw string) ([]string, bool) {
	var out []string
	used := map[string]bool{}
	for _, s := range strings.Split(raw, "\n") {
		s = strings.TrimSpace(s)
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		i := strings.IndexAny(s, "<>=!")
		if i <= 0 || len(s) > 512 || len(out) >= 1024 {
			return nil, false
		}
		name, ok := CanonicalPythonRequirementName(strings.TrimSpace(s[:i]))
		if !ok || used[name] {
			return nil, false
		}
		used[name] = true
		var clauses []string
		for _, clause := range strings.Split(s[i:], ",") {
			op, v := numericClause(clause)
			if op == "" || !ExactPythonRequirementVersion(v) {
				return nil, false
			}
			clauses = append(clauses, op+v)
		}
		out = append(out, name+strings.Join(clauses, ","))
	}
	slices.Sort(out)
	return out, len(out) > 0
}

func numericClause(clause string) (string, string) {
	clause = strings.TrimSpace(clause)
	for _, op := range []string{"==", "!=", ">=", "<=", ">", "<"} {
		if v, ok := strings.CutPrefix(clause, op); ok {
			return op, strings.TrimSpace(v)
		}
	}
	return "", ""
}

// Release components are decimal strings without leading zeros. Compare by
// length before comparing digits so arbitrarily long components cannot wrap.
func compareNumericRelease(a, b string) int {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < max(len(x), len(y)); i++ {
		p, q := "0", "0"
		if i < len(x) {
			p = x[i]
		}
		if i < len(y) {
			q = y[i]
		}
		if len(p) != len(q) {
			return len(p) - len(q)
		}
		if n := strings.Compare(p, q); n != 0 {
			return n
		}
	}
	return 0
}

func resolvedPythonAudit(in ToolReadInput) (ToolInvocation, error) {
	pins, err := ParsePythonRequirementPins(string(in.Stdout))
	if err != nil || len(pins) == 0 || len(in.Inv.Expected) == 0 || in.Inv.Source == "" {
		return ToolInvocation{}, errors.New("uv did not return a complete pinned dependency set")
	}
	for _, r := range in.Inv.Expected {
		i := strings.IndexAny(r, "<>=!")
		if i < 1 || pins[r[:i]] == "" {
			return ToolInvocation{}, errors.New("uv omitted a requested dependency")
		}
		for _, part := range strings.Split(r[i:], ",") {
			op, v := numericClause(part)
			n := compareNumericRelease(pins[r[:i]], v)
			if !ExactPythonRequirementVersion(v) || !(op == "==" && n == 0 || op == "!=" && n != 0 || op == "<" && n < 0 || op == ">" && n > 0 || op == "<=" && n <= 0 || op == ">=" && n >= 0) {
				return ToolInvocation{}, errors.New("uv resolution conflicts with the declared requirements")
			}
		}
	}
	pairs := make([]string, 0, len(pins))
	for name, v := range pins {
		pairs = append(pairs, name+"=="+v)
	}
	slices.Sort(pairs)
	return ToolInvocation{
		Exe: "pip-audit", Source: in.Inv.Source, Expected: pairs, Rules: strings.Join(pairs, "\n") + "\n", RuleName: "requirements.txt",
		Args: []string{"--requirement", toolRulesFile, "--no-deps", "--disable-pip", "--format", "json", "--progress-spinner", "off"}, OKExits: []int{0, 1},
	}, nil
}
