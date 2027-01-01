package productstatus

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"

	"github.com/Orthic-Labs/legion/internal/env"
)

type object = map[string]any

func commandPresent(command string, environment *env.Env) bool {
	_, ok := commandPath(command, environment)
	return ok
}

func installedBlueprintPath(environment *env.Env) (string, bool) {
	var base string
	switch runtime.GOOS {
	case "windows":
		base, _ = environment.Value("LOCALAPPDATA")
	case "darwin":
		base, _ = environment.ExistingInHome(filepath.Join("Library", "Application Support"))
	default:
		base, _ = environment.Value("XDG_DATA_HOME")
		if base == "" {
			base, _ = environment.ExistingInHome(filepath.Join(".local", "share"))
		}
	}
	if !filepath.IsAbs(base) {
		return "", false
	}
	name := "blueprint"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(base, "Orthic Labs", "Blueprint", "current", "bin", name)
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm()&0111 == 0) {
		return "", false
	}
	return path, true
}

// commandPath finds the file a shell would run for command, by PATH in the
// captured environment, or the file itself when command is a path.
func commandPath(command string, environment *env.Env) (string, bool) {
	executable := func(path string) bool {
		st, err := os.Stat(path)
		return err == nil && st.Mode().IsRegular() && (runtime.GOOS == "windows" || st.Mode().Perm()&0111 != 0)
	}
	if command == "" {
		return "", false
	}
	if filepath.IsAbs(command) || filepath.Base(command) != command {
		return command, executable(command)
	}
	path, ok := environment.Path()
	if !ok {
		return "", false
	}
	suffixes := []string{""}
	if runtime.GOOS == "windows" {
		suffixes = []string{".exe", ".cmd", ".bat", ""}
	}
	for _, dir := range filepath.SplitList(path) {
		for _, suffix := range suffixes {
			if candidate := filepath.Join(dir, command+suffix); executable(candidate) {
				return candidate, true
			}
		}
	}
	return "", false
}

func probeAvailability(raw any, environment *env.Env) string {
	probe, _ := raw.(object)
	var available bool
	switch probe["kind"] {
	case "env":
		name, ok := probe["env"].(string)
		if !ok {
			return "unknown"
		}
		available = environment.Flag(name)
	case "command":
		command, ok := probe["command"].(string)
		if !ok {
			return "unknown"
		}
		available = commandPresent(command, environment)
	case "command-version":
		command, ok := probe["command"].(string)
		minimum, okMin := probe["min"].(string)
		if !ok || !okMin {
			return "unknown"
		}
		available = commandVersionAtLeast(command, minimum, environment)
	case "command-companion":
		command, ok := probe["command"].(string)
		companion, okCompanion := probe["companion"].(string)
		if !ok || !okCompanion {
			return "unknown"
		}
		available = commandCompanionPresent(command, companion, environment)
	case "command-any":
		options, _ := probe["commands"].([]any)
		found := false
		for _, option := range options {
			if cmd, ok := option.(string); ok {
				found = true
				if commandPresent(cmd, environment) {
					return "available"
				}
			}
		}
		if !found {
			return "unknown"
		}
	case "installed-cli":
		product, ok := probe["product"].(string)
		if !ok || product != "blueprint" {
			return "unknown"
		}
		_, available = installedBlueprintPath(environment)
		// This probe never launches an unverified file. Only the host can
		// establish the signed release identity and query the CLI version.
		if available {
			return "unknown"
		}
	case "path":
		path, ok := probe["path"].(string)
		if !ok {
			return "unknown"
		}
		_, err := os.Stat(path)
		available = err == nil
	default:
		return "unknown"
	}
	if available {
		return "available"
	}
	return "unavailable"
}

func requirementStatus(detail object, environment *env.Env) object {
	status := probeAvailability(detail["probe"], environment)
	var available any
	if status != "unknown" {
		available = status == "available"
	}
	degradation, _ := detail["degradation"].(string)
	remedy, _ := detail["remedy"].(string)
	return object{"id": detail["id"], "availability": status, "available": available,
		"degradation": degradation, "remedy": remedy, "probe": detail["probe"]}
}

func aggregate(reqs []object) string {
	result := "available"
	for _, req := range reqs {
		switch req["availability"] {
		case "unavailable":
			return "unavailable"
		case "unknown":
			result = "unknown"
		}
	}
	return result
}

func capabilityReport(entries []object, environment *env.Env) object {
	unique := map[string]object{}
	capabilities := make([]object, 0, len(entries))
	degradedCount := 0
	for _, entry := range entries {
		requirements := []object{}
		scoped := []object{}
		for _, k := range []string{"hostRequirementDetails", "scopedRequirementDetails"} {
			details, _ := entry[k].([]any)
			for _, value := range details {
				detail, _ := value.(object)
				status := requirementStatus(detail, environment)
				if k == "scopedRequirementDetails" {
					status["scope"] = detail["scope"]
					scopeKind, _ := detail["scopeKind"].(string)
					status["scopeKind"] = scopeKind
					scoped = append(scoped, status)
				} else {
					requirements = append(requirements, status)
					id, _ := status["id"].(string)
					if _, ok := unique[id]; !ok {
						unique[id] = status
					}
				}
			}
		}
		availability := aggregate(requirements)
		degraded := availability != "available" || aggregate(scoped) != "available"
		if degraded {
			degradedCount++
		}
		capabilities = append(capabilities, object{
			"capabilityId": entry["canonicalId"], "availability": availability,
			"degraded": degraded, "requirements": requirements, "scopedRequirements": scoped,
		})
	}
	names := make([]string, 0, len(unique))
	for name := range unique {
		names = append(names, name)
	}
	sort.Strings(names)
	host := make([]object, 0, len(names))
	for _, name := range names {
		host = append(host, unique[name])
	}
	return object{
		"capabilityCount": len(capabilities), "availability": aggregate(host),
		"degradedCount": degradedCount, "hostRequirements": host, "capabilities": capabilities,
		"executionBoundary": object{
			"availabilityScope":      "catalog and declared host requirement probes",
			"invocationOperations":   []string{"capability-body-load", "arcane-policy-evaluation"},
			"receiptCompletionScope": "selected capability body loaded and supplied policy context allowed",
			"doesNotProve":           []string{"diagnosis", "capability-method-completion", "independent-sage-review", "later-host-effect-enforcement"},
		},
	}
}
