package audit

// Pure npm-outdated evidence parsing and reconciliation. The process, network,
// filesystem and sandbox portions remain owned by the native provider.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

var nodeOutdatedSections = [...]string{"dependencies", "devDependencies", "optionalDependencies", "peerDependencies"}

// NodeOutdatedTriple is one npm outdated row.
type NodeOutdatedTriple struct{ Current, Wanted, Latest string }

// NodeOutdatedDependency is a reconciled dependency observation.
type NodeOutdatedDependency struct {
	Name, Installed, Declared, Latest string
	Changed                           bool
}

// NodeOutdatedReconciliation is the pure result of comparing all evidence.
type NodeOutdatedReconciliation struct {
	Dependencies []NodeOutdatedDependency
	Gaps         []string
}

func nodeOutdatedStable(v string) bool {
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return false
	}
	for _, part := range parts {
		if part == "" || (len(part) > 1 && part[0] == '0') {
			return false
		}
		if _, err := strconv.ParseUint(part, 10, 64); err != nil {
			return false
		}
	}
	return true
}

func nodeOutdatedPackageName(v string) bool {
	part := func(s string) bool {
		if s == "" || s[0] == '.' || s[0] == '_' {
			return false
		}
		for _, c := range []byte(s) {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.') {
				return false
			}
		}
		return true
	}
	if strings.HasPrefix(v, "@") {
		p := strings.Split(strings.TrimPrefix(v, "@"), "/")
		return len(p) == 2 && part(p[0]) && part(p[1])
	}
	return part(v)
}

// NodeOutdatedDeclarations extracts stable direct dependency declarations.
func NodeOutdatedDeclarations(manifest map[string]any) (map[string]string, []string) {
	expected, conflicts, gaps := map[string]string{}, map[string]bool{}, []string{}
	for _, section := range nodeOutdatedSections {
		value, present := manifest[section]
		if !present {
			continue
		}
		deps, ok := value.(map[string]any)
		if !ok {
			gaps = append(gaps, "npm-outdated-declarations-invalid:"+section)
			continue
		}
		names := make([]string, 0, len(deps))
		for name := range deps {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			raw := deps[name]
			version, valid := raw.(string)
			valid = valid && nodeOutdatedStable(version) && nodeOutdatedPackageName(name)
			if !valid {
				gaps = append(gaps, "npm-outdated-declaration-unsupported:"+section+":"+name)
				conflicts[name] = true
				continue
			}
			if prior, exists := expected[name]; exists && prior != version {
				conflicts[name] = true
				gaps = append(gaps, "npm-outdated-declaration-conflict:"+name)
			}
			expected[name] = version
		}
	}
	for name := range conflicts {
		delete(expected, name)
	}
	if len(expected) == 0 {
		gaps = append(gaps, "npm-outdated-nonempty-dependencies-unproven")
	}
	return expected, gaps
}

// NodeOutdatedConfiguration rejects alternate managers and project settings.
// existingFiles is a caller-supplied set; this function performs no I/O.
func NodeOutdatedConfiguration(manifest map[string]any, existingFiles map[string]bool) []string {
	var gaps []string
	if manager, ok := manifest["packageManager"]; ok {
		if value, ok := manager.(string); !ok || !strings.HasPrefix(value, "npm@") {
			gaps = append(gaps, "npm-outdated-manager-unsupported")
		}
	}
	for _, lock := range []string{"pnpm-lock.yaml", "yarn.lock", "bun.lock", "bun.lockb"} {
		if existingFiles[lock] {
			gaps = append(gaps, "npm-outdated-manager-lock-unsupported:"+lock)
		}
	}
	for _, key := range []string{"workspaces", "overrides", "resolutions", "publishConfig"} {
		if _, ok := manifest[key]; ok {
			gaps = append(gaps, "npm-outdated-configuration-unsupported:"+key)
		}
	}
	if existingFiles[".npmrc"] {
		gaps = append(gaps, "npm-outdated-project-config-unsupported:.npmrc")
	}
	return gaps
}

// ParseNodeOutdatedJSON parses one complete JSON document and rejects duplicate keys.
func ParseNodeOutdatedJSON(raw []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	value, err := nodeOutdatedDecode(dec)
	if err != nil {
		return nil, err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("trailing JSON data")
	}
	return value, nil
}

func nodeOutdatedDecode(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			out := map[string]any{}
			for dec.More() {
				key, err := dec.Token()
				if err != nil {
					return nil, err
				}
				name, ok := key.(string)
				if !ok {
					return nil, fmt.Errorf("invalid object key")
				}
				if _, exists := out[name]; exists {
					return nil, fmt.Errorf("duplicate JSON key: %s", name)
				}
				value, err := nodeOutdatedDecode(dec)
				if err != nil {
					return nil, err
				}
				out[name] = value
			}
			_, err := dec.Token()
			return out, err
		case '[':
			var out []any
			for dec.More() {
				value, err := nodeOutdatedDecode(dec)
				if err != nil {
					return nil, err
				}
				out = append(out, value)
			}
			_, err := dec.Token()
			return out, err
		}
	}
	return tok, nil
}

// NodeOutdatedInstalled validates npm ls --json evidence for one package.
func NodeOutdatedInstalled(value any, name string) (string, bool) {
	root, ok := value.(map[string]any)
	if _, found := root["error"]; !ok || found {
		return "", false
	}
	if problems, exists := root["problems"]; exists {
		if list, ok := problems.([]any); !ok || len(list) != 0 {
			return "", false
		}
	}
	deps, ok := root["dependencies"].(map[string]any)
	if !ok {
		return "", false
	}
	row, ok := deps[name].(map[string]any)
	if !ok {
		return "", false
	}
	for _, key := range []string{"invalid", "missing", "extraneous", "error", "problems"} {
		if _, exists := row[key]; exists {
			return "", false
		}
	}
	version, ok := row["version"].(string)
	return version, ok && nodeOutdatedStable(version)
}

// NodeOutdatedRegistryVersion validates npm view --json evidence.
func NodeOutdatedRegistryVersion(value any, name, expected string, requireExpected bool) (string, bool) {
	row, ok := value.(map[string]any)
	if _, found := row["error"]; !ok || row["name"] != name || found {
		return "", false
	}
	version, ok := row["version"].(string)
	if !ok || !nodeOutdatedStable(version) {
		return "", false
	}
	if requireExpected && version != expected {
		return "", false
	}
	if !requireExpected {
		if _, exists := row["engines"]; exists {
			return "", false
		}
	}
	return version, true
}

// NodeOutdatedRows validates npm outdated --json rows and returns only changed rows.
func NodeOutdatedRows(value any, expected map[string]string) (map[string][]NodeOutdatedTriple, []string) {
	object, ok := value.(map[string]any)
	if _, found := object["error"]; !ok || found {
		return map[string][]NodeOutdatedTriple{}, []string{"npm-outdated-report-invalid"}
	}
	rows, gaps := map[string][]NodeOutdatedTriple{}, []string{}
	for name, raw := range object {
		if _, exists := expected[name]; !exists {
			gaps = append(gaps, "npm-outdated-unexpected-row:"+name)
			continue
		}
		items := []any{raw}
		if list, ok := raw.([]any); ok {
			items = list
		}
		if len(items) == 0 {
			gaps = append(gaps, "npm-outdated-empty-row:"+name)
		}
		for _, item := range items {
			row, ok := item.(map[string]any)
			if !ok {
				gaps = append(gaps, "npm-outdated-row-invalid:"+name)
				continue
			}
			current, c := row["current"].(string)
			wanted, w := row["wanted"].(string)
			latest, l := row["latest"].(string)
			if !(c && w && l && nodeOutdatedStable(current) && nodeOutdatedStable(wanted) && nodeOutdatedStable(latest)) {
				gaps = append(gaps, "npm-outdated-row-invalid:"+name)
				continue
			}
			if _, exists := row["error"]; exists || current == wanted && wanted == latest {
				gaps = append(gaps, "npm-outdated-unchanged-row:"+name)
				continue
			}
			rows[name] = append(rows[name], NodeOutdatedTriple{current, wanted, latest})
		}
	}
	return rows, gaps
}

// ReconcileNodeOutdated compares declarations, installed and registry evidence.
func ReconcileNodeOutdated(expected map[string]string, installed, latest map[string]string, report map[string][]NodeOutdatedTriple) NodeOutdatedReconciliation {
	out := NodeOutdatedReconciliation{}
	for name, declared := range expected {
		iv, iok := installed[name]
		lv, lok := latest[name]
		rows, rok := report[name]
		changed := iok && lok && (iv != declared || declared != lv)
		matching := rok && len(rows) > 0
		for _, row := range rows {
			matching = matching && row.Current == iv && row.Wanted == declared && row.Latest == lv
		}
		if !iok || !lok || !matching && changed || !changed && rok {
			out.Gaps = append(out.Gaps, "npm-outdated-triple-unreconciled:"+name)
			continue
		}
		out.Dependencies = append(out.Dependencies, NodeOutdatedDependency{name, iv, declared, lv, changed})
	}
	if len(out.Dependencies) != len(expected) {
		out.Gaps = append(out.Gaps, "npm-outdated-dependencies-uncovered")
	}
	sort.Slice(out.Dependencies, func(i, j int) bool { return out.Dependencies[i].Name < out.Dependencies[j].Name })
	sort.Strings(out.Gaps)
	out.Gaps = dedupeStrings(out.Gaps)
	return out
}
func dedupeStrings(values []string) []string {
	if len(values) < 2 {
		return values
	}
	out := values[:1]
	for _, value := range values[1:] {
		if value != out[len(out)-1] {
			out = append(out, value)
		}
	}
	return out
}
