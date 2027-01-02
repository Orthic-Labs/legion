package arcane

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Orthic-Labs/legion/internal/gatecompletion"
	"github.com/Orthic-Labs/legion/internal/workorder"
)

// ContractGoProofPin is supplied by an independent approval/review route, not
// inferred from Go output or the Gate receipt. The package-to-file assertion
// requires independent review; the current adapter does not discover packages.
// ContractGoProofSpec freezes only the pre-execution graph, selected checks,
// command and source identity. It never predicts receipt/job/log hashes. The
// post-run pin must match this exact approved selection and the actual native
// receipt; a structural/diagnostic match never grants independent Review authority.
type ContractGoProofSpec struct {
	ParserSHA   string                   `json:"parser_sha256"`
	Schema      string                   `json:"schema"`
	GraphDigest string                   `json:"graph_digest"`
	ApprovalSHA string                   `json:"approval_sha256"`
	OrderID     string                   `json:"order_id"`
	Workspace   string                   `json:"workspace"`
	Step        string                   `json:"step"`
	StepKey     string                   `json:"step_key"`
	Platform    string                   `json:"platform"`
	Command     string                   `json:"command"`
	CommandSHA  string                   `json:"command_sha256"`
	Cases       []ContractGoExpectedCase `json:"cases"`
}

type ContractGoProofPin struct {
	ParserSHA           string                   `json:"parser_sha256"`
	Schema              string                   `json:"schema"`
	GraphDigest         string                   `json:"graph_digest"`
	ApprovalSHA         string                   `json:"approval_sha256"`
	QualificationDigest string                   `json:"qualification_digest"`
	RequestID           string                   `json:"request_id"`
	ReceiptID           string                   `json:"receipt_id"`
	OrderID             string                   `json:"order_id"`
	Workspace           string                   `json:"workspace"`
	Step                string                   `json:"step"`
	StepKey             string                   `json:"step_key"`
	JobID               string                   `json:"job_id"`
	Platform            string                   `json:"platform"`
	Command             string                   `json:"command"`
	CommandSHA          string                   `json:"command_sha256"`
	JobSHA              string                   `json:"job_sha256"`
	LogSHA              string                   `json:"log_sha256"`
	Cases               []ContractGoExpectedCase `json:"cases"`
}
type ContractGoExpectedCase struct {
	Requirement string `json:"requirement"`
	Case        string `json:"case"`
	Check       string `json:"check"`
	Package     string `json:"package"`
	Test        string `json:"test"`
	File        string `json:"file"`
	FileSHA     string `json:"file_sha256"`
}
type GoTestExecution struct {
	Schema     string                `json:"schema"`
	Commit     string                `json:"commit"`
	Tree       string                `json:"tree"`
	Workspace  string                `json:"workspace"`
	Step       string                `json:"step"`
	StepKey    string                `json:"step_key"`
	JobID      string                `json:"job_id"`
	Platform   string                `json:"platform"`
	CommandSHA string                `json:"command_sha256"`
	LogSHA     string                `json:"log_sha256"`
	Cases      []GoTestExecutionCase `json:"cases"`
	Status     string                `json:"status"`
}
type nativeGoJobProof struct {
	Schema     string          `json:"schema"`
	JobID      string          `json:"job_id"`
	Commit     string          `json:"commit"`
	Tree       string          `json:"tree"`
	Workspace  string          `json:"workspace"`
	Step       string          `json:"step"`
	StepKey    string          `json:"step_key"`
	CommandSHA string          `json:"command_sha256"`
	LogName    string          `json:"log_name"`
	ExitCode   *int            `json:"exit_code"`
	Manifest   GoTestExecution `json:"manifest"`
}
type GoTestExecutionCase struct {
	Package string `json:"package"`
	Test    string `json:"test"`
	Status  string `json:"status"`
	Run     bool   `json:"run"`
}
type ContractGoDiagnostic struct {
	Status        string `json:"status"`
	GraphDigest   string `json:"graph_digest"`
	ReceiptDigest string `json:"receipt_digest"`
	RawReceiptSHA string `json:"raw_receipt_sha256"`
	PinSHA        string `json:"pin_sha256"`
	CaseCount     int    `json:"case_count"`
}

// VerifyContractGoReceipt is read-only. It neither ingests nor acknowledges an
// event, binds a lease, submits a receipt, changes a hold, or grants authority.
// The caller must possess an authenticated store and independently pinned inputs.
func VerifyContractGoReceipt(ctx context.Context, store *gatecompletion.Store, receiptID string, graphRaw, pinRaw, testDocRaw, logRaw, jobRaw []byte, pinSHA string, qualification QualificationContract) (ContractGoDiagnostic, error) {
	if store == nil {
		return ContractGoDiagnostic{}, fmt.Errorf("missing verified Gate store")
	}
	r, err := store.VerifiedReceipt(ctx, receiptID)
	if err != nil {
		return ContractGoDiagnostic{}, err
	}
	req, err := store.Request(ctx, r.RequestID)
	if err != nil {
		return ContractGoDiagnostic{}, err
	}
	if req.RequiredProof != qualification.RequiredProof {
		return ContractGoDiagnostic{}, fmt.Errorf("Gate request proof requirement mismatch")
	}
	raw, err := gatecompletion.VerifyRawReceipt(r.ReceiptRef, r.RawReceiptSHA256)
	if err != nil {
		return ContractGoDiagnostic{}, err
	}
	return verifyContractGoReceipt(r, raw, graphRaw, pinRaw, testDocRaw, logRaw, jobRaw, pinSHA, qualification)
}

// VerifyObservedContractGoReceipt reuses the existing R6 native parser and
// contract checks for a typed, immutable post-execution observation. This is a
// read-only Review input, not an acceptance receipt or qualification authority.
// Independent authentication of the eventual Review verdict is still required.
func VerifyObservedContractGoReceipt(ctx context.Context, store *gatecompletion.Store, receiptID string, graphRaw, specRaw, pinRaw, testDocRaw, logRaw, jobRaw []byte, pinSHA string, qualification QualificationContract) (ContractGoDiagnostic, error) {
	if store == nil {
		return ContractGoDiagnostic{}, fmt.Errorf("verified Gate store required")
	}
	r, err := store.VerifiedReceipt(ctx, receiptID)
	if err != nil {
		return ContractGoDiagnostic{}, err
	}
	req, err := store.Request(ctx, r.RequestID)
	if err != nil {
		return ContractGoDiagnostic{}, err
	}
	if req.RequiredProof != qualification.RequiredProof {
		return ContractGoDiagnostic{}, fmt.Errorf("Gate request proof requirement mismatch")
	}
	raw, err := gatecompletion.VerifyRawReceipt(r.ReceiptRef, r.RawReceiptSHA256)
	if err != nil {
		return ContractGoDiagnostic{}, err
	}
	return verifyContractGoReceiptMode(r, raw, graphRaw, pinRaw, testDocRaw, logRaw, jobRaw, pinSHA, qualification, specRaw)
}

var canonicalJobID = regexp.MustCompile("^[0-9]{20}-[0-9a-f]{6}$")
var canonicalTestStep = regexp.MustCompile(`^test:[1-9][0-9]*$`)
var caseSHA = regexp.MustCompile("^[0-9a-f]{64}$")
var softwareCommitSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)

func softwareProofDigest(s string) bool {
	return strings.HasPrefix(s, "sha256:") && caseSHA.MatchString(strings.TrimPrefix(s, "sha256:"))
}

func strictProofJSON(raw []byte, dst any, unknown bool) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	var scan func(int) error
	scan = func(depth int) error {
		if depth > 64 {
			return fmt.Errorf("proof JSON nesting exceeds limit")
		}
		t, err := d.Token()
		if err != nil {
			return err
		}
		switch t {
		case json.Delim('{'):
			seen := map[string]bool{}
			for d.More() {
				k, e := d.Token()
				if e != nil {
					return e
				}
				s, ok := k.(string)
				if !ok {
					return fmt.Errorf("invalid key")
				}
				s = strings.ToLower(s)
				if seen[s] {
					return fmt.Errorf("duplicate proof JSON key %s", s)
				}
				seen[s] = true
				if e = scan(depth + 1); e != nil {
					return e
				}
			}
			_, err = d.Token()
		case json.Delim('['):
			for d.More() {
				if e := scan(depth + 1); e != nil {
					return e
				}
			}
			_, err = d.Token()
		}
		return err
	}
	if err := scan(0); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("trailing proof JSON")
	}
	d = json.NewDecoder(bytes.NewReader(raw))
	if !unknown {
		d.DisallowUnknownFields()
	}
	return d.Decode(dst)
}

func verifyContractGoReceipt(r gatecompletion.Receipt, raw, graphRaw, pinRaw, testDocRaw, logRaw, jobRaw []byte, pinSHA string, q QualificationContract) (ContractGoDiagnostic, error) {
	return verifyContractGoReceiptMode(r, raw, graphRaw, pinRaw, testDocRaw, logRaw, jobRaw, pinSHA, q, nil)
}
func verifyContractGoReceiptMode(r gatecompletion.Receipt, raw, graphRaw, pinRaw, testDocRaw, logRaw, jobRaw []byte, pinSHA string, q QualificationContract, specRaw []byte) (ContractGoDiagnostic, error) {
	fail := func(msg string) (ContractGoDiagnostic, error) {
		return ContractGoDiagnostic{}, fmt.Errorf("contract Go proof held: %s", msg)
	}
	if Digest(pinRaw) != pinSHA {
		return fail("independent pin hash mismatch")
	}
	g, err := workorder.DecodeGraph(graphRaw)
	if err != nil {
		return ContractGoDiagnostic{}, err
	}
	if g.Plan.Contract == nil {
		return fail("no frozen contract seal")
	}
	var pin ContractGoProofPin
	if err := strictProofJSON(pinRaw, &pin, false); err != nil {
		return ContractGoDiagnostic{}, err
	}
	if pin.ParserSHA != provisionalGateParserSHA || pin.Schema != "legion.contract.go-proof-pin/1" || pin.GraphDigest != g.Digest || pin.ApprovalSHA != g.Plan.Contract.ApprovalSHA || pin.QualificationDigest != q.digest() || pin.RequestID != r.RequestID || pin.ReceiptID != r.ReceiptID || pin.Workspace != g.Evidence.Workspace || q.PlanDigest != g.Digest || q.Commit != g.Plan.SourceCommit || q.Tree != g.Plan.SourceTree || q.Target != g.Plan.Target {
		return fail("frozen graph, qualification, or request identity mismatch")
	}
	observed := len(specRaw) > 0
	if observed {
		var spec ContractGoProofSpec
		if !softwareProofDigest(q.ProofSpecDigest) || q.JudgeProofDigest != "" || Digest(specRaw) != q.ProofSpecDigest || strictProofJSON(specRaw, &spec, false) != nil || spec.Schema != "legion.contract.go-proof-spec/1" || spec.ParserSHA != pin.ParserSHA || spec.GraphDigest != pin.GraphDigest || spec.ApprovalSHA != pin.ApprovalSHA || spec.OrderID != pin.OrderID || spec.Workspace != pin.Workspace || spec.Step != pin.Step || spec.StepKey != pin.StepKey || spec.Platform != pin.Platform || spec.Command != pin.Command || spec.CommandSHA != pin.CommandSHA || !slices.Equal(spec.Cases, pin.Cases) {
			return fail("frozen proof spec and post-run selection disagree")
		}
		host := q.Target
		if host == "macos" {
			host = "darwin"
		}
		if (host != "windows" && host != "linux" && host != "darwin") || !strings.HasPrefix(spec.Platform, host+"/") {
			return fail("proof spec target/platform mismatch")
		}
	} else if q.ProofSpecDigest != "" {
		return fail("separate frozen proof spec requires observed diagnostic route")
	}
	if g.Held[pin.OrderID] == "" || !canonicalTestStep.MatchString(pin.Step) || pin.StepKey == "" || !canonicalJobID.MatchString(pin.JobID) || pin.Platform == "" || !caseSHA.MatchString(pin.CommandSHA) || !caseSHA.MatchString(pin.LogSHA) || !caseSHA.MatchString(pin.JobSHA) || len(pin.Cases) == 0 {
		return fail("missing exact step identity or cases")
	}
	if pin.Command == "" || strings.ContainsAny(pin.Command, "\r\n\x00") || strings.TrimPrefix(Digest([]byte(pin.Command)), "sha256:") != pin.CommandSHA || strings.TrimPrefix(Digest(logRaw), "sha256:") != pin.LogSHA || !bytes.HasPrefix(logRaw, []byte("$ "+pin.Command+"\n")) {
		return fail("exact command or full Gate log proof missing")
	}
	if (!observed && (r.Status != "pass" || r.ProofDigest != q.JudgeProofDigest) || observed && (r.Status != "unknown" || r.Route != "build")) || r.Repository != q.Repository || r.SourceRevision != q.Commit || r.SourceTree != q.Tree || r.Target != q.Target || r.PlanDigest != q.PlanDigest || r.PolicyDigest != q.GatePolicyDigest || r.ArtifactID != q.ArtifactID || r.ArtifactID == "" || r.ProofDigest == "" || r.Digest == "" || r.RequestID == "" || r.ReceiptID == "" || strings.TrimPrefix(r.RawReceiptSHA256, "sha256:") != strings.TrimPrefix(Digest(raw), "sha256:") {
		return fail("receipt identity, proof digest, or terminal status mismatch")
	}
	var doc map[string]json.RawMessage
	if err := strictProofJSON(raw, &doc, true); err != nil {
		return ContractGoDiagnostic{}, err
	}
	receiptSchema := "rustright.ci/1"
	if observed {
		receiptSchema = "rustright.gate.qualified-output/1"
		for key, want := range map[string]string{"approved_proof_spec_digest": q.ProofSpecDigest, "observed_result_digest": r.ProofDigest, "proof_digest": r.ProofDigest} {
			var got string
			if json.Unmarshal(doc[key], &got) != nil || got != want {
				return fail("typed observed result or proof spec differs")
			}
		}
	}
	for key, want := range map[string]string{"schema": receiptSchema, "request_id": r.RequestID, "repo": q.Repository, "commit": q.Commit, "tree": q.Tree, "target": q.Target, "route": r.Route, "plan_digest": q.PlanDigest, "policy_digest": q.GatePolicyDigest, "artifact_id": q.ArtifactID, "required_proof": q.RequiredProof} {
		var got string
		if want == "" || json.Unmarshal(doc[key], &got) != nil || got != want {
			return fail("raw receipt missing or mismatched " + key)
		}
	}
	var buildDigest string
	if json.Unmarshal(doc["build_digest"], &buildDigest) != nil || !caseSHA.MatchString(buildDigest) {
		return fail("missing terminal build digest")
	}
	var testDigest string
	if json.Unmarshal(doc["test_digest"], &testDigest) != nil || !caseSHA.MatchString(testDigest) || testDigest != strings.TrimPrefix(Digest(testDocRaw), "sha256:") || testDigest != strings.TrimPrefix(r.ProofDigest, "sha256:") {
		return fail("stored test document not bound to exact terminal test digest")
	}
	var testDoc map[string]json.RawMessage
	if err := strictProofJSON(testDocRaw, &testDoc, true); err != nil {
		return ContractGoDiagnostic{}, err
	}
	var schema string
	if json.Unmarshal(testDoc["schema"], &schema) != nil || schema != "rustright.test/1" {
		return fail("unsupported stored test document")
	}
	for key, want := range map[string]string{"commit": q.Commit, "tree": q.Tree, "status": "pass", "test_policy": "workload-v1", "rust_tests": "not-run", "rust_migration": "open", "build_digest": buildDigest} {
		var got string
		if json.Unmarshal(testDoc[key], &got) != nil || got != want {
			return fail("stored test document identity/status mismatch " + key)
		}
	}
	var trace workorder.ContractTrace
	if err := json.Unmarshal(g.Plan.Contract.Trace, &trace); err != nil {
		return ContractGoDiagnostic{}, err
	}
	needed := map[string]workorder.ContractBinding{}
	for _, b := range trace.Bindings {
		if b.Order == pin.OrderID {
			needed[b.Requirement+"\x00"+b.Case] = b
		}
	}
	expected := map[string]bool{}
	for _, c := range pin.Cases {
		k := c.Requirement + "\x00" + c.Case
		b, ok := needed[k]
		if !ok || c.Check != b.Check || c.Test != b.TestID || c.File != b.TestFile || c.FileSHA != b.TestSHA || Digest(g.Plan.Contract.Tests[c.File]) != c.FileSHA || strings.TrimSpace(c.Package) == "" || strings.ContainsAny(c.Package, " \t\r\n\x00") {
			return fail("unbound or mismatched package/test/file selector")
		}
		delete(needed, k)
		execKey := c.Package + "\x00" + c.Test
		if expected[execKey] {
			return fail("duplicate package/test selector")
		}
		expected[execKey] = true
	}
	if len(needed) != 0 {
		return fail("required frozen software cases missing from independent pin")
	}
	var outcomes []map[string]json.RawMessage
	if err := json.Unmarshal(testDoc["outcomes"], &outcomes); err != nil {
		return fail("per-case execution unavailable")
	}
	var counts struct {
		Pass  *int `json:"pass"`
		Fail  *int `json:"fail"`
		Total *int `json:"total"`
	}
	if strictProofJSON(testDoc["counts"], &counts, false) != nil || counts.Pass == nil || counts.Fail == nil || counts.Total == nil || *counts.Total != len(outcomes) || *counts.Total == 0 || *counts.Pass != *counts.Total || *counts.Fail != 0 {
		return fail("stored test document counts disagree or are incomplete")
	}
	seenOutcome := map[string]bool{}
	for _, o := range outcomes {
		var workspace, name, status, key, log string
		var seconds *float64
		if json.Unmarshal(o["workspace"], &workspace) != nil || workspace == "" || json.Unmarshal(o["name"], &name) != nil || !canonicalTestStep.MatchString(name) || json.Unmarshal(o["status"], &status) != nil || status != "pass" || json.Unmarshal(o["key"], &key) != nil || key == "" || json.Unmarshal(o["log"], &log) != nil || log == "" || json.Unmarshal(o["seconds"], &seconds) != nil || seconds == nil || *seconds < 0 {
			return fail("incomplete or invalid stored test outcome")
		}
		k := workspace + "\x00" + name
		if seenOutcome[k] {
			return fail("duplicate stored test outcome")
		}
		seenOutcome[k] = true
	}
	matched := 0
	passed := map[string]bool{}
	for _, o := range outcomes {
		field, ok := o["go_test_execution"]
		if !ok {
			continue
		}
		var obs GoTestExecution
		if err := strictProofJSON(field, &obs, false); err != nil {
			return ContractGoDiagnostic{}, err
		}
		if obs.Workspace != pin.Workspace || obs.Step != pin.Step || obs.StepKey != pin.StepKey {
			continue
		}
		matched++
		for key, want := range map[string]string{"workspace": pin.Workspace, "name": pin.Step, "key": pin.StepKey, "status": "pass"} {
			var got string
			if json.Unmarshal(o[key], &got) != nil || got != want {
				return fail("outer outcome identity/status mismatch " + key)
			}
		}
		if obs.Schema != "rustright.go-test-execution/1" || obs.Commit != q.Commit || obs.Tree != q.Tree || obs.JobID != pin.JobID || obs.Platform != pin.Platform || obs.CommandSHA != pin.CommandSHA || !caseSHA.MatchString(obs.LogSHA) || obs.LogSHA != pin.LogSHA || obs.Status != "observed" || len(obs.Cases) == 0 {
			return fail("execution identity, fresh observation, or log digest missing")
		}
		var sideHash, logPath string
		ordinal, oe := strconv.Atoi(strings.TrimPrefix(pin.Step, "test:"))
		logName := fmt.Sprintf("%02d-test-%d.log", ordinal, ordinal)
		if oe != nil || ordinal < 1 || json.Unmarshal(o["go_test_job_sha256"], &sideHash) != nil || sideHash != pin.JobSHA || sideHash != strings.TrimPrefix(Digest(jobRaw), "sha256:") || json.Unmarshal(o["log"], &logPath) != nil || !strings.HasSuffix(strings.ReplaceAll(logPath, "\\", "/"), "/jobs/"+pin.JobID+"/"+logName) {
			return fail("native job sidecar or canonical log identity missing")
		}
		var side nativeGoJobProof
		if strictProofJSON(jobRaw, &side, false) != nil || side.Schema != "rustright.go-test-job/1" || side.JobID != pin.JobID || side.Commit != q.Commit || side.Tree != q.Tree || side.Workspace != pin.Workspace || side.Step != pin.Step || side.StepKey != pin.StepKey || side.CommandSHA != pin.CommandSHA || side.LogName != logName || side.ExitCode == nil || *side.ExitCode != 0 {
			return fail("native job identity or successful exit missing")
		}
		sideManifest, _ := json.Marshal(side.Manifest)
		outcomeManifest, _ := json.Marshal(obs)
		if !bytes.Equal(sideManifest, outcomeManifest) {
			return fail("native sidecar manifest differs from stored outcome")
		}
		parsed, ok := contractGoExecutionCases(logRaw, pin.Command, *side.ExitCode)
		if len(logRaw) > 32<<20 || !ok || !slices.Equal(parsed, obs.Cases) {
			return fail("native Go event manifest does not match complete log and successful process outcome")
		}
		seen := map[string]bool{}
		for _, c := range obs.Cases {
			k := c.Package + "\x00" + c.Test
			if c.Package == "" || c.Test == "" || seen[k] {
				return fail("invalid or duplicate terminal case")
			}
			seen[k] = true
			if c.Status != "pass" && c.Status != "fail" && c.Status != "skip" {
				return fail("unknown terminal case status")
			}
			// V1 only binds top-level declarations. A skipped child leaves
			// the required parent's coverage uncertain, even on a green run.
			parent, _, child := strings.Cut(c.Test, "/")
			if child && expected[c.Package+"\x00"+parent] && (!c.Run || c.Status != "pass") {
				return fail("subtest under a required test did not run and pass")
			}
			if expected[k] {
				if !c.Run || c.Status != "pass" {
					return fail("required case did not run and pass")
				}
				passed[k] = true
			}
		}
	}
	if matched != 1 || len(passed) != len(expected) {
		return fail("zero, cached, compile-only, missing or ambiguous fresh per-case execution")
	}
	status := "log-correlation-diagnostic-hold"
	if observed {
		status = "observed-named-go-review-diagnostic-hold"
	}
	return ContractGoDiagnostic{status, g.Digest, r.Digest, r.RawReceiptSHA256, pinSHA, len(passed)}, nil
}
