package audit

import (
	"fmt"
	"sort"
	"strings"
)

const triggerScanCap = 64 << 10

// TriggerEvaluation is deterministic applicability evidence for one conditional lens.
type TriggerEvaluation struct {
	Lens             string   `json:"lens"`
	Fired            bool     `json:"fired"`
	Reason           string   `json:"reason"`
	EvidencePaths    []string `json:"evidencePaths"`
	UnavailablePaths []string `json:"unavailablePaths"`
}

func (e TriggerEvaluation) RequiredPaths() []string {
	seen := make(map[string]struct{}, len(e.EvidencePaths))
	for _, p := range e.EvidencePaths {
		seen[p] = struct{}{}
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func (e TriggerEvaluation) ApplicablePaths() []string {
	if paths := e.RequiredPaths(); len(paths) > 0 {
		return paths
	}
	if len(e.UnavailablePaths) == 0 {
		return nil
	}
	paths := append([]string(nil), e.UnavailablePaths...)
	sort.Strings(paths)
	return paths[:1]
}

// Snapshot returns trigger evidence bound to checked denominator paths.
func (e TriggerEvaluation) Snapshot(inventoryDigest string, paths []string, sourceSides map[string]string) (map[string]any, error) {
	checked := append([]string{}, paths...)
	sort.Strings(checked)
	checked = uniqueStrings(checked)
	checkedDigest, err := CanonicalEvidenceDigest(marshalRuntimeJSON(checked))
	if err != nil {
		return nil, err
	}
	sides := make(map[string]string, len(sourceSides))
	for path, side := range sourceSides {
		sides[path] = side
	}
	applicability := "not-applicable"
	if e.Fired {
		applicability = "triggered"
	} else if len(e.UnavailablePaths) > 0 {
		applicability = "unavailable"
	}
	v := map[string]any{
		"schemaVersion": 1, "lens": e.Lens, "fired": e.Fired, "reason": e.Reason,
		"evidencePaths": append([]string{}, e.EvidencePaths...), "unavailablePaths": append([]string{}, e.UnavailablePaths...),
		"mandatoryWitnessPaths": e.RequiredPaths(), "checkedPathsDigest": checkedDigest,
		"sourceSides": sides, "inventoryDigest": inventoryDigest, "applicability": applicability,
	}
	digest, err := CanonicalEvidenceDigest(marshalRuntimeJSON(v))
	if err != nil {
		return nil, err
	}
	v["digest"] = digest
	return v, nil
}

func hasTriggerExt(path string, exts ...string) bool {
	lower := strings.ToLower(path)
	for _, ext := range exts {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

func hasTriggerNeedle(path string, needles ...string) bool {
	lower := strings.ToLower(path)
	for _, needle := range needles {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return false
}

func triggerResult(lens, reason string, hits, unavailable []string) TriggerEvaluation {
	return TriggerEvaluation{Lens: lens, Fired: len(hits) > 0, Reason: reason, EvidencePaths: hits, UnavailablePaths: unavailable}
}

func evaluateTriggerWithReader(lens string, paths []string, read func(string) (string, bool, error)) *TriggerEvaluation {
	pathHits := func(needles ...string) []string {
		var hits []string
		for _, p := range paths {
			if hasTriggerNeedle(p, needles...) {
				hits = append(hits, p)
			}
		}
		return hits
	}
	switch lens {
	case "a11y":
		var h []string
		for _, p := range paths {
			if hasTriggerExt(p, ".jsx", ".tsx", ".html", ".htm", ".vue", ".svelte") {
				h = append(h, p)
			}
		}
		return triggerPtr(triggerResult(lens, triggerReason(len(h), "UI target present", "checked JSX/TSX/HTML/Vue/Svelte extensions across the denominator; zero hits"), h, nil))
	case "data-safety":
		h := pathHits("migration", "migrations", ".sql", "/schema", "schema.rs", "schema.ts", "schema.py", "localstorage", "asyncstorage", "sqlite", "keychain", "keystore", "telemetry", "analytics")
		return triggerPtr(triggerResult(lens, triggerReason(len(h), "migration/SQL/storage/telemetry surface present", "checked migration/SQL/storage/telemetry path signatures; zero hits"), h, nil))
	case "release-readiness":
		h := pathHits("tauri.conf", "release", "sign", "notariz", "installer", "updater", "entitlements")
		return triggerPtr(triggerResult(lens, triggerReason(len(h), "publish/signing/updater/bundle-config surface present", "checked publish/signing/updater/tauri.conf.json path signatures; zero hits"), h, nil))
	case "resilience":
		h := pathHits("sidecar", "child_process", "daemon", "worker", "queue", "/server")
		var unavailable []string
		for _, p := range paths {
			if len(h) > 0 && triggerContainsString(h, p) || !hasTriggerExt(p, ".rs", ".ts", ".tsx", ".js", ".py") {
				continue
			}
			content, trunc, err := read(p)
			if err != nil {
				unavailable = append(unavailable, p)
				continue
			}
			if strings.Contains(content, "Command::new(") || strings.Contains(content, "spawn_sidecar") || strings.Contains(content, "child_process.spawn") || strings.Contains(content, "subprocess.Popen") {
				h = append(h, p)
			} else if trunc {
				unavailable = append(unavailable, p)
			}
		}
		return triggerPtr(triggerResult(lens, triggerReason(len(h), "sidecar/child-process/server/queue code present", "checked sidecar/child-process/server/queue path and spawn-site signatures; zero confirmed hits; unavailable content checks remain explicit"), h, unavailable))
	case "platform-parity":
		var h, unavailable []string
		for _, p := range paths {
			rust, ts := hasTriggerExt(p, ".rs"), hasTriggerExt(p, ".ts", ".tsx", ".js", ".jsx")
			if !rust && !ts {
				continue
			}
			content, trunc, err := read(p)
			if err != nil {
				unavailable = append(unavailable, p)
				continue
			}
			if rust && strings.Contains(content, "cfg(target_os") || ts && strings.Contains(content, "usePlatform") {
				h = append(h, p)
			} else if trunc {
				unavailable = append(unavailable, p)
			}
		}
		return triggerPtr(triggerResult(lens, triggerReason(len(h), "cfg(target_os or usePlatform present", "checked cfg(target_os / usePlatform content signature across .rs/.ts/.tsx/.js/.jsx; zero confirmed hits; unavailable content checks remain explicit"), h, unavailable))
	default:
		return nil
	}
}

func triggerReason(n int, fired, empty string) string {
	if n > 0 {
		return fmt.Sprintf("%s: %d matching file(s)", fired, n)
	}
	return empty
}
func triggerPtr(v TriggerEvaluation) *TriggerEvaluation { return &v }
func triggerContainsString(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}

// EvaluateTriggerSnapshot is an explicit frozen-input entry point for callers that already sealed file contents.
func EvaluateTriggerSnapshot(lens string, paths []string, contents map[string][]byte) *TriggerEvaluation {
	return evaluateTriggerWithReader(lens, paths, func(path string) (string, bool, error) {
		b, ok := contents[path]
		if !ok {
			return "", false, fmt.Errorf("frozen content unavailable")
		}
		return string(b[:min(len(b), triggerScanCap)]), len(b) > triggerScanCap, nil
	})
}
