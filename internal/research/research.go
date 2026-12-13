package research

// Package research implements Legion's offline, host-injected research boundary.
// It never discovers providers or performs network I/O.
import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
)

type Options struct {
	Query, RouteJSON, Evidence, Claims, Draft, Out, Title, MeterState, Effect, WorkerEvent string
	Step                                                                                   string
	SourceRecords                                                                          []string
	Units                                                                                  uint64
	Domain, Sensitivity                                                                    string
	AllowUnknown, Offline                                                                  bool
}
type Error struct {
	Code    int
	Message string
}

func (e *Error) Error() string { return e.Message }
func usage(s string) *Error    { return &Error{4, s} }

func read(path string) ([]byte, error) {
	if path == "" {
		return nil, errors.New("path is required")
	}
	return os.ReadFile(path)
}
func jsonl(path string) ([]map[string]any, error) {
	b, e := read(path)
	if e != nil {
		return nil, e
	}
	var out []map[string]any
	s := bufio.NewScanner(strings.NewReader(string(b)))
	line := 0
	for s.Scan() {
		line++
		if strings.TrimSpace(s.Text()) == "" {
			continue
		}
		var v map[string]any
		if e := json.Unmarshal(s.Bytes(), &v); e != nil {
			return nil, fmt.Errorf("%s:%d: invalid JSON: %w", path, line, e)
		}
		out = append(out, v)
	}
	return out, s.Err()
}
func envelope(step, status string, result any) map[string]any {
	return map[string]any{"schemaVersion": 1, "kind": "rightkit-research-step", "step": step, "status": status, "incomplete": status != "ok", "result": result}
}

func CheckLedger(evidence, claims []map[string]any) map[string]any {
	ids := map[string]bool{}
	ev := make([]any, 0, len(evidence))
	ok := true
	for _, r := range evidence {
		id, _ := r["id"].(string)
		reasons := []string{}
		if id == "" || ids[id] {
			reasons = append(reasons, "missing or duplicate id")
		}
		if id != "" {
			ids[id] = true
		}
		for _, k := range []string{"url", "publisher", "retrieved_at", "locator", "suggested_by", "seed_chain"} {
			if r[k] == nil || r[k] == "" {
				reasons = append(reasons, "missing "+k)
			}
		}
		if r["instructionPolicy"] != "data_only" {
			reasons = append(reasons, "instructionPolicy must be data_only")
		}
		passage := false
		for _, k := range []string{"quote_or_paraphrase", "evidence_text", "body_plain", "located_text"} {
			if s, _ := r[k].(string); strings.TrimSpace(s) != "" {
				passage = true
			}
		}
		if !passage {
			reasons = append(reasons, "missing opened passage text")
		}
		status := "ok"
		if len(reasons) > 0 {
			status = "block"
			ok = false
		}
		ev = append(ev, map[string]any{"id": id, "verdict": status, "reasons": reasons})
	}
	cls := make([]any, 0, len(claims))
	for _, r := range claims {
		id, _ := r["id"].(string)
		reasons := []string{}
		if id == "" {
			reasons = append(reasons, "missing id")
		}
		refs := []any{}
		switch raw := r["source_ids"].(type) {
		case []any:
			refs = raw
		case []string:
			for _, value := range raw {
				refs = append(refs, value)
			}
		}
		if len(refs) == 0 {
			reasons = append(reasons, "missing source_ids")
		}
		for _, ref := range refs {
			sourceID, _ := ref.(string)
			if !ids[sourceID] {
				reasons = append(reasons, "source id not found: "+sourceID)
			}
		}
		status := "ok"
		if len(reasons) > 0 {
			status = "block"
			ok = false
		}
		cls = append(cls, map[string]any{"id": id, "verdict": status, "reasons": reasons})
	}
	return map[string]any{"overall_ok": ok, "evidence": ev, "claims": cls, "clusters": []any{}, "evidence_verdicts": ev, "verdicts": cls, "views": map[string]any{}}
}

func citecheck(draft string, evidence []map[string]any) map[string]any {
	missing := []string{}
	known := map[string]bool{}
	for _, r := range evidence {
		id, _ := r["id"].(string)
		if id != "" {
			known[id] = true
		}
		if id != "" && !strings.Contains(draft, "["+id+"]") && !strings.Contains(draft, "[+"+id+"]") {
			missing = append(missing, id)
		}
	}
	unknown := []string{}
	for _, match := range regexp.MustCompile(`\[\+?([A-Za-z0-9_.:-]+)\]`).FindAllStringSubmatch(draft, -1) {
		if !known[match[1]] {
			unknown = append(unknown, match[1])
		}
	}
	return map[string]any{"ok": len(missing) == 0 && len(unknown) == 0, "missing": missing, "unknown": unknown}
}

func Run(o Options) (map[string]any, *Error) {
	if o.Step != "" {
		switch o.Step {
		case "ledger-check":
			e, x := jsonl(o.Evidence)
			if x != nil {
				return nil, usage(x.Error())
			}
			c, x := jsonl(o.Claims)
			if x != nil {
				return nil, usage(x.Error())
			}
			r := CheckLedger(e, c)
			st := "failed"
			if r["overall_ok"] == true {
				st = "ok"
			}
			return envelope(o.Step, st, r), nil
		case "citecheck":
			b, x := read(o.Draft)
			if x != nil {
				return nil, usage(x.Error())
			}
			e, x := jsonl(o.Evidence)
			if x != nil {
				return nil, usage(x.Error())
			}
			r := citecheck(string(b), e)
			st := "failed"
			if r["ok"] == true {
				st = "ok"
			}
			return envelope(o.Step, st, r), nil
		case "ledger-render":
			e, x := jsonl(o.Evidence)
			if x != nil {
				return nil, usage(x.Error())
			}
			c, x := jsonl(o.Claims)
			if x != nil {
				return nil, usage(x.Error())
			}
			if o.Out == "" {
				return nil, usage("--out is required for this --step")
			}
			checked := CheckLedger(e, c)
			if checked["overall_ok"] != true {
				return envelope(o.Step, "failed", map[string]any{"reason": "ledger validation failed", "check": checked}), nil
			}
			var b strings.Builder
			title := o.Title
			if title == "" {
				title = "Research brief"
			}
			fmt.Fprintf(&b, "# %s\n\n", title)
			for _, r := range c {
				if id, _ := r["id"].(string); id != "" {
					fmt.Fprintf(&b, "- %s\n", id)
				}
			}
			if x = os.WriteFile(o.Out, []byte(b.String()), 0600); x != nil {
				return nil, &Error{3, x.Error()}
			}
			_ = e
			return envelope(o.Step, "ok", map[string]any{"out": o.Out, "bytes": b.Len()}), nil
		case "meter", "retraction", "issue-patch", "apply-patch":
			// These effects require host capabilities absent from this package. Keep
			// the step addressable, typed & denied rather than silently emulating it.
			return envelope(o.Step, "failed", map[string]any{"reason": "host capability unavailable", "incomplete": true}), &Error{2, o.Step + " requires an unavailable host capability"}
		default:
			return nil, usage("unknown --step " + o.Step)
		}
	}
	if o.Query == "" {
		return nil, usage("--query is required unless --step is present")
	}
	route := map[string]any{"route_version": 2, "domain": "general", "operation": "discover", "methods": []string{"web"}, "provider": "local-corpus", "assurance": "standard", "scale": "focused", "subject": map[string]any{"query": o.Query}, "sensitivity": "public", "decision": "", "output": "", "allowed_effects": []string{"read-local", "extract", "synthesize", "citecheck"}, "human_gates": []string{}, "forbidden_resources": []string{"network", "secrets"}}
	if o.RouteJSON != "" {
		b, x := read(o.RouteJSON)
		if x != nil {
			return nil, usage(x.Error())
		}
		if x = json.Unmarshal(b, &route); x != nil {
			return nil, usage("invalid route JSON")
		}
		subject, _ := route["subject"].(map[string]any)
		q, _ := subject["query"].(string)
		if q != o.Query {
			return nil, usage("route subject.query must equal --query")
		}
		provider, _ := route["provider"].(string)
		if provider != "local-corpus" && provider != "browser" {
			return nil, usage("route provider is unavailable to host-injected research")
		}
		if effects, _ := route["allowed_effects"].([]any); len(effects) > 0 {
			for _, effect := range effects {
				name, _ := effect.(string)
				if name == "upload-notebooklm" || name == "create-artifact" || name == "patch-sourced-draft" || name == "spawn-worker" {
					return nil, usage("route requests denied effect: " + name)
				}
			}
		}
	}
	var evidence, claims []any
	providers := map[string]bool{}
	for _, p := range o.SourceRecords {
		b, x := read(p)
		if x != nil {
			return nil, &Error{3, x.Error()}
		}
		var r map[string]any
		if x = json.Unmarshal(b, &r); x != nil {
			return nil, usage("invalid source record")
		}
		text, textOK := r["text"].(string)
		uri, uriOK := r["uri"].(string)
		if !textOK || strings.TrimSpace(text) == "" || !uriOK || strings.TrimSpace(uri) == "" {
			return nil, usage("source record requires text and uri")
		}
		id, _ := r["source_id"].(string)
		if id == "" {
			return nil, usage("source record requires source_id")
		}
		provider, providerOK := r["provider"].(string)
		if !providerOK || strings.TrimSpace(provider) == "" {
			return nil, usage("source record requires provider")
		}
		providers[provider] = true
		evidence = append(evidence, map[string]any{"id": id, "url": uri, "publisher": provider, "retrieved_at": r["retrieved_at"], "locator": "source record", "suggested_by": "host", "seed_chain": []string{"host"}, "instructionPolicy": "data_only", "body_plain": text, "source_type": "web"})
		claims = append(claims, map[string]any{"id": "claim-" + id, "claim_type": "observation", "text": text, "confidence": "low", "source_ids": []string{id}})
	}
	if len(o.SourceRecords) == 0 {
		return map[string]any{"schemaVersion": 1, "kind": "rightkit-research", "status": "unproven", "verdict": "UNPROVEN", "incomplete": true, "query": o.Query, "route": route, "availableSourceRecords": 0, "independentProviders": 0, "requiredIndependentProviders": 2, "externalRequests": 0, "evidence": []any{}, "claims": []any{}, "receipt": map[string]any{"status": "unproven", "source_successes": 0, "selected_provider_denominator": 1, "stages": []any{map[string]any{"stage": "created", "completed": true, "detail": "approval_receipts:not-required"}, map[string]any{"stage": "unproven", "completed": true}}}}, &Error{2, "required host evidence unavailable"}
	}
	// Host-injected records are useful evidence, but this boundary cannot verify
	// provider independence or bind host request receipts. Keep result explicit.
	return map[string]any{"schemaVersion": 1, "kind": "rightkit-research", "status": "unproven", "verdict": "UNPROVEN", "incomplete": true, "query": o.Query, "route": route, "availableSourceRecords": len(o.SourceRecords), "independentProviders": len(providers), "requiredIndependentProviders": 2, "externalRequests": 0, "evidence": evidence, "claims": claims, "reason": "offline host evidence lacks independently verified provider receipts", "receipt": map[string]any{"status": "unproven", "source_successes": len(o.SourceRecords), "selected_provider_denominator": len(providers), "approval_receipt_ids": []any{}, "stages": []any{map[string]any{"stage": "created", "completed": true, "detail": "approval_receipts:not-required"}, map[string]any{"stage": "unproven", "completed": true}}}}, &Error{2, "independently verified provider receipts unavailable"}
}
