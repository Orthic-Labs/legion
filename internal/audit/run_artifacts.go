package audit

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ProviderOutcome is one settled provider. Result is a native ProviderResult
// wire object (see NewProviderResult).
type ProviderOutcome struct {
	ID       string
	Outcome  string // finished | failed
	Attempts int
	Result   map[string]any
}

// ResultFinding is one finding a deterministic provider reports. Location is
// "path:line" and must name a path inside the provider's frozen denominator.
type ResultFinding struct {
	ID, Severity, Title, Message, Location string
	Evidence                               map[string]any
}

// NewProviderResult builds a Rust-compatible ProviderResult object. A nil
// coverage serialises as null: no coverage is claimed.
func NewProviderResult(id string, required bool, status string, complete bool, gaps []string, coverage map[string]any, details map[string]any) map[string]any {
	if gaps == nil {
		gaps = []string{}
	}
	if details == nil {
		details = map[string]any{}
	}
	var cov any
	if coverage != nil {
		cov = coverage
	}
	return map[string]any{
		"schema_version": 1, "provider": id, "applicable": true, "required": required,
		"status": status, "complete": complete, "coverage": cov, "findings": []any{},
		"coverage_gaps": gaps, "degradation": []string{}, "details": details,
	}
}

// AttachFindings records deterministic findings, with the evidence and
// locations the verdict reconstruction demands for each of them.
func AttachFindings(result map[string]any, findings []ResultFinding) {
	refs := []any{}
	details, _ := result["details"].(map[string]any)
	evidence, locations, titles, messages := map[string]any{}, map[string]any{}, map[string]any{}, map[string]any{}
	for _, f := range findings {
		refs = append(refs, map[string]any{"id": f.ID, "severity": f.Severity})
		ev := f.Evidence
		if ev == nil {
			ev = map[string]any{"message": f.Message}
		}
		evidence[f.ID], locations[f.ID] = ev, []any{f.Location}
		titles[f.ID], messages[f.ID] = f.Title, f.Message
	}
	result["findings"] = refs
	details["findingEvidence"], details["findingLocations"] = evidence, locations
	details["findingTitles"], details["findingMessages"] = titles, messages
}

// UnavailableProviderResult settles a provider the Go build cannot execute.
func UnavailableProviderResult(p PlannedProvider) ProviderOutcome {
	gap := "provider-execution-unavailable:" + p.ID
	result := NewProviderResult(p.ID, p.Required, "failed", false, []string{gap}, nil, map[string]any{"executionState": "no-native-executor"})
	return ProviderOutcome{ID: p.ID, Outcome: "failed", Attempts: 0, Result: result}
}

// PendingHostProviderResult settles a reasoning lens that needs a host-run
// model call; it never counts as examined.
func PendingHostProviderResult(p PlannedProvider) ProviderOutcome {
	gap := "reasoning-lens-pending-host:" + p.ID
	result := NewProviderResult(p.ID, p.Required, "partial", false, []string{gap}, nil, map[string]any{"executionState": "pending-host", "denominatorDigest": p.DenominatorDigest, "denominatorCount": p.DenominatorCount})
	return ProviderOutcome{ID: p.ID, Outcome: "finished", Attempts: 0, Result: result}
}

// RunOptions carries report-level facts the writer cannot derive itself.
type RunOptions struct {
	ExtraGaps []string
	Scope     any
	Now       time.Time
}

// RunSummary is what a completed run wrote.
type RunSummary struct {
	Dir            string
	Status         string
	Gaps           []string
	FindingCount   int
	CompleteCount  int
	ProviderCount  int
	PendingLenses  []string
	PlanDigest     string
	PlanSignature  string
	ReportDigest   string
	KeyPath        string
	CoverageMode   string
	QualityGate    string
	Executed       []string
	Unavailable    []string
	PendingHost    []string
	ArtifactPaths  map[string]string
	JournalSealed  map[string]any
	FilteredRun    bool
	ApplicableIDs  []string
	SelectedIDs    []string
	ExcludedIDs    []string
	RequestedLimit map[string]any
}

var runArtifactNames = []string{"plan.json", "facts.json", "report.json", "report.sarif", "execution.json", "events.jsonl", "events.head.json", "journal-anchor.json", "inventory.json", "provider-receipts"}

// PlanOnlyArtifacts seals a plan without executing it: only the signed plan and
// the inventory it binds are written, and the per-run key is placed in host
// custody, never in the run directory.
func PlanOnlyArtifacts(dir string, plan *NativePlan) (string, error) {
	if err := prepareRunDir(dir); err != nil {
		return "", err
	}
	keyPath, err := PersistPlanKey(plan.Key, plan.RunID, plan.Sealed.Digest)
	if err != nil {
		return "", err
	}
	if err := writeRunFile(dir, "inventory.json", plan.Inventory); err != nil {
		return keyPath, err
	}
	return keyPath, writeRunFile(dir, "plan.json", plan.Sealed.Raw)
}

func prepareRunDir(dir string) error {
	if !filepath.IsAbs(dir) {
		return errors.New("run directory must be absolute")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, name := range runArtifactNames {
		if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
			return fmt.Errorf("run directory already holds %s; choose a new --out directory", name)
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func writeRunFile(dir, name string, data []byte) error {
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, werr := f.Write(data)
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	return cerr
}

func resultComplete(r map[string]any) bool {
	status, _ := r["status"].(string)
	return r["complete"] == true && (status == "complete" || status == "ok")
}

func checkStatus(result map[string]any) string {
	switch result["status"] {
	case "complete", "ok":
		if result["complete"] == true {
			return "pass"
		}
		return "partial"
	case "failed":
		return "fail"
	case "cancelled":
		return "skipped"
	}
	return "partial"
}

// WriteNativeRun settles every planned provider, writes the signed journal and
// provider receipts and then the plan, facts, execution and report artifacts
// that `legion audit verify` and `legion report` read. The key is persisted first so
// a later verify can authenticate the plan; the run never carries key material.
func WriteNativeRun(dir string, plan *NativePlan, outcomes []ProviderOutcome, opts RunOptions) (*RunSummary, error) {
	if len(outcomes) != len(plan.Providers) {
		return nil, errors.New("every planned provider needs exactly one outcome")
	}
	// Round-trip every result through JSON so the in-process view is exactly
	// what verification later decodes.
	normalized := make([]ProviderOutcome, len(outcomes))
	for i, o := range outcomes {
		raw, err := json.Marshal(o.Result)
		if err != nil {
			return nil, fmt.Errorf("provider %s result is not encodable: %w", o.ID, err)
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		var m map[string]any
		if err := dec.Decode(&m); err != nil {
			return nil, err
		}
		o.Result = m
		normalized[i] = o
	}
	outcomes = normalized
	for i, p := range plan.Providers {
		if outcomes[i].ID != p.ID || outcomes[i].Result == nil || outcomes[i].Result["provider"] != p.ID || outcomes[i].Result["required"] != p.Required {
			return nil, fmt.Errorf("outcome %d does not match planned provider %s", i, p.ID)
		}
		if outcomes[i].Outcome != "finished" && outcomes[i].Outcome != "failed" {
			return nil, fmt.Errorf("outcome %s is not supported", outcomes[i].Outcome)
		}
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	if err := prepareRunDir(dir); err != nil {
		return nil, err
	}
	keyPath, err := PersistPlanKey(plan.Key, plan.RunID, plan.Sealed.Digest)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(dir, storedReceiptDir), 0o755); err != nil {
		return nil, err
	}
	if err := writeRunFile(dir, "inventory.json", plan.Inventory); err != nil {
		return nil, err
	}
	if err := writeRunFile(dir, "plan.json", plan.Sealed.Raw); err != nil {
		return nil, err
	}
	planDigest := plan.Sealed.Digest
	journal := &journalBuilder{plan: planDigest, now: now}
	journal.add("plan_frozen", "plan", planDigest)
	rows := make([]any, len(outcomes))
	for i, o := range outcomes {
		row := map[string]any{"provider": o.ID, "skipped": false, "result": o.Result}
		rows[i] = row
		receiptDigest, err := writeProviderReceipt(dir, plan.Key, planDigest, o, row)
		if err != nil {
			return nil, err
		}
		journal.add("provider_started", o.ID, planDigest)
		if o.Outcome == "failed" {
			journal.add("provider_failed", o.ID, receiptDigest)
		} else {
			journal.add("provider_finished", o.ID, receiptDigest)
		}
	}
	sealedAt := journal.last()
	view := summarizeOutcomes(plan, outcomes)
	gaps := append(append([]string{}, view.gaps...), opts.ExtraGaps...)
	gaps = sortedUnique(gaps)
	findings := []any{}
	for i, o := range outcomes {
		refs, _ := o.Result["findings"].([]any)
		for _, raw := range refs {
			ref, _ := raw.(map[string]any)
			rebuilt, err := reconstructedFinding(plan.Providers[i].ID, ref, o.Result)
			if err != nil {
				return nil, err
			}
			findings = append(findings, rebuilt)
		}
	}
	status := "clean"
	switch {
	case len(findings) > 0:
		status = "findings"
	case len(gaps) > 0:
		status = "incomplete"
	}
	coverageMode := "sampled"
	if plan.Request.Coverage == "exhaustive" {
		coverageMode = "exhaustive"
	}
	quality := "unproven"
	if status == "clean" {
		quality = "sampled"
		if coverageMode == "exhaustive" {
			quality = "proven"
		}
	}
	policyRaw, _ := json.Marshal(NativeExecutionPolicy)
	policyIdentity, _ := canonicalResultDigest(policyRaw)
	pendingClaims := []any{}
	for _, id := range view.pendingHost {
		pendingClaims = append(pendingClaims, map[string]any{"provider": id, "status": "pending-host"})
	}
	filtered := len(plan.Request.Only) > 0 || len(plan.Request.Skip) > 0
	excludedApplicable := []string{}
	for _, id := range plan.Applicable {
		if !containsText(plan.Selected, id) {
			excludedApplicable = append(excludedApplicable, id)
		}
	}
	execution := map[string]any{
		"schemaVersion": 1, "kind": "audit-execution",
		"planDigest": planDigest, "planSignature": plan.Sealed.Signature,
		"generation": plan.Generation, "inventoryDigest": plan.InventoryDigest,
		"plannedProviders": view.ids, "results": rows,
		"selectedLenses": view.lenses, "selectedReasoningLenses": view.lenses,
		"pendingHost": view.pendingHost, "coverageNotes": view.notes, "gaps": view.gaps,
		"deterministicLensTags": map[string]any{},
		"executionPolicy":       NativeExecutionPolicy, "executionPolicyIdentity": policyIdentity,
	}
	claims := map[string]any{
		"selectedLenses": view.lenses, "selectedReasoningLenses": view.lenses,
		"executionPolicy": NativeExecutionPolicy, "executionPolicyIdentity": policyIdentity,
		"deterministicLensTagCounts": map[string]any{}, "plannedProviders": view.ids,
		"inventoryGeneration": plan.Generation, "inventoryDigest": plan.InventoryDigest,
		"planDigest": planDigest, "planSignature": plan.Sealed.Signature,
		"reasoningLensesPending": pendingClaims, "reasoningLensesRan": []string{}, "lensesRan": []string{},
		"executedProviderCount": len(view.ids), "completeProviderCount": view.complete,
		"coverageNotes": view.notes, "resultCount": len(rows), "findingCount": len(findings),
		"signingAuthority": "same-user", "coverageMode": coverageMode, "coverageRequested": plan.Request.Coverage,
		"auditStatus": status, "qualityGate": quality, "profile": plan.Request.Profile,
		"lensWork": []any{}, "lensCoverage": view.lensCoverage,
		"journalSealedAt":     map[string]any{"sequence": sealedAt.Sequence, "digest": sealedAt.Digest},
		"applicableProviders": plan.Applicable, "selectedApplicableProviders": plan.Selected,
		"excludedApplicableProviders": excludedApplicable,
		"requestedFilters":            map[string]any{"only": nonNil(plan.Request.Only), "skip": nonNil(plan.Request.Skip)},
		"planComplete":                true, "fullScope": !filtered,
		"providerCoverage":  map[string]any{"executed": view.executed, "unavailable": view.unavailable, "pendingHost": view.pendingHost},
		"excludedProviders": plan.Excluded, "scope": opts.Scope, "gaps": gaps,
	}
	report := map[string]any{
		"schema_version": 1, "report_id": "audit-" + planDigest[7:23], "kind": "legion-audit",
		"status": status, "findings": findings, "gaps": gaps, "claims": claims,
		"targets": []string{plan.Repository}, "generatedAt": now.UTC().Format(time.RFC3339),
	}
	reportRaw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return nil, err
	}
	reportRaw = append(reportRaw, '\n')
	reportDigest := bytesDigest(reportRaw)
	journal.add("report_finalized", "report", reportDigest)
	if err := journal.write(dir, plan.Key); err != nil {
		return nil, err
	}
	checks, reconciled := []any{}, []any{}
	for i, o := range outcomes {
		s := checkStatus(o.Result)
		checks = append(checks, map[string]any{"check": o.ID, "status": s, "required": plan.Providers[i].Required, "complete": resultComplete(o.Result)})
		reconciled = append(reconciled, map[string]any{"provider": o.ID, "status": s, "complete": resultComplete(o.Result)})
	}
	facts := map[string]any{
		"schemaVersion": 1, "kind": "audit-facts", "workspace": plan.Repository, "generatedAt": now.UTC().Format(time.RFC3339),
		"plan": json.RawMessage(plan.Sealed.Raw), "checks": checks, "scope": opts.Scope,
		"inventory":               map[string]any{"digest": plan.InventoryDigest, "generation": plan.Generation},
		"provider_reconciliation": map[string]any{"providerResults": reconciled, "plannedProviders": view.ids},
	}
	for name, doc := range map[string]any{"execution.json": execution, "facts.json": facts} {
		raw, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			return nil, err
		}
		if err := writeRunFile(dir, name, append(raw, '\n')); err != nil {
			return nil, err
		}
	}
	if err := writeRunFile(dir, "report.json", reportRaw); err != nil {
		return nil, err
	}
	sarif, err := nativeSARIF(report)
	if err != nil {
		return nil, err
	}
	if err := writeRunFile(dir, "report.sarif", sarif); err != nil {
		return nil, err
	}
	paths := map[string]string{}
	for _, name := range []string{"plan.json", "facts.json", "execution.json", "report.json", "report.sarif", "events.jsonl", "inventory.json"} {
		paths[name] = filepath.Join(dir, name)
	}
	return &RunSummary{
		Dir: dir, Status: status, Gaps: gaps, FindingCount: len(findings), CompleteCount: view.complete, ProviderCount: len(view.ids),
		PendingLenses: view.lenses, PlanDigest: planDigest, PlanSignature: plan.Sealed.Signature, ReportDigest: reportDigest, KeyPath: keyPath,
		CoverageMode: coverageMode, QualityGate: quality, Executed: view.executed, Unavailable: view.unavailable, PendingHost: view.pendingHost,
		ArtifactPaths: paths, JournalSealed: map[string]any{"sequence": sealedAt.Sequence, "digest": sealedAt.Digest},
		FilteredRun: filtered, ApplicableIDs: plan.Applicable, SelectedIDs: plan.Selected, ExcludedIDs: excludedApplicable,
	}, nil
}

func nonNil(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func sortedUnique(in []string) []string {
	set := map[string]bool{}
	for _, s := range in {
		if s != "" {
			set[s] = true
		}
	}
	return sortedSet(set)
}

type outcomeView struct {
	ids, lenses, pendingHost, executed, unavailable, gaps, notes []string
	complete                                                     int
	lensCoverage                                                 []any
}

// summarizeOutcomes derives the gap set the way ReconstructVerdict does, so the
// stored claims agree with what `legion audit verify` recomputes.
func summarizeOutcomes(plan *NativePlan, outcomes []ProviderOutcome) outcomeView {
	v := outcomeView{ids: []string{}, lenses: []string{}, pendingHost: []string{}, executed: []string{}, unavailable: []string{}, lensCoverage: []any{}}
	gaps := map[string]bool{}
	notes := map[string]bool{}
	lensSet := map[string]bool{}
	for i, o := range outcomes {
		p := plan.Providers[i]
		v.ids = append(v.ids, o.ID)
		if resultComplete(o.Result) {
			v.complete++
		} else if o.Result["required"] == true && o.Result["applicable"] == true {
			gaps["provider-incomplete:"+o.ID] = true
		}
		switch {
		case p.PendingHost:
			v.pendingHost = append(v.pendingHost, o.ID)
			if p.Lens != "" {
				lensSet[p.Lens] = true
			}
			v.lensCoverage = append(v.lensCoverage, map[string]any{"provider": o.ID, "lens": p.Lens, "denominatorDigest": p.DenominatorDigest, "denominatorCount": p.DenominatorCount, "examined": 0, "status": "pending-host"})
		case o.Attempts > 0:
			v.executed = append(v.executed, o.ID)
		case !p.Executable:
			v.unavailable = append(v.unavailable, o.ID)
		}
		if axis := map[string]string{"reasoning.correctness": "spec", "reasoning.ai-slop": "standards"}[o.ID]; axis != "" {
			gaps["semantic-review-unproven:"+axis] = true
		}
		for _, gap := range resultGapList(o.Result["coverage_gaps"]) {
			gaps[gap] = true
		}
		details, _ := o.Result["details"].(map[string]any)
		if state, _ := nestedString(details, "availability", "state"); state == "unavailable" {
			if reason, ok := nestedString(details, "availability", "reason"); ok {
				notes["unavailable:"+o.ID+":"+reason] = true
			}
		}
		if o.Result["applicable"] == false && details["notApplicableReason"] == "host-declaration-absent" {
			if o.ID == "governance.capability-ownership" {
				notes["ownership-scan-unavailable:no host scan command in a release build"] = true
			} else {
				notes["host-declaration-absent:"+o.ID] = true
			}
		}
		for _, reason := range resultGapList(o.Result["degradation"]) {
			if o.ID == "governance.capability-ownership" && o.Result["required"] == false {
				notes["ownership-scan-degraded:"+reason] = true
			} else {
				gaps["provider-degradation:"+o.ID+":"+reason] = true
			}
		}
	}
	for lens := range lensSet {
		v.lenses = append(v.lenses, lens)
		gaps["reasoning-lens-pending:"+lens] = true
	}
	sort.Strings(v.lenses)
	v.gaps = sortedSet(gaps)
	v.notes = sortedSet(notes)
	return v
}

// resultGapList reads coverage_gaps whether it is held as []string (built in
// process) or []any (decoded from JSON).
func resultGapList(v any) []string {
	switch list := v.(type) {
	case []string:
		return list
	case []any:
		return stringSlice(list)
	}
	return nil
}

func writeProviderReceipt(dir string, key []byte, planDigest string, o ProviderOutcome, row map[string]any) (string, error) {
	if !plainStoredProvider(o.ID) {
		return "", fmt.Errorf("provider id %q cannot name a receipt file", o.ID)
	}
	body := map[string]any{"format": storedReceiptFormat, "provider": o.ID, "planDigest": planDigest, "outcome": o.Outcome, "attempts": o.Attempts, "execution": row}
	bodyRaw, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	digest, err := canonicalResultDigest(bodyRaw)
	if err != nil {
		return "", err
	}
	signedRaw, _ := json.Marshal(map[string]string{"digest": digest, "planDigest": planDigest, "provider": o.ID})
	signed, err := canonicalResultJSON(signedRaw)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(storedReceiptDomain))
	_, _ = mac.Write(signed)
	envelope, err := json.MarshalIndent(map[string]any{"body": json.RawMessage(bodyRaw), "digest": digest, "signature": "hmac-sha256:" + hex.EncodeToString(mac.Sum(nil))}, "", "  ")
	if err != nil {
		return "", err
	}
	return digest, writeRunFile(filepath.Join(dir, storedReceiptDir), o.ID+".json", append(envelope, '\n'))
}

type journalBuilder struct {
	plan   string
	now    time.Time
	events []journalEvent
}

func (j *journalBuilder) add(kind, subject, payload string) {
	e := journalEvent{Sequence: uint64(len(j.events) + 1), PlanDigest: j.plan, Kind: kind, Subject: subject, PayloadDigest: payload, At: uint64(j.now.UnixMilli()) + uint64(len(j.events))}
	if len(j.events) > 0 {
		prev := j.events[len(j.events)-1].Digest
		e.PreviousDigest = &prev
	}
	e.Digest = eventDigest(e)
	j.events = append(j.events, e)
}

func (j *journalBuilder) last() journalEvent { return j.events[len(j.events)-1] }

func (j *journalBuilder) write(dir string, key []byte) error {
	var lines strings.Builder
	for _, e := range j.events {
		line, err := json.Marshal(map[string]any{"sequence": e.Sequence, "previousDigest": e.PreviousDigest, "digest": e.Digest, "planDigest": e.PlanDigest, "kind": e.Kind, "subject": e.Subject, "payloadDigest": e.PayloadDigest, "at": e.At})
		if err != nil {
			return err
		}
		lines.Write(line)
		lines.WriteByte('\n')
	}
	if err := writeRunFile(dir, "events.jsonl", []byte(lines.String())); err != nil {
		return err
	}
	head := j.last()
	headRaw, _ := json.Marshal(map[string]any{"planDigest": j.plan, "sequence": head.Sequence, "digest": head.Digest, "finalized": true})
	if err := writeRunFile(dir, "events.head.json", append(headRaw, '\n')); err != nil {
		return err
	}
	signed, _ := json.Marshal(map[string]any{"digest": head.Digest, "effectivePlanDigest": j.plan, "format": "audit-journal-anchor/v1", "planDigest": j.plan, "sequence": head.Sequence})
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte("legion-audit-journal-anchor-v1\x00"))
	_, _ = mac.Write(signed)
	anchor, _ := json.Marshal(map[string]any{"format": "audit-journal-anchor/v1", "planDigest": j.plan, "effectivePlanDigest": j.plan, "sequence": head.Sequence, "digest": head.Digest, "signature": "hmac-sha256:" + hex.EncodeToString(mac.Sum(nil))})
	return writeRunFile(dir, "journal-anchor.json", append(anchor, '\n'))
}

func nativeSARIF(report map[string]any) ([]byte, error) {
	results, rules := []any{}, []any{}
	items, _ := report["findings"].([]any)
	for _, raw := range items {
		f, _ := raw.(map[string]any)
		id, _ := f["id"].(string)
		sev, _ := f["severity"].(string)
		msg, _ := f["message"].(string)
		title, _ := f["title"].(string)
		level := "note"
		switch sev {
		case "critical", "high", "error":
			level = "error"
		case "medium", "warning", "warn":
			level = "warning"
		}
		locations := []any{}
		if list, ok := f["locations"].([]string); ok {
			for _, loc := range list {
				path, line := loc, 1
				if pos := strings.LastIndexByte(loc, ':'); pos > 0 {
					if n, err := fmt.Sscanf(loc[pos+1:], "%d", &line); err == nil && n == 1 {
						path = loc[:pos]
					}
				}
				locations = append(locations, map[string]any{"physicalLocation": map[string]any{"artifactLocation": map[string]any{"uri": strings.ReplaceAll(path, "\\", "/")}, "region": map[string]any{"startLine": line}}})
			}
		}
		rules = append(rules, map[string]any{"id": id, "name": title, "shortDescription": map[string]any{"text": msg}})
		results = append(results, map[string]any{"ruleId": id, "level": level, "message": map[string]any{"text": msg}, "locations": locations})
	}
	doc := map[string]any{"$schema": "https://json.schemastore.org/sarif-2.1.0.json", "version": "2.1.0", "runs": []any{map[string]any{
		"tool": map[string]any{"driver": map[string]any{"name": "Legion Audit", "rules": rules}}, "results": results,
		"properties": map[string]any{"status": report["status"], "gaps": report["gaps"]},
	}}}
	raw, err := json.MarshalIndent(doc, "", "  ")
	return append(raw, '\n'), err
}
