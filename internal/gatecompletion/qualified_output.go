package gatecompletion

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var qualifiedHex = regexp.MustCompile(`^[0-9a-f]{64}$`)
var qualifiedID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)
var qualifiedNativeID = regexp.MustCompile(`^[0-9]{20}-[0-9a-f]{6}$`)
var qualifiedRef = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)*$`)
var qualifiedStep = regexp.MustCompile(`^build:[1-9][0-9]*$`)

func qsha(raw []byte) string { h := sha256.Sum256(raw); return hex.EncodeToString(h[:]) }

// QualificationContractDigest is the existing canonical tagged envelope shared
// by the coordinator producer and retained-request verifier. It works on the
// exact original contract JSON, not a generic map re-encoding.
func QualificationContractDigest(raw []byte) (string, error) {
	var contract map[string]any
	if decodeQualifiedObject(raw, &contract) != nil {
		return "", fmt.Errorf("invalid qualification contract JSON")
	}
	envelope, err := json.Marshal(struct {
		Schema string          `json:"schema"`
		Value  json.RawMessage `json:"value"`
	}{"arcane.gate-qualification/1", raw})
	if err != nil {
		return "", err
	}
	return "sha256:" + qsha(envelope), nil
}

// Decode exactly one JSON object, rejecting duplicate keys recursively,
// trailing values and excessive depth. Used only for the new typed route.
func decodeQualifiedObject(raw []byte, out *map[string]any) error {
	if len(raw) == 0 || len(raw) > 64<<20 {
		return fmt.Errorf("invalid qualified JSON size")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var scan func(int) error
	scan = func(depth int) error {
		if depth > 64 {
			return fmt.Errorf("qualified JSON too deeply nested")
		}
		token, err := d.Token()
		if err != nil {
			return err
		}
		switch token {
		case json.Delim('{'):
			seen := map[string]bool{}
			for d.More() {
				k, e := d.Token()
				if e != nil {
					return e
				}
				key, ok := k.(string)
				key = strings.ToLower(key)
				if !ok || seen[key] {
					return fmt.Errorf("duplicate qualified JSON key")
				}
				seen[key] = true
				if e = scan(depth + 1); e != nil {
					return e
				}
			}
			end, e := d.Token()
			if e != nil || end != json.Delim('}') {
				return fmt.Errorf("incomplete qualified JSON object")
			}
		case json.Delim('['):
			for d.More() {
				if e := scan(depth + 1); e != nil {
					return e
				}
			}
			end, e := d.Token()
			if e != nil || end != json.Delim(']') {
				return fmt.Errorf("incomplete qualified JSON array")
			}
		}
		return nil
	}
	if err := scan(0); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("trailing qualified JSON")
	}
	d = json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if err := d.Decode(out); err != nil || *out == nil {
		return fmt.Errorf("qualified JSON must be object")
	}
	return nil
}
func qfield(m map[string]any, key string) string { v, _ := m[key].(string); return v }
func qpath(home, sub string) (string, error) {
	p := filepath.Join(home, filepath.FromSlash(sub))
	r, e := filepath.Rel(home, p)
	if e != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path not contained")
	}
	actual, e := filepath.EvalSymlinks(p)
	if e != nil || filepath.Clean(actual) != filepath.Clean(p) {
		return "", fmt.Errorf("output path missing or alias")
	}
	return p, nil
}

// A local snapshot remains notification-only. The narrowly typed receipt is
// admitted only after the persisted upstream binding is still active, the
// approved judge digest equals observed raw test bytes, and exact retained
// stage and output bytes independently verify on this host. This is not an
// authorization for new requests or an alternate runner.
func (s *Store) verifyQualifiedLocalOutput(ctx context.Context, home string, doc map[string]any, receiptPath string, req Request, receiptRaw []byte) error {
	hold := func(why string) error { return fmt.Errorf("gate qualified output HOLD: %s", why) }
	if decodeQualifiedObject(receiptRaw, &doc) != nil {
		return hold("malformed native terminal")
	}
	if !qualifiedID.MatchString(req.RequestID) || req.Route != "build" || !req.Origin.Authenticated {
		return hold("request not authorized")
	}
	// Exact already-persisted receipt replay is historical readback, never new
	// admission. The ordinary Store.RecordTerminal still checks idempotence.
	priorID := digestEvent(req.RequestID, qsha(receiptRaw))
	if previous, e := s.VerifiedReceipt(ctx, priorID); e == nil && previous.RequestID == req.RequestID && strings.TrimPrefix(previous.RawReceiptSHA256, "sha256:") == qsha(receiptRaw) && previous.Status == qfield(doc, "status") {
		return nil
	}
	binding, ok := doc["qualification_binding"].(map[string]any)
	if !ok {
		return hold("native binding missing")
	}
	var digest, contractJSON, runID, orderID, milestone, runStatus, runMode, orderStatus, orderMilestone, holdText, sourceRepo, sourceCommit, sourceTree, sourceTarget, sourcePolicy, sourcePlan string
	var rev, actualRev, attempt, generation, actualAttempt, actualGeneration, lease int64
	err := s.DB.QueryRowContext(ctx, `SELECT b.contract_digest,b.contract_json,b.run_id,b.order_id,b.order_revision,b.attempt,b.generation,b.milestone,r.status,r.mode,o.status,o.required_milestone,o.hold,o.revision,o.attempt,o.generation,o.lease_until,r.repo,r.commit_sha,r.tree_sha,r.target,r.policy,r.plan_digest FROM arcane_gate_qualification_bindings b JOIN arcane_runs r ON r.id=b.run_id JOIN arcane_orders o ON o.run_id=b.run_id AND o.order_id=b.order_id WHERE b.request_id=?`, req.RequestID).Scan(&digest, &contractJSON, &runID, &orderID, &rev, &attempt, &generation, &milestone, &runStatus, &runMode, &orderStatus, &orderMilestone, &holdText, &actualRev, &actualAttempt, &actualGeneration, &lease, &sourceRepo, &sourceCommit, &sourceTree, &sourceTarget, &sourcePolicy, &sourcePlan)
	if err != nil || runMode == "scratch" || runStatus != "ready" && runStatus != "running" || orderStatus != "leased" || holdText != "" || milestone != "qualified" || orderMilestone != milestone || rev != actualRev || attempt != actualAttempt || generation != actualGeneration || lease <= time.Now().UnixMilli() {
		return hold("live approved lease unavailable")
	}
	var contract map[string]any
	actualContract, digestErr := QualificationContractDigest([]byte(contractJSON))
	if digestErr != nil || digest != actualContract {
		return hold("authoritative contract digest mismatch")
	}
	if decodeQualifiedObject([]byte(contractJSON), &contract) != nil {
		return hold("approved contract malformed")
	}
	if sourceRepo != req.Repository || sourceCommit != req.SourceRevision || sourceTree != req.SourceTree || sourceTarget != req.Target || sourcePlan != req.PlanDigest || sourcePolicy != qfield(contract, "policy") || qfield(contract, "repository") != req.Repository || qfield(contract, "commit") != req.SourceRevision || qfield(contract, "tree") != req.SourceTree || qfield(contract, "target") != req.Target || qfield(contract, "planDigest") != req.PlanDigest || qfield(contract, "gatePolicyDigest") != req.PolicyDigest || qfield(contract, "artifactId") != req.ArtifactID || qfield(contract, "requiredProof") != req.RequiredProof || qfield(contract, "milestone") != milestone {
		return hold("approved source or proof binding mismatch")
	}
	expected := map[string]string{"schema": "legion.arcane.active-gate-binding/1", "request_id": req.RequestID, "run_id": runID, "order_id": orderID, "order_revision": fmt.Sprint(rev), "attempt": fmt.Sprint(attempt), "generation": fmt.Sprint(generation), "lease_until_ms": fmt.Sprint(lease), "contract_digest": digest, "repository": req.Repository, "repository_root": qfield(contract, "gateRepositoryRoot"), "gate_evidence_home": qfield(contract, "gateEvidenceHome"), "route": req.Route, "target": req.Target, "commit": req.SourceRevision, "tree": req.SourceTree, "plan_digest": req.PlanDigest, "policy_digest": req.PolicyDigest, "artifact_id": req.ArtifactID, "required_proof": req.RequiredProof, "output_ref": qfield(contract, "gateOutputRef"), "output_step": qfield(contract, "gateOutputStep")}
	spec, judge := qfield(contract, "proofSpecDigest"), qfield(contract, "judgeProofDigest")
	if spec != "" {
		if !strings.HasPrefix(spec, "sha256:") || !qualifiedHex.MatchString(strings.TrimPrefix(spec, "sha256:")) || judge != "" || qfield(binding, "proof_spec_digest") != spec || qfield(binding, "judge_proof_digest") != "" || qfield(doc, "approved_proof_spec_digest") != spec || qfield(doc, "status") != "unknown" {
			return hold("approved proof spec cannot by itself qualify")
		}
	} else {
		if judge == "" || qfield(binding, "judge_proof_digest") != judge || qfield(binding, "proof_spec_digest") != "" || qfield(doc, "approved_proof_spec_digest") != "" {
			return hold("legacy judge binding mismatch")
		}
	}
	for key, want := range expected {
		got, e := requireField(binding, key)
		if e != nil || want == "" || got != want {
			return hold("native binding differs from authority")
		}
	}
	for key, want := range map[string]string{"request_id": req.RequestID, "repo": req.Repository, "commit": req.SourceRevision, "tree": req.SourceTree, "target": req.Target, "route": req.Route, "plan_digest": req.PlanDigest, "policy_digest": req.PolicyDigest, "artifact_id": req.ArtifactID, "required_proof": req.RequiredProof, "output_ref": expected["output_ref"], "output_step": expected["output_step"]} {
		if qfield(doc, key) != want {
			return hold("terminal binding mismatch")
		}
	}
	native := qfield(doc, "run_id")
	if !qualifiedNativeID.MatchString(native) || native == req.RequestID {
		return hold("native request identity invalid")
	}
	home, err = filepath.Abs(home)
	if err != nil || !filepath.IsAbs(expected["gate_evidence_home"]) || filepath.Clean(home) != filepath.Clean(expected["gate_evidence_home"]) {
		return hold("Gate home invalid")
	}
	nativeFile, err := qpath(home, "runs/"+native+".json")
	if err != nil {
		return hold("native terminal unavailable")
	}
	nativeRaw, err := readGateFile(nativeFile)
	var end map[string]any
	if err != nil || decodeQualifiedObject(nativeRaw, &end) != nil || qfield(end, "run_id") != native || qfield(end, "status") != "pass" || qfield(end, "route") != req.Route || qfield(end, "commit") != req.SourceRevision || filepath.Clean(qfield(end, "folder")) != filepath.Clean(expected["repository_root"]) || qfield(end, "qualification_request_id") != req.RequestID || filepath.Clean(qfield(end, "qualification_receipt_ref")) != filepath.Clean(receiptPath) || qfield(end, "qualification_receipt_sha256") != qsha(receiptRaw) {
		return hold("native terminal does not bind original receipt")
	}
	buildSHA, testSHA := qfield(doc, "build_digest"), qfield(doc, "test_digest")
	if !qualifiedHex.MatchString(buildSHA) || !qualifiedHex.MatchString(testSHA) {
		return hold("raw stage digest missing")
	}
	stageRaw := map[string][]byte{}
	for _, stage := range []string{"build", "test"} {
		name := "events/receipts/" + req.RequestID + ".qualification-" + stage + ".json"
		p, e := qpath(home, name)
		if e != nil || filepath.Clean(qfield(doc, stage+"_receipt_ref")) != filepath.Clean(p) {
			return hold("stage reference not canonical")
		}
		raw, e := readGateFile(p)
		want := buildSHA
		if stage == "test" {
			want = testSHA
		}
		if e != nil || qsha(raw) != want {
			return hold("stage bytes missing or changed")
		}
		stageRaw[stage] = raw
	}
	var build, test map[string]any
	if decodeQualifiedObject(stageRaw["build"], &build) != nil || decodeQualifiedObject(stageRaw["test"], &test) != nil || qfield(build, "schema") != "rustright.build/1" || qfield(test, "schema") != "rustright.test/1" || qfield(test, "build_digest") != buildSHA || qfield(build, "status") != "pass" || qfield(test, "status") != "pass" || qfield(build, "commit") != req.SourceRevision || qfield(test, "commit") != req.SourceRevision || qfield(build, "tree") != req.SourceTree || qfield(test, "tree") != req.SourceTree {
		return hold("stage receipt chain invalid")
	}
	ref := qfield(doc, "output_ref")
	step := qfield(doc, "output_step")
	ws, output, ok := strings.Cut(ref, "/")
	if !ok || !qualifiedRef.MatchString(ref) || !qualifiedStep.MatchString(step) {
		return hold("output reference invalid")
	}
	for _, v := range strings.Split(ref, "/") {
		if v == "." || v == ".." {
			return hold("output reference invalid")
		}
	}
	workspaces, _ := build["workspaces"].(map[string]any)
	space, _ := workspaces[ws].(map[string]any)
	if qfield(space, "status") != "pass" {
		return hold("output workspace not passed")
	}
	rows, _ := space["steps"].([]any)
	count := 0
	folder, sha := "", ""
	for _, v := range rows {
		row, _ := v.(map[string]any)
		if qfield(row, "name") == step {
			count++
			if qfield(row, "status") != "pass" {
				return hold("output step not passed")
			}
			sums, _ := row["sha256"].(map[string]any)
			folder = qfield(row, "folder")
			sha = qfield(sums, output)
		}
	}
	if count != 1 || !qualifiedHex.MatchString(sha) || sha != qfield(doc, "output_sha256") || folder != qfield(doc, "output_folder") {
		return hold("output mapping not sealed")
	}
	rel, err := filepath.Rel(filepath.Join(home, "artifacts"), folder)
	if err != nil || rel == "." || strings.ContainsAny(rel, "/\\") || rel == ".." || rel == "" {
		return hold("output folder invalid")
	}
	file, err := qpath(home, "artifacts/"+rel+"/"+output)
	if err != nil {
		return hold("output file unavailable")
	}
	if st, e := os.Lstat(file); e != nil || !st.Mode().IsRegular() {
		return hold("output file not regular")
	}
	f, err := os.Open(file)
	if err != nil {
		return hold("output file unavailable")
	}
	h := sha256.New()
	_, copyErr := io.Copy(h, f)
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil || hex.EncodeToString(h.Sum(nil)) != sha {
		return hold("output bytes changed")
	}
	// No invented judge authority. A typed observed receipt may be unknown;
	// only actual raw test digest independently matching the approved digest
	// can produce pass. Legacy status never crosses this branch.
	proof := "sha256:" + testSHA
	if qfield(doc, "proof_digest") != proof || qfield(doc, "observed_result_digest") != proof {
		return hold("proof not derived from actual test bytes")
	}
	if qfield(doc, "status") == "pass" && proof != judge {
		return hold("independent approved proof differs")
	}
	if qfield(doc, "status") != "pass" && qfield(doc, "status") != "unknown" {
		return hold("invalid typed output state")
	}
	return nil
}
