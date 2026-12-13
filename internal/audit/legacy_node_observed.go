package audit

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// verifyNodeOutdatedObservation binds completed native output to authenticated
// execution, frozen denominator & sealed package manifest.
func verifyNodeOutdatedObservation(root string, slot, result map[string]any, inventory []byte, digest string) error {
	if strings.TrimSpace(root) == "" || result["provider"] != "legacy.stack.node-outdated" || result["applicable"] != true || result["complete"] != true {
		return fmt.Errorf("node-outdated result is not an applicable completed provider result")
	}
	status, _ := result["status"].(string)
	if status != "ok" && status != "complete" {
		return fmt.Errorf("node-outdated result status is not terminal success")
	}
	details, ok := result["details"].(map[string]any)
	if !ok {
		return fmt.Errorf("node-outdated result details are missing")
	}
	if err := validateExternalProjection("legacy.stack.node-outdated", details, true); err != nil {
		return err
	}
	config, ok := slot["configuration"].(map[string]any)
	if !ok {
		return fmt.Errorf("node-outdated slot configuration is missing")
	}
	paths, err := frozenProviderPaths(inventory, digest, config)
	if err != nil {
		return fmt.Errorf("node-outdated denominator: %w", err)
	}
	if len(paths) != 1 || !paths["package.json"] {
		return fmt.Errorf("node-outdated denominator must contain package.json only")
	}
	var inv inventoryDoc
	if err := json.Unmarshal(inventory, &inv); err != nil {
		return fmt.Errorf("node-outdated inventory: %w", err)
	}
	var manifestEntry *inventoryEntryDoc
	for i := range inv.Entries {
		if inv.Entries[i].Path == "package.json" {
			manifestEntry = &inv.Entries[i]
			break
		}
	}
	if manifestEntry == nil || manifestEntry.Digest == nil {
		return fmt.Errorf("node-outdated package.json is absent or unsealed")
	}
	manifestBytes, err := readSealedInput(root, *manifestEntry, inventoryReadLimit)
	if err != nil {
		return fmt.Errorf("node-outdated sealed manifest: %w", err)
	}
	manifestValue, err := ParseNodeOutdatedJSON(manifestBytes)
	if err != nil {
		return fmt.Errorf("node-outdated manifest: %w", err)
	}
	manifest, ok := manifestValue.(map[string]any)
	if !ok {
		return fmt.Errorf("node-outdated manifest is not an object")
	}
	present := map[string]bool{}
	for _, entry := range inv.Entries {
		present[entry.Path] = true
	}
	if reasons := NodeOutdatedConfiguration(manifest, present); len(reasons) > 0 {
		return fmt.Errorf("unsupported node configuration: %s", strings.Join(reasons, ","))
	}
	expected, declarationGaps := NodeOutdatedDeclarations(manifest)
	if len(declarationGaps) != 0 {
		return fmt.Errorf("node-outdated manifest declarations are incomplete: %s", strings.Join(declarationGaps, ","))
	}
	completion, ok := details["npmOutdatedCompletion"].(map[string]any)
	if !ok {
		return fmt.Errorf("node-outdated completion details are missing")
	}
	if version, ok := numberAny(completion["schemaVersion"]); !ok || version != 1 {
		return fmt.Errorf("node-outdated completion schema is invalid")
	}
	rootManifest, ok := completion["rootManifest"].(map[string]any)
	if !ok || rootManifest["path"] != "package.json" || rootManifest["digest"] != *manifestEntry.Digest {
		return fmt.Errorf("node-outdated root manifest is not bound to inventory")
	}
	if !sameJSON(completion["expected"], stringMapAny(expected)) {
		return fmt.Errorf("node-outdated expected declarations differ from sealed manifest")
	}
	reconciled, ok := completion["reconciled"].([]any)
	if !ok || len(reconciled) != len(expected) {
		return fmt.Errorf("node-outdated reconciled dependency set is incomplete")
	}
	seen := make(map[string]bool, len(reconciled))
	for _, raw := range reconciled {
		row, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("node-outdated reconciled row is invalid")
		}
		name, _ := row["name"].(string)
		declared, _ := row["declared"].(string)
		installed, _ := row["installed"].(string)
		latest, _ := row["latest"].(string)
		changed, ok := row["changed"].(bool)
		if seen[name] || !nodeOutdatedPackageName(name) || !nodeOutdatedStable(installed) || !nodeOutdatedStable(latest) || !ok || expected[name] != declared {
			return fmt.Errorf("node-outdated reconciled row is not bound to declarations: %s", name)
		}
		seen[name] = true
		if changed != (installed != declared || declared != latest) {
			return fmt.Errorf("node-outdated changed flag is inconsistent: %s", name)
		}
	}
	for name := range expected {
		if !seen[name] {
			return fmt.Errorf("node-outdated dependency is unreconciled: %s", name)
		}
	}
	probes, ok := completion["probes"].([]any)
	if !ok || len(probes) != 2+2*len(expected) {
		return fmt.Errorf("node-outdated probe evidence is missing")
	}
	names := make([]string, 0, len(expected))
	for name := range expected {
		names = append(names, name)
	}
	sort.Strings(names)
	labels := []string{"outdated", "installed"}
	for _, name := range names {
		labels = append(labels, "exact:"+name, "latest:"+name)
	}
	values := make([]any, len(labels))
	for i, label := range labels {
		probe, ok := probes[i].(map[string]any)
		receipt, found := nestedMap(probe, "receipt")
		if !ok || !found || probe["label"] != label || i == 0 && !sameJSON(receipt, details["executionReceipt"]) {
			return fmt.Errorf("node probe identity mismatch: %s", label)
		}
		if err := validateExternalProjection("legacy.stack.node-outdated", map[string]any{"executionReceipt": receipt}, true); err != nil {
			return err
		}
		code, typed := numberAny(receipt["exitCode"])
		if !typed || (code != 0 && !(i == 0 && code == 1)) {
			return fmt.Errorf("invalid probe exit for %s", label)
		}
		for _, stream := range []string{"stdout", "stderr"} {
			data, ok := probe[stream].(string)
			artifact, _ := nestedMap(receipt, stream)
			count, valid := numberAny(artifact["bytes"])
			if !ok || !valid || uint64(len(data)) != count || bytesDigest([]byte(data)) != artifact["digest"] {
				return fmt.Errorf("unbound node probe stream: %s/%s", label, stream)
			}
		}
		parsed, err := ParseNodeOutdatedJSON([]byte(probe["stdout"].(string)))
		if err != nil {
			return err
		}
		values[i] = parsed
	}
	rows, reasons := NodeOutdatedRows(values[0], expected)
	code, _ := numberAny(details["executionReceipt"].(map[string]any)["exitCode"])
	if len(reasons) > 0 || (len(rows) == 0) != (code == 0) {
		return fmt.Errorf("inconsistent outdated rows")
	}
	installed, latest := map[string]string{}, map[string]string{}
	for i, name := range names {
		current, ok := NodeOutdatedInstalled(values[1], name)
		if !ok {
			return fmt.Errorf("unverified installed version for %s", name)
		}
		if _, ok := NodeOutdatedRegistryVersion(values[2+i*2], name, expected[name], true); !ok {
			return fmt.Errorf("unverified exact version for %s", name)
		}
		newest, ok := NodeOutdatedRegistryVersion(values[3+i*2], name, "", false)
		if !ok {
			return fmt.Errorf("unverified latest version for %s", name)
		}
		installed[name], latest[name] = current, newest
	}
	observed := ReconcileNodeOutdated(expected, installed, latest, rows)
	if len(observed.Gaps) != 0 || len(observed.Dependencies) != len(reconciled) {
		return fmt.Errorf("node observed dependency coverage incomplete")
	}
	for i, item := range observed.Dependencies {
		row, _ := reconciled[i].(map[string]any)
		if row["name"] != item.Name || row["installed"] != item.Installed || row["latest"] != item.Latest || row["declared"] != item.Declared || row["changed"] != item.Changed {
			return fmt.Errorf("node probe differs from reported row %d", i)
		}
	}
	return nil
}

func stringMapAny(values map[string]string) map[string]any {
	out := make(map[string]any, len(values))
	for key, value := range values {
		out[key] = value
	}
	return out
}
