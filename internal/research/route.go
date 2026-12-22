package research

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

var (
	routeKeys  = []string{"route_version", "domain", "operation", "methods", "provider", "assurance", "scale", "subject", "sensitivity", "decision", "output", "allowed_effects", "human_gates", "forbidden_resources"}
	routeEnums = map[string][]string{
		"domain":      {"general", "market", "technical", "scientific", "medical", "legal"},
		"operation":   {"discover", "compare", "verify", "analyze", "advise", "review", "draft", "procedure", "manage-corpus", "generate-artifact"},
		"provider":    {"browser", "local-corpus", "notebooklm", "domain-default"},
		"assurance":   {"quick", "standard", "verified"},
		"scale":       {"focused", "broad", "dossier"},
		"sensitivity": {"public", "private", "highly-sensitive"},
	}
	routeMethods = []string{"web", "competitor", "reddit", "audience", "trends", "scholarly", "document", "authority"}
	routeEffects = []string{"read-local", "read-sensitive", "load-medical-history", "search", "fetch", "extract", "synthesize", "citecheck", "retraction-check", "upload-notebooklm", "create-artifact", "write-output", "patch-sourced-draft", "spawn-worker"}
	routeGates   = []string{"confirm-personal-medical-route", "approve-notebooklm-upload", "approve-notebooklm-publish", "confirm-jurisdiction", "confirm-legal-area", "confirm-legal-issue", "confirm-consumer-filing-facts", "confirm-anonymous-vs-identified", "approve-send-sign-file"}
	legalAreas   = []string{"consumer", "criminal", "civil", "contract", "employment", "corporate", "tax", "ip", "privacy", "family", "immigration", "regulatory", "other"}
	patientKinds = []string{"anonymous", "self", "other-identified"}
	countryRE    = regexp.MustCompile(`^[A-Z]{2}$`)
)

func anyList(v ...string) []any {
	out := make([]any, len(v))
	for i, s := range v {
		out[i] = s
	}
	return out
}

func defaultRoute(o Options) map[string]any {
	domain, sensitivity, provider := o.Domain, o.Sensitivity, o.Provider
	if domain == "" {
		domain = "general"
	}
	if sensitivity == "" {
		sensitivity = "public"
	}
	if provider == "" {
		provider = "local-corpus"
	}
	effects := anyList("read-local", "extract", "synthesize", "citecheck")
	if provider == "browser" {
		effects = append(effects, "fetch")
	}
	forbidden := anyList("network", "secrets")
	subject := map[string]any{"query": o.Query}
	if domain == "medical" {
		subject["patient"] = map[string]any{"kind": "anonymous", "history_available": false}
		subject["issue"] = o.Query
		forbidden = append(forbidden, "medical-history")
	}
	return map[string]any{"route_version": float64(2), "domain": domain, "operation": "discover", "methods": anyList("web"), "provider": provider, "assurance": "standard", "scale": "focused", "subject": subject, "sensitivity": sensitivity, "decision": "host-opened evidence intake", "output": "typed evidence receipt", "allowed_effects": effects, "human_gates": anyList(), "forbidden_resources": forbidden}
}

func buildRoute(o Options) (map[string]any, *Error) {
	var route map[string]any
	if o.RouteJSON != "" {
		b, x := read(o.RouteJSON)
		if x != nil {
			return nil, usage(x.Error())
		}
		if json.Unmarshal(b, &route) != nil || route == nil {
			return nil, usage("invalid route JSON")
		}
		for _, c := range [][2]string{{"domain", o.Domain}, {"sensitivity", o.Sensitivity}, {"provider", o.Provider}} {
			if c[1] == "" {
				continue
			}
			if v, _ := route[c[0]].(string); v != c[1] {
				return nil, usage("--" + c[0] + " " + c[1] + " conflicts with --route-json")
			}
		}
	} else {
		route = defaultRoute(o)
	}
	if e := validateRoute(route, o.Query); e != nil {
		return nil, e
	}
	return route, nil
}

func routeList(route map[string]any, key string, allowed []string, least int) ([]string, *Error) {
	raw, ok := route[key].([]any)
	if !ok {
		return nil, usage("route " + key + " must be an array")
	}
	if len(raw) < least {
		return nil, usage("route " + key + " must not be empty")
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		s, ok := v.(string)
		if !ok {
			return nil, usage("route " + key + " entries must be strings")
		}
		if allowed != nil && !contains(allowed, s) {
			return nil, usage(fmt.Sprintf("route %s entry %q is not allowed", key, s))
		}
		if seen[s] {
			return nil, usage("route " + key + " entries must be unique")
		}
		seen[s] = true
		out = append(out, s)
	}
	return out, nil
}

// validateRoute enforces references/route-schema.json (ResearchRoute v2).
func validateRoute(route map[string]any, query string) *Error {
	for _, k := range sortedKeys(route) {
		if !contains(routeKeys, k) {
			return usage("route has unknown key " + k)
		}
	}
	for _, k := range routeKeys {
		if _, ok := route[k]; !ok {
			return usage("route is missing " + k)
		}
	}
	if v, ok := route["route_version"].(float64); !ok || v != 2 {
		return usage("route_version must be 2")
	}
	for _, k := range []string{"domain", "operation", "provider", "assurance", "scale", "sensitivity"} {
		s, _ := route[k].(string)
		if !contains(routeEnums[k], s) {
			return usage(fmt.Sprintf("route %s %q is not allowed", k, s))
		}
	}
	for _, k := range []string{"decision", "output"} {
		if s, _ := route[k].(string); s == "" {
			return usage("route " + k + " must be a non-empty string")
		}
	}
	if _, e := routeList(route, "methods", routeMethods, 1); e != nil {
		return e
	}
	effects, e := routeList(route, "allowed_effects", routeEffects, 0)
	if e != nil {
		return e
	}
	if _, e = routeList(route, "human_gates", routeGates, 0); e != nil {
		return e
	}
	if _, e = routeList(route, "forbidden_resources", nil, 0); e != nil {
		return e
	}
	subject, ok := route["subject"].(map[string]any)
	if !ok {
		return usage("route subject must be an object")
	}
	if q, _ := subject["query"].(string); q != query {
		return usage("route subject.query must equal --query")
	}
	if route["provider"] == "browser" && !contains(effects, "fetch") {
		return usage("a browser route requires fetch in allowed_effects")
	}
	switch route["domain"] {
	case "medical":
		return validateMedical(subject, effects)
	case "legal":
		return validateLegal(subject)
	}
	return nil
}

func validateMedical(subject map[string]any, effects []string) *Error {
	patient, ok := subject["patient"].(map[string]any)
	if !ok {
		return usage("medical route requires subject.patient and subject.issue")
	}
	kind, _ := patient["kind"].(string)
	if !contains(patientKinds, kind) {
		return usage("medical subject.patient.kind must be anonymous, self or other-identified")
	}
	if v, present := patient["history_available"]; present {
		if _, isBool := v.(bool); !isBool {
			return usage("subject.patient.history_available must be a boolean")
		}
	}
	if v, present := patient["history_source"]; present && v != nil {
		if _, isString := v.(string); !isString {
			return usage("subject.patient.history_source must be a string or null")
		}
	}
	if s, _ := subject["issue"].(string); s == "" {
		return usage("medical route requires a non-empty subject.issue")
	}
	if kind == "anonymous" && contains(effects, "load-medical-history") {
		return usage("an anonymous medical route may not grant load-medical-history")
	}
	return nil
}

func validateLegal(subject map[string]any) *Error {
	const need = "legal route requires subject.country, subject.area and subject.issue; pass them in --route-json"
	for _, k := range []string{"country", "area", "issue"} {
		if _, present := subject[k]; !present {
			return usage(need)
		}
	}
	if v := subject["country"]; v != nil {
		if s, isString := v.(string); !isString || !countryRE.MatchString(s) {
			return usage("legal subject.country must be an ISO alpha-2 code such as IN or US")
		}
	}
	if v := subject["area"]; v != nil {
		if s, isString := v.(string); !isString || !contains(legalAreas, s) {
			return usage("legal subject.area is not a recognised area")
		}
	}
	if s, _ := subject["issue"].(string); strings.TrimSpace(s) == "" {
		return usage(need)
	}
	return nil
}

// unavailableReasons names what a valid route asks for that this command does not do.
func unavailableReasons(route map[string]any) []string {
	var out []string
	if route["provider"] == "notebooklm" {
		out = append(out, "provider notebooklm needs a callable host adapter")
	}
	if op, _ := route["operation"].(string); op == "manage-corpus" || op == "generate-artifact" {
		out = append(out, "operation "+op+" is not implemented by legion research")
	}
	effects, _ := route["allowed_effects"].([]any)
	for _, e := range effects {
		name, _ := e.(string)
		switch name {
		case "upload-notebooklm", "create-artifact", "patch-sourced-draft", "spawn-worker":
			out = append(out, "effect "+name+" is not implemented by legion research")
		}
	}
	if route["domain"] == "medical" {
		subject, _ := route["subject"].(map[string]any)
		patient, _ := subject["patient"].(map[string]any)
		if kind, _ := patient["kind"].(string); kind == "self" || kind == "other-identified" {
			out = append(out, "a personal medical route (patient.kind "+kind+") needs the host's history approval")
		}
	}
	return out
}
