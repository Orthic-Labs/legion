package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"
)

type infrastructureRule struct {
	id, level, message, pattern string
	matchFile                   func(string, string) bool
}

func infraExt(s string, exts ...string) bool {
	for _, ext := range exts {
		if strings.HasSuffix(strings.ToLower(s), ext) {
			return true
		}
	}
	return false
}
func infraDocker(s string) bool {
	b := path.Base(strings.ReplaceAll(s, `\`, "/"))
	return strings.HasPrefix(strings.ToLower(b), "dockerfile")
}
func infraWorkflow(s string, _ string) bool {
	return strings.HasPrefix(strings.ReplaceAll(s, `\`, "/"), ".github/workflows/")
}
func infraDockerRule(s, _ string) bool { return infraDocker(s) }
func infraYaml(s, _ string) bool       { return infraExt(s, ".yaml", ".yml") }
func infraTerraform(s, _ string) bool  { return strings.HasSuffix(s, ".tf") }
func infraRelease(s, _ string) bool {
	return infraExt(s, ".sh", ".ps1", ".mjs", ".cjs", ".js", ".py", ".rb", ".yml", ".yaml", ".toml", ".json")
}

// documentationURL reports a page to read: "latest" there names the current edition of a manual, not a file to run.
func documentationURL(u string) bool {
	u = strings.ToLower(u)
	return !strings.Contains(u, "/releases/latest") && !strings.Contains(u, "/download/latest") &&
		(strings.HasSuffix(u, ".html") || strings.Contains(u, "/documentation/") || strings.Contains(u, "//docs."))
}

func infraReleaseNarrow(s, _ string) bool {
	return infraExt(s, ".sh", ".ps1", ".mjs", ".cjs", ".js", ".py", ".rb")
}
func infraTauri(s, _ string) bool {
	return strings.HasSuffix(s, "tauri.conf.json") || strings.HasSuffix(s, "tauri.conf.json5") || strings.HasSuffix(s, "Tauri.toml")
}

var infrastructureRules = []infrastructureRule{
	{"container.latest-tag", "warning", "Container base image is unpinned or uses latest.", `(?im)^\s*FROM\s+[^\s:@]+(?::latest)?\s*$`, infraDockerRule},
	{"container.remote-add", "warning", "Docker ADD fetches a mutable remote resource without explicit integrity verification.", `(?im)^\s*ADD\s+https?://`, infraDockerRule},
	{"container.curl-pipe-shell", "error", "Container build pipes remote content directly to a shell.", `(?i)(?:curl|wget)[^\n|]*\|\s*(?:sh|bash|zsh)`, infraDockerRule},
	{"container-root-user", "warning", "Container has no explicit non-root USER.", `(?im)^\s*FROM\s+`, func(s, text string) bool {
		return infraDocker(s) && !regexp.MustCompile(`(?im)^\s*USER\s+`).MatchString(text)
	}},
	{"k8s-privileged", "error", "Kubernetes workload enables privileged mode.", `(?i)privileged:\s*true`, infraYaml},
	{"k8s-host-namespace", "error", "Kubernetes workload joins a host namespace.", `(?i)(?:hostNetwork|hostPID|hostIPC):\s*true`, infraYaml},
	{"k8s-unpinned-image", "warning", "Kubernetes image is not digest-pinned.", `(?im)image:\s*[^\s@]+(?::latest)?\s*$`, infraYaml},
	{"k8s-secret-literal", "error", "Secret-like value appears inline in deployment YAML.", `(?i)(?:password|secret|token|api[_-]?key):\s*['"]?[^\s${][^\n]{5,}`, infraYaml},
	{"actions-write-all", "error", "GitHub Actions grants write-all permissions.", `(?i)permissions:\s*write-all`, infraWorkflow},
	{"actions-unpinned", "warning", "GitHub Action is not pinned to an immutable commit.", `(?im)uses:\s*[^\s@]+@(?:main|master|latest|v?\d+(?:\.\d+)?)\s*$`, infraWorkflow},
	{"actions-expression-in-shell", "error", "Attacker-controlled event data is interpolated directly into a shell command.", `(?i)run:\s*[^\n]*\$\{\{\s*github\.event\.`, infraWorkflow},
	{"actions-pr-target-checkout", "critical", "Privileged pull_request_target workflow checks out attacker-controlled head code.", `(?i)ref:\s*\$\{\{\s*github\.event\.pull_request\.head\.(?:sha|ref)\s*\}\}`, func(s, text string) bool {
		return infraWorkflow(s, text) && strings.Contains(text, "pull_request_target")
	}},
	{"terraform-open-ingress", "error", "Terraform security rule allows global IPv4 access.", `(?i)cidr_blocks\s*=\s*\[[^\]]*['"]0\.0\.0\.0/0['"][^\]]*\]`, infraTerraform},
	{"terraform-public-storage", "error", "Infrastructure configuration enables public storage access.", `(?i)(?:acl\s*=\s*['"]public|public_access\s*=\s*true|block_public_acls\s*=\s*false)`, infraTerraform},
	{"release-mutable-download", "warning", "Release tooling downloads from a mutable latest URL.", `(?i)https?://[^\s'"]+/(?:latest|releases/latest|download/latest)[^\s'"]*`, infraRelease},
	{"tauri-updater-insecure", "error", "Tauri updater permits insecure transport.", `(?i)dangerousInsecureTransportProtocol\s*[:=]\s*true`, infraTauri},
}

func infraSeverity(level string) string {
	if level == "critical" || level == "error" {
		return "high"
	}
	if level == "warning" {
		return "medium"
	}
	return "low"
}
func infraID(rule, file string, line int) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s\x00%d", rule, file, line)))
	return "sha256:" + hex.EncodeToString(h[:])
}

func assignInfraInstances(candidates []any) {
	counts := map[string]int{}
	for _, raw := range candidates {
		candidate, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		original, ok := candidate["id"].(string)
		if !ok {
			continue
		}
		ordinal := counts[original]
		candidate["sourceCandidateId"], candidate["sourceInstance"] = original, ordinal
		if ordinal > 0 {
			h := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%d", original, ordinal)))
			candidate["id"] = "sha256:" + hex.EncodeToString(h[:])
		}
		counts[original] = ordinal + 1
	}
}

func collectReleaseDownloadNoHash(file, text string, candidates *[]any) {
	if !infraReleaseNarrow(file, text) {
		return
	}
	prefix := regexp.MustCompile(`(?is)(?:curl|wget|Invoke-WebRequest|fetch\s*\()[\s\S]{0,300}https?://`)
	// A page's fetch call reads data. It downloads a release artifact only when it writes a file or names an archive.
	artifact := regexp.MustCompile(`(?i)writeFile|createWriteStream|releases/|\.(?:zip|tar|tgz|gz|xz|exe|dmg|pkg|msi|deb|rpm|sh|whl)\b`)
	integrity := regexp.MustCompile(`(?i)sha256|checksum|digest|integrity`)
	for _, m := range prefix.FindAllStringIndex(text, -1) {
		end := m[1] + 500
		if end > len(text) {
			end = len(text)
		}
		for end > m[1] && !utf8Boundary(text, end) {
			end--
		}
		if strings.EqualFold(text[m[0]:m[0]+5], "fetch") && !artifact.MatchString(text[m[0]:end]) {
			continue
		}
		if !integrity.MatchString(text[m[1]:end]) {
			line := 1 + strings.Count(text[:m[0]], "\n")
			*candidates = append(*candidates, map[string]any{"id": infraID("release-download-no-hash", file, line), "ruleId": "release-download-no-hash", "severityHint": "medium", "claim": "Downloaded release artifact has no nearby integrity verification.", "file": file, "line": line, "evidence": []any{map[string]any{"file": file, "line": line, "endLine": line}}})
		}
	}
}

func utf8Boundary(s string, n int) bool {
	return n == len(s) || (n >= 0 && n < len(s) && (s[n]&0xc0) != 0x80)
}

// RunInfrastructureSuite evaluates digest-bound inventory files without treating unreadable input as clean.
func RunInfrastructureSuite(root string, inventory []byte, digest string) (map[string]any, error) {
	if err := verifyInventoryDigest(inventory, digest); err != nil {
		return nil, err
	}
	var inv inventoryDoc
	if err := json.Unmarshal(inventory, &inv); err != nil {
		return nil, err
	}
	candidates, gaps := []any{}, []string{}
	examined := 0
	for _, entry := range inv.Entries {

		b, err := readSealedInput(root, entry, inventoryReadLimit)
		if err != nil || !utf8.Valid(b) {
			gaps = append(gaps, "infrastructure-input-unverified:"+entry.Path)
			continue
		}
		examined++
		if suiteSample(entry.Path) {
			continue
		}
		text := string(b)
		for _, rule := range infrastructureRules {
			if !rule.matchFile(entry.Path, text) {
				continue
			}
			re, err := regexp.Compile(rule.pattern)
			if err != nil {
				gaps = append(gaps, "infrastructure-suite-pattern-invalid:"+rule.id)
				continue
			}
			for _, m := range re.FindAllStringIndex(text, -1) {
				if rule.id == "release-mutable-download" && documentationURL(text[m[0]:m[1]]) {
					continue
				}
				line := 1 + strings.Count(text[:m[0]], "\n")
				candidates = append(candidates, map[string]any{"id": infraID(rule.id, entry.Path, line), "ruleId": rule.id, "severityHint": infraSeverity(rule.level), "claim": rule.message, "file": entry.Path, "line": line, "evidence": []any{map[string]any{"file": entry.Path, "line": line, "endLine": line}}})
			}
		}
		collectReleaseDownloadNoHash(entry.Path, text, &candidates)
	}
	assignInfraInstances(candidates)
	status := "pass"
	if len(candidates) > 0 {
		status = "candidates"
	}

	return map[string]any{"schemaVersion": 1, "provider": "infrastructure.internal-suite", "providerVersion": "1.0.0", "ownerProvider": "infrastructure.internal-suite", "phase": "runtime", "role": "candidate-generator", "status": status, "complete": len(gaps) == 0, "applicable": true, "required": true, "coverage": map[string]any{"pathCount": examined, "examined": examined, "rules": len(infrastructureRules) + 1}, "candidates": candidates, "findings": []any{}, "receipts": []any{}, "coverageGaps": gaps, "degradation": []any{}}, nil
}
