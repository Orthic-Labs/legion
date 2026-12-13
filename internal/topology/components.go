package topology

import (
	"regexp"
	"sort"
)

var uiFile = regexp.MustCompile("next[.]config|vite[.]config|react|views?|pages?|components?")

func component(kind string, targetIDs, evidence []string) M {
	t := append([]string{}, targetIDs...)
	sort.Strings(t)
	p := make([]string, len(evidence))
	for i, v := range evidence {
		p[i] = portablePath(v)
	}
	sort.Strings(p)
	id := "component:" + hexHash(compact([]any{kind, t, p}))[:20]
	return M{
		"id":                  id,
		"kind":                kind,
		"targetIds":           t,
		"rootPaths":           p,
		"evidencePaths":       p,
		"classificationBasis": "observed",
		"runtimeBoundary":     nil,
		"privilege":           nil,
		"identity":            nil,
		"dataClassIds":        []any{},
		"stackIds":            []any{},
		"external":            false,
		"trustBoundaries":     []any{},
	}
}

func extractComponents(portfolio, projection M) M {
	targets := arr(portfolio["targets"])
	targetIDs := make([]string, 0, len(targets))
	for _, v := range targets {
		if x := obj(v); x != nil {
			targetIDs = append(targetIDs, str(x["id"]))
		}
	}
	files := arr(projection["files"])
	candidates := []any{}
	for _, v := range arr(projection["buildOutputs"]) {
		x := obj(v)
		path := str(v)
		if x != nil {
			path = str(x["path"])
		}
		candidates = append(candidates, component("build-sign-release", targetIDs, []string{path}))
	}
	for _, v := range files {
		p := str(v)
		if uiFile.MatchString(p) {
			candidates = append(candidates, component("ui", targetIDs, []string{p}))
		}
	}
	value := M{
		"schemaVersion": 1,
		"kind":          "legion-component-graph",
		"components":    candidates,
		"relations":     []any{},
		"binding":       nil,
		"coverage": M{
			"expectedTargets":           len(targetIDs),
			"coveredTargets":            0,
			"expectedEntrypoints":       len(arr(projection["entrypoints"])),
			"expectedOutputs":           len(arr(projection["buildOutputs"])),
			"expectedStores":            len(arr(projection["dataStores"])),
			"expectedExternalSystems":   len(arr(projection["externalSystems"])),
			"expectedReleaseMechanisms": len(arr(projection["releaseMechanisms"])),
			"coveredStores":             0,
			"coveredExternalSystems":    0,
			"coveredReleaseMechanisms":  0,
			"unknownComponents":         []any{},
			"relationConfidence":        []any{},
		},
	}
	if len(candidates) > 0 {
		value["coverage"].(M)["coveredTargets"] = len(targetIDs)
	}
	value["digest"] = digest(value)
	return value
}

func buildStackGraph(portfolio, components, projection M) M {
	targetIDs := ids(portfolio["targets"])
	deps := obj(projection["dependencies"])
	stacks := []any{}
	names := dependencyNames(projection)
	for _, name := range names {
		version := deps[name]
		id := "stack:" + hexHash([]byte(name + "\x00dependency\x00"))[:20]
		stacks = append(stacks, M{
			"id":               id,
			"name":             name,
			"role":             "dependency",
			"evidencePaths":    []any{"projection:dependency:" + name},
			"category":         "dependency",
			"version":          M{"kind": "resolved", "value": version},
			"declaredVersion":  version,
			"resolvedVersion":  nil,
			"runtimeVersion":   nil,
			"known":            false,
			"targetIds":        targetIDs,
			"componentIds":     []any{},
			"knownLimitations": []any{},
			"tiers":            M{"inventory": 1, "parser": 0, "native": 0, "cross-file": 0, "measured-pack": 0, "runtime": 0, "remediation": 0},
		})
	}
	componentIDs := ids(components["components"])
	v := M{
		"schemaVersion": 1,
		"kind":          "legion-stack-graph",
		"stacks":        stacks,
		"targetIds":     targetIDs,
		"componentIds":  componentIDs,
		"coverage":      M{"expectedRecords": len(names), "knownRecords": 0, "unknownStacks": ids(stacks)},
		"binding":       nil,
	}
	v["digest"] = digest(v)
	return v
}

func discoverExternalSystems(components M) M {
	componentIDs := ids(components["components"])
	v := M{"schemaVersion": 1, "kind": "legion-external-system-inventory", "systems": []any{}, "componentIds": componentIDs, "binding": nil}
	v["digest"] = digest(v)
	return v
}
