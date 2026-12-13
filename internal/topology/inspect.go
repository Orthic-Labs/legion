package topology

import "fmt"

func ids(items any) []any {
	result := []any{}
	for _, v := range arr(items) {
		if id, ok := obj(v)["id"]; ok {
			result = append(result, id)
		}
	}
	return result
}

func references(items any) map[string][]any {
	result := map[string][]any{}
	for _, v := range arr(items) {
		row := obj(v)
		for _, id := range arr(row["targetIds"]) {
			key := str(id)
			result[key] = append(result[key], row["id"])
		}
	}
	return result
}

func linkTargets(portfolio, components, stacks M) {
	componentIDs := references(components["components"])
	stackIDs := references(stacks["stacks"])
	for _, target := range arr(portfolio["targets"]) {
		t := obj(target)
		id := str(t["id"])
		t["componentIds"] = append([]any{}, componentIDs[id]...)
		t["stackIds"] = append([]any{}, stackIDs[id]...)
		delete(t, "digest")
		t["digest"] = digest(t)
	}
	delete(portfolio, "digest")
	portfolio["digest"] = digest(portfolio)
}

func inspectProduct(projection M) M {
	portfolio := buildPortfolio(discoverTargets(projection))
	components := extractComponents(portfolio, projection)
	stacks := buildStackGraph(portfolio, components, projection)
	linkTargets(portfolio, components, stacks)
	external := discoverExternalSystems(components)
	contract := mergeReleaseContract()
	context := buildProductContext(projection, contract)
	journeys := buildJourneys(portfolio)
	baseline := compileBaseline()
	capabilities := evidenceCapabilities()
	impact := []any{}
	scenarios := compileScenarios()
	gaps := []any{}
	for _, field := range arr(contract["missingDeclarations"]) {
		gaps = append(gaps, M{"kind": "release-contract-missing", "field": field})
	}
	gaps = append(gaps, arr(context["gaps"])...)
	gaps = append(gaps, arr(journeys["gaps"])...)
	for _, id := range arr(nested(stacks, "coverage", "unknownStacks")) {
		gaps = append(gaps, M{"kind": "unknown-stack", "id": id})
	}
	skeleton := M{
		"targetIds": ids(portfolio["targets"]), "componentIds": ids(components["components"]),
		"stackIds": ids(stacks["stacks"]), "externalSystemIds": ids(external["systems"]),
		"controlIds": ids(baseline["controls"]), "scenarioIds": ids(scenarios["scenarios"]), "gaps": gaps,
	}
	return M{
		"schemaVersion": 1, "kind": "legion-product-inspection",
		"portfolio": portfolio, "components": components, "stacks": stacks,
		"externalSystems": external, "releaseContract": contract, "productContext": context,
		"journeys": journeys, "baseline": baseline, "capabilities": capabilities,
		"claimImpact": impact, "scenarios": scenarios, "reportSkeleton": skeleton,
	}
}

func incompleteReason(a M) any {
	portfolio := obj(a["portfolio"])
	targets := arr(portfolio["targets"])
	coverage := obj(nested(a, "components", "coverage"))
	expected, _ := coverage["expectedTargets"].(int)
	covered, _ := coverage["coveredTargets"].(int)
	switch {
	case len(targets) == 0:
		return "target-denominator-zero"
	case len(arr(nested(portfolio, "coverage", "unknownDeliverables"))) > 0:
		return "unaccounted-deliverable"
	case len(arr(coverage["unknownComponents"])) > 0:
		return "unknown-material-component"
	case expected > covered:
		return "target-component-coverage-gap"
	case len(arr(nested(a, "stacks", "coverage", "unknownStacks"))) > 0:
		return "unknown-stack"
	}
	for _, sys := range arr(nested(a, "externalSystems", "systems")) {
		if obj(sys)["status"] == "unknown" {
			return "external-system-evidence-gap"
		}
	}
	switch {
	case len(arr(nested(a, "journeys", "gaps"))) > 0:
		return "journey-coverage-gap"
	case len(arr(nested(a, "productContext", "gaps"))) > 0:
		return "product-context-gap"
	case len(arr(a["claimImpact"])) > 0:
		return "capability-evidence-gap"
	}
	for _, scenario := range arr(nested(a, "scenarios", "omitted")) {
		if obj(scenario)["mandatory"] == true {
			return "mandatory-scenario-gap"
		}
	}
	if len(arr(portfolio["conflicts"])) > 0 {
		return "target-conflict"
	}
	for _, v := range targets {
		if len(arr(obj(v)["conflicts"])) > 0 {
			return "target-conflict"
		}
	}
	return nil
}

func Inspect(root, view string) (M, error) {
	projection, err := project(root)
	if err != nil {
		return nil, err
	}
	artifact := inspectProduct(projection)
	switch view {
	case "inspect":
		reason := incompleteReason(artifact)
		status := "pass"
		if reason != nil {
			status = "unproven"
		}
		return M{"complete": reason == nil, "status": status, "artifact": artifact, "detail": reason}, nil
	case "targets", "components", "stacks":
		if view == "targets" {
			view = "portfolio"
		}
		return M{"artifact": artifact[view], "selectionTrace": nested(artifact, view, "coverage")}, nil
	case "controls":
		return M{"artifact": artifact["baseline"]}, nil
	default:
		return nil, fmt.Errorf("unknown topology view %q", view)
	}
}
