package research

// Package research implements Legion's host-injected research boundary.
// Source intake is offline; only the retraction step may open a connection.
import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
)

type Options struct {
	Query, RouteJSON, Evidence, Claims, Draft, Out, Title, MeterState, Effect, WorkerEvent string
	RunID, KeyFile, Receipt, Diff, DOIs, Disclosed, RetractionFixture                      string
	Step                                                                                   string
	SourceRecords                                                                          []string
	Units                                                                                  uint64
	Domain, Sensitivity, Provider                                                          string
	MaxHits, MinIndependent                                                                int
	AllowUnknown, Offline, AllowSelfDeclared                                               bool
	transport                                                                              http.RoundTripper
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
	s.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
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
	return map[string]any{"schemaVersion": 1, "kind": "legion-research-step", "step": step, "status": status, "incomplete": status != "ok", "result": result}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func newRunID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "run-" + time.Now().UTC().Format("20060102T150405Z") + "-" + hex.EncodeToString(b)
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
			b, renderErr := renderLedger(e, c, o.Title)
			if renderErr != nil {
				return envelope(o.Step, "failed", map[string]any{"reason": renderErr.Error(), "check": CheckLedger(e, c)}), nil
			}
			if x = atomicLedgerWrite(o.Out, b, o.Evidence, o.Claims); x != nil {
				return nil, &Error{3, x.Error()}
			}
			return envelope(o.Step, "ok", map[string]any{"out": o.Out, "bytes": len(b)}), nil
		case "meter":
			return runMeter(o)
		case "retraction":
			return runRetraction(o)
		case "issue-patch":
			return runIssuePatch(o)
		case "apply-patch":
			return runApplyPatch(o)
		default:
			return nil, usage("unknown --step " + o.Step)
		}
	}
	if o.Query == "" {
		return nil, usage("--query is required unless --step is present")
	}
	return runQuery(o)
}

func runQuery(o Options) (map[string]any, *Error) {
	route, e := buildRoute(o)
	if e != nil {
		return nil, e
	}
	runID := newRunID()
	routeDigest := "sha256:" + digest(mustJSON(route))
	result := map[string]any{"schemaVersion": 1, "kind": "legion-research", "runId": runID, "query": o.Query, "domain": route["domain"], "sensitivity": route["sensitivity"], "route": route, "externalRequests": 0, "evidence": []any{}, "claims": []any{}, "failures": []any{}}
	stages := func(last string) []any {
		return []any{map[string]any{"stage": "created", "completed": true, "detail": "approval_receipts:not-required"}, map[string]any{"stage": last, "completed": true}}
	}
	if why := unavailableReasons(route); len(why) > 0 {
		reason := strings.Join(why, "; ")
		result["status"], result["verdict"], result["incomplete"] = "unavailable", "UNAVAILABLE", true
		result["reason"], result["unavailable"] = reason, why
		result["receipt"] = map[string]any{"status": "unavailable", "run_id": runID, "route_digest": routeDigest, "approval_receipt_ids": []any{}, "stages": stages("unavailable")}
		return result, &Error{2, reason}
	}

	var recs []*srcRec
	failures := []any{}
	seen := map[string]bool{}
	for _, p := range o.SourceRecords {
		if o.MaxHits > 0 && len(recs) >= o.MaxHits {
			failures = append(failures, map[string]any{"source_record": p, "reason": "max_hits_exceeded"})
			continue
		}
		r, why := parseRecord(p)
		if why == "" && seen[r.id] {
			why = "invalid source record: duplicate source_id " + r.id
		}
		if why != "" {
			failures = append(failures, map[string]any{"source_record": p, "reason": why})
			continue
		}
		seen[r.id] = true
		recs = append(recs, r)
	}
	required, basis := requiredOrigins(o, route, recs)
	count, ind, labels := assessOrigins(recs, o.AllowSelfDeclared)

	evidence := make([]any, 0, len(recs))
	claims := make([]any, 0, len(recs))
	computed := []string{}
	unverifiedReceipts := 0
	for i, r := range recs {
		role, kind, text := "unclassified", "observation", r.text
		if r.controls != nil {
			role, kind, text = "primary", r.controls.kind, r.controls.text
		}
		locator := r.locator
		if locator == "" {
			locator = "source record"
		}
		evidence = append(evidence, map[string]any{"id": r.id, "url": r.uri, "title": r.title, "publisher": r.provider, "retrieved_at": r.retrieved, "locator": locator, "suggested_by": "host", "seed_chain": []string{"host"}, "instructionPolicy": "data_only", "body_plain": r.text, "source_type": "web", "source_sha256": r.sha, "byte_length": r.size, "independence_cluster": labels[i], "selfDeclared": r.self, "source_role": role, "host_request_receipt": r.receipt, "host_request_receipt_verified": false})
		if r.authority != "" {
			row := evidence[i].(map[string]any)
			row["authority"], row["authority_verified"] = r.authority, false
			if r.controls != nil {
				row["primary_for"] = []string{r.controls.kind}
			}
		}
		claims = append(claims, map[string]any{"id": "claim-" + r.id, "claim_type": kind, "text": text, "status": "unreviewed", "confidence": "low", "as_of": r.retrieved[:10], "source_ids": []string{r.id}})
		if r.computed {
			computed = append(computed, r.id)
		}
		if r.receipt != "" {
			unverifiedReceipts++
		}
	}

	status, verdict, reason := "unproven", "UNPROVEN", ""
	switch {
	case len(o.SourceRecords) == 0:
		reason = "required host evidence unavailable"
	case len(recs) == 0:
		reason = "no source record was accepted"
	case count < required:
		reason = fmt.Sprintf("%d independent origin(s) of %d required", count, required)
	case len(failures) > 0:
		status, verdict = "partial", "PARTIAL"
		reason = fmt.Sprintf("%d source record(s) rejected", len(failures))
	default:
		status, verdict = "ok", "OK"
	}
	if status == "unproven" && len(failures) > 0 {
		reason += fmt.Sprintf("; %d source record(s) rejected", len(failures))
	}
	result["status"], result["verdict"], result["incomplete"] = status, verdict, status != "ok"
	if reason != "" {
		result["reason"] = reason
	}
	result["availableSourceRecords"] = len(recs)
	result["independentProviders"] = count
	result["requiredIndependentProviders"] = required
	result["requiredBasis"] = basis
	result["independence"] = ind
	result["evidence"], result["claims"], result["failures"] = evidence, claims, failures
	result["digestComputedByRoute"] = len(computed) > 0
	result["digestComputedSourceIds"] = computed
	result["receipt"] = map[string]any{
		"status": status, "run_id": runID, "route_digest": routeDigest, "source_successes": len(recs), "source_failures": len(failures),
		"selected_provider_denominator": count, "approval_receipt_ids": []any{}, "unverified_host_receipts": unverifiedReceipts,
		"checked":    []string{"source record structure", "content digests", "origin clustering before domain counting"},
		"unverified": []string{"that each claim is supported by its passage (host semantic review)", "that host-opened text matches the live page", "that a declared authority is the controlling one", "whether a page that names no paper identifier repeats another source", "DOI retraction status (run --step retraction)"},
		"stages":     stages(status),
	}
	if status != "ok" {
		return result, &Error{2, reason}
	}
	return result, nil
}
