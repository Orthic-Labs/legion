package audit

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"
)

// A metadata-only package (for example a skill catalogue with just a name and
// version) owns no dependency graph. An unreadable manifest stays in scope.
func (in toolPlanInput) dependencyDirs() []string {
	var dirs []string
	for _, dir := range in.dirsHolding("package.json") {
		raw, ok := in.text(path.Join(dir, "package.json"))
		var pkg map[string]json.RawMessage
		skip := ok && json.Unmarshal([]byte(raw), &pkg) == nil && pkg != nil && !in.Has[path.Join(dir, "pnpm-lock.yaml")] && !in.Has[path.Join(dir, "package-lock.json")] && !in.Has[path.Join(dir, "yarn.lock")]
		for _, k := range []string{"dependencies", "devDependencies", "peerDependencies", "optionalDependencies", "bundledDependencies", "bundleDependencies", "workspaces"} {
			if x, present := pkg[k]; present {
				var entries map[string]json.RawMessage
				if json.Unmarshal(x, &entries) != nil || entries == nil || len(entries) > 0 {
					skip = false
				}
			}
		}
		if !skip {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

// Run each TypeScript project with its own compiler settings. Listing the
// compiler inputs lets the reader distinguish exclusion from a clean result.
func planTypescript(in toolPlanInput) ([]ToolInvocation, []string) {
	owners := map[string][]string{}
	var orphan []string
	for _, p := range in.withExt(".ts", ".tsx", ".mts", ".cts") {
		dir := path.Dir(p)
		for {
			if in.Has[path.Join(dir, "tsconfig.json")] {
				if dir == "." {
					dir = ""
				}
				owners[dir] = append(owners[dir], p)
				break
			}
			if dir == "." {
				orphan = append(orphan, p)
				break
			}
			dir = path.Dir(dir)
		}
	}
	var dirs []string
	for d := range owners {
		dirs = append(dirs, d)
	}
	slices.Sort(dirs)
	dirs, gaps := capDirs(dirs)
	var invs []ToolInvocation
	for _, d := range dirs {
		args := []string{"--noEmit", "--pretty", "false", "--listFiles", "--incremental", "--tsBuildInfoFile", toolOutDir + "/check.tsbuildinfo", "-p", "."}
		invs = append(invs, ToolInvocation{Dir: d, Args: args, Expected: owners[d], OKExits: []int{0, 1, 2}})
	}
	if len(orphan) > 0 {
		args := []string{"--noEmit", "--pretty", "false", "--skipLibCheck", "--strict", "--jsx", "react-jsx"}
		more, missing := withFiles(args, orphan, 0, 1, 2)
		invs = append(invs, more...)
		gaps = append(gaps, missing...)
	}
	return invs, gaps
}

func typescriptCoverage(in ToolReadInput, findings []ToolFinding) ([]ToolFinding, []string) {
	if len(in.Inv.Expected) == 0 {
		return findings, nil
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(string(in.Stdout), "\n") {
		p := strings.TrimSpace(line)
		if p != "" && !strings.Contains(p, "node_modules") && !strings.Contains(p, "error TS") {
			seen[in.relative(p)] = true
		}
	}
	var gaps []string
	missing := 0
	for _, p := range in.Inv.Expected {
		if !seen[p] {
			missing++
		}
	}
	if missing != 0 {
		gaps = append(gaps, fmt.Sprintf("tsc-unexamined-files:%d/%d:%s", missing, len(in.Inv.Expected), in.Inv.Dir))
	}
	for _, f := range findings {
		if slices.Contains([]string{"TS2307", "TS2688", "TS2792", "TS2875", "TS7016"}, f.Title) {
			gaps = append(gaps, "tsc-dependencies-unresolved:"+in.Inv.Dir)
			break
		}
	}
	return findings, gaps
}
