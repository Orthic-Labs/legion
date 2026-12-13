package audit

import (
	"fmt"
	"strings"
)

// verifyLensCandidates validates candidate ownership for one logical lens part.
// A nil result checks ownership of a packet awaiting its receipt.
// seen is shared by callers across parts and is keyed by candidate provider/id.
func verifyLensCandidates(provider string, packet, result map[string]any, seen map[string]bool) error {
	if strings.TrimSpace(provider) == "" || packet == nil || seen == nil {
		return fmt.Errorf("candidate verification requires provider, packet, and seen")
	}
	raw, present := packet["candidateContext"]
	if !present || raw == nil {
		raw = []any{}
	}
	candidates, ok := raw.([]any)
	if !ok {
		return fmt.Errorf("candidateContext must be an array")
	}
	details, _ := result["details"].(map[string]any)
	dispositions, err := candidateArray(details, "candidateDispositions")
	if err != nil {
		return err
	}
	byIdentity := map[string]map[string]any{}
	for _, item := range candidates {
		candidate, ok := item.(map[string]any)
		if !ok || !validScannerCandidate(candidate) {
			return fmt.Errorf("invalid scanner candidate")
		}
		id, _ := candidate["findingId"].(string)
		owner, _ := candidate["provider"].(string)
		digest, _ := candidate["evidenceDigest"].(string)
		if strings.TrimSpace(id) == "" || strings.TrimSpace(owner) == "" || strings.TrimSpace(digest) == "" {
			return fmt.Errorf("candidate is missing findingId, provider, or evidenceDigest")
		}
		want, ok := candidateTargetProvider(candidate)
		if !ok || want != provider {
			return fmt.Errorf("candidate %s is routed to %q, not %q", id, want, provider)
		}
		key := owner + "\x00" + id
		if seen[key] {
			return fmt.Errorf("duplicate routed candidate identity: %s:%s", owner, id)
		}
		seen[key] = true
		byIdentity[key] = candidate
	}
	if result == nil {
		return nil
	}
	resolved := map[string]bool{}
	answered := map[string]bool{}
	for _, item := range dispositions {
		row, ok := item.(map[string]any)
		if !ok {
			return fmt.Errorf("candidate disposition is not an object")
		}
		id, _ := row["candidateId"].(string)
		owner, _ := row["provider"].(string)
		candidate := byIdentity[owner+"\x00"+id]
		if candidate == nil {
			return fmt.Errorf("candidate disposition outside routed context")
		}
		if row["evidenceDigest"] != candidate["evidenceDigest"] {
			return fmt.Errorf("candidate disposition lacks bound evidence")
		}
		reason, _ := row["reason"].(string)
		if strings.TrimSpace(reason) == "" {
			return fmt.Errorf("candidate disposition lacks reason")
		}
		status, _ := row["status"].(string)
		if status != "confirmed" && status != "dismissed" && status != "unresolved" {
			return fmt.Errorf("unsupported candidate disposition status")
		}
		key := owner + "\x00" + id
		if answered[key] {
			return fmt.Errorf("duplicate candidate disposition")
		}
		answered[key] = true
		if status == "confirmed" || status == "dismissed" {
			if !candidateEvidenceAnchors(row, candidate) {
				return fmt.Errorf("resolved candidate disposition needs candidate-file evidence")
			}
			if status == "confirmed" {
				finding, _ := row["findingId"].(string)
				if !resultHasFinding(result, details, finding) {
					return fmt.Errorf("confirmed candidate is absent from lens findings")
				}
			}
			resolved[key] = true
		}
	}
	for key, candidate := range byIdentity {
		if resolved[key] {
			continue
		}
		owner, _ := candidate["provider"].(string)
		id, _ := candidate["findingId"].(string)
		if !candidateContainsString(result["coverage_gaps"], "candidate-review-pending:"+owner+":"+id) {
			return fmt.Errorf("missing pending candidate gap: %s:%s", owner, id)
		}
	}
	return nil
}

func validScannerCandidate(c map[string]any) bool {
	for _, key := range []string{"findingId", "provider", "rule", "severity", "message"} {
		if _, ok := c[key].(string); !ok {
			return false
		}
	}
	for key, value := range c {
		switch key {
		case "path", "evidenceExcerpt":
			if value == nil {
				continue
			}
			fallthrough
		case "findingId", "provider", "rule", "severity", "message", "domain", "locationStatus", "evidenceDigest":
			if _, ok := value.(string); !ok {
				return false
			}
		case "line", "endLine":
			if value != nil {
				if _, ok := numberAny(value); !ok {
					return false
				}
			}
		case "sourceMapping":
		default:
			return false
		}
	}
	return true
}

func candidateArray(m map[string]any, key string) ([]any, error) {
	if _, present := m[key]; !present {
		return nil, nil
	}
	v, ok := m[key].([]any)
	if !ok {
		return nil, fmt.Errorf("%s must be an array", key)
	}
	return v, nil
}

func candidateTargetProvider(c map[string]any) (string, bool) {
	domain, _ := c["domain"].(string)
	if domain == "" {
		provider, _ := c["provider"].(string)
		rule, _ := c["rule"].(string)
		domain = candidateInferredDomain(provider, rule)
	}
	lens, ok := candidateLens(domain)
	if !ok {
		return "", false
	}
	if lens == "security" {
		return AdjudicatorProviderID, true
	}
	return "reasoning." + lens, true
}

func candidateLens(domain string) (string, bool) {
	switch domain {
	case "security":
		return "security", true
	case "data", "data-safety":
		return "data-safety", true
	case "reliability", "resilience":
		return "resilience", true
	case "release", "release-readiness":
		return "release-readiness", true
	case "architecture":
		return "architecture", true
	case "documentation", "docs", "doc-drift":
		return "doc-drift", true
	case "quality", "ai-slop":
		return "ai-slop", true
	case "correctness", "framework":
		return "correctness", true
	case "schema":
		return "schema", true
	case "performance":
		return "performance", true
	case "a11y", "accessibility":
		return "a11y", true
	case "platform-parity":
		return "platform-parity", true
	case "naming":
		return "naming", true
	case "dead-file":
		return "dead-file", true
	case "minimize":
		return "minimize", true
	default:
		return "", false
	}
}

func candidateInferredDomain(provider, rule string) string {
	if provider == "legacy.framework.major-suite" {
		switch rule {
		case "nuxt-ssr-disabled":
			return "architecture"
		case "fastify-schema-missing", "nest-validation-missing-transform", "fastapi-no-response-model":
			return "schema"
		case "go-http-no-timeouts", "rust-web-unbounded-body":
			return "reliability"
		case "next-public-secret", "next-unsafe-html", "next-unvalidated-redirect", "vue-v-html",
			"nuxt-public-secret", "angular-trust-bypass", "angular-inner-html", "svelte-raw-html",
			"sveltekit-public-env-secret", "sveltekit-unvalidated-redirect", "express-trust-proxy-all",
			"express-open-cors", "express-error-leak", "fastify-open-cors", "nest-open-cors",
			"electron-node-integration", "electron-context-isolation", "electron-web-security",
			"electron-shell-open-external", "django-debug", "django-hosts-all", "django-csrf-exempt",
			"django-mark-safe", "fastapi-open-cors", "flask-debug", "flask-secret-fallback",
			"flask-render-template-string", "spring-csrf-disabled", "spring-sensitive-permit-all",
			"spring-spel-input", "ktor-any-host", "ktor-forwarded-headers", "rails-forgery-skip",
			"rails-html-safe", "rails-constantize-input", "phoenix-check-origin-disabled",
			"phoenix-raw-html", "flutter-bad-cert-callback", "flutter-webview-js-unrestricted",
			"go-template-html", "rust-web-command-input":
			return "security"
		}
	}
	for _, value := range []string{rule, provider} {
		lower := strings.ToLower(value)
		for _, domain := range []string{"architecture", "documentation", "docs", "doc-drift", "quality", "correctness", "schema", "performance"} {
			if lower == domain || strings.HasPrefix(lower, domain+".") || strings.Contains(lower, "."+domain+".") {
				return domain
			}
		}
		if strings.HasPrefix(lower, "data.") || strings.Contains(lower, ".data.") {
			return "data"
		}
		if strings.HasPrefix(lower, "release.") || strings.Contains(lower, ".release.") {
			return "release"
		}
		if strings.HasPrefix(lower, "reliability") || strings.Contains(lower, ".reliability.") || strings.HasPrefix(lower, "resilience") || strings.Contains(lower, ".resilience.") {
			return "reliability"
		}
		if strings.HasPrefix(lower, "security") || strings.HasPrefix(lower, "secrets") || strings.HasPrefix(lower, "credentials") || strings.Contains(lower, ".security.") || strings.Contains(lower, ".secrets.") || strings.Contains(lower, ".credentials.") {
			return "security"
		}
	}
	return ""
}

func candidateEvidenceAnchors(row, candidate map[string]any) bool {
	path, _ := candidate["path"].(string)
	if path == "" {
		return false
	}
	for _, item := range anySlice(row["evidence"]) {
		location, _ := item.(string)
		if p, line, ok := strings.Cut(location, ":"); ok && p == path {
			parts := strings.Split(line, "-")
			if len(parts) > 2 {
				continue
			}
			start, err := parsePositiveLine(parts[0])
			if err != nil {
				continue
			}
			if len(parts) == 1 {
				return true
			}
			end, endErr := parsePositiveLine(parts[1])
			if endErr == nil && start <= end {
				return true
			}
		}
	}
	return false
}

func parsePositiveLine(value string) (uint64, error) {
	var line uint64
	if _, err := fmt.Sscan(value, &line); err != nil || line == 0 || fmt.Sprint(line) != value {
		return 0, fmt.Errorf("invalid line")
	}
	return line, nil
}

func resultHasFinding(result, details map[string]any, id string) bool {
	for _, item := range anySlice(result["findings"]) {
		if m, ok := item.(map[string]any); ok && m["id"] == id {
			for _, f := range anySlice(details["lensFindings"]) {
				if x, ok := f.(map[string]any); ok && x["id"] == id {
					return true
				}
			}
			return false
		}
	}
	return false
}

func candidateContainsString(v any, want string) bool {
	for _, item := range anySlice(v) {
		if item == want {
			return true
		}
	}
	return false
}
