package arcane

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// ActiveGateBinding is an existing authenticated, live leased qualification
// projected for the pinned local Gate executable. No request fields come from
// its caller except a lookup identity. No creation, binding, or dispatch occurs.
type ActiveGateBinding struct {
	Schema           string `json:"schema"`
	RequestID        string `json:"request_id"`
	RunID            string `json:"run_id"`
	OrderID          string `json:"order_id"`
	OrderRevision    int    `json:"order_revision"`
	Attempt          int64  `json:"attempt"`
	Generation       int64  `json:"generation"`
	LeaseUntil       int64  `json:"lease_until_ms"`
	ContractDigest   string `json:"contract_digest"`
	Repository       string `json:"repository"`
	RepositoryRoot   string `json:"repository_root"`
	GateEvidenceHome string `json:"gate_evidence_home"`
	Route            string `json:"route"`
	Target           string `json:"target"`
	Commit           string `json:"commit"`
	Tree             string `json:"tree"`
	PlanDigest       string `json:"plan_digest"`
	PolicyDigest     string `json:"policy_digest"`
	RequiredProof    string `json:"required_proof"`
	ArtifactID       string `json:"artifact_id"`
	JudgeProofDigest string `json:"judge_proof_digest"`
	ProofSpecDigest  string `json:"proof_spec_digest,omitempty"`
	OutputRef        string `json:"output_ref"`
	OutputStep       string `json:"output_step"`
}

var gateBindingID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)
var gateBindingOutput = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)*$`)
var gateBindingStep = regexp.MustCompile(`^build:[1-9][0-9]*$`)

func activeGateBinding(ctx context.Context, db *sql.DB, id string, now time.Time) (ActiveGateBinding, error) {
	var out ActiveGateBinding
	if !gateBindingID.MatchString(id) {
		return out, ErrConflict
	}
	var contractJSON, contractDigest, milestone, runRepo, runCommit, runTree, runTarget, runPolicy, runPlan, runMode, runStatus, orderStatus, hold, orderMilestone, requestState string
	var revision, actualRevision, authenticated int
	var attempt, generation, actualAttempt, actualGeneration int64
	var principal, session, host string
	err := db.QueryRowContext(ctx, `SELECT b.run_id,b.order_id,b.order_revision,b.attempt,b.generation,b.milestone,b.contract_digest,b.contract_json,
 r.repo,r.commit_sha,r.tree_sha,r.target,r.policy,r.plan_digest,r.mode,r.status,o.revision,o.attempt,o.generation,o.status,o.hold,o.required_milestone,o.lease_until,
 q.repository,q.route,q.target,q.source_revision,q.source_tree,q.plan_digest,q.policy_digest,q.artifact_id,q.required_proof,q.authenticated,q.principal,q.session_id,q.host,q.state
 FROM arcane_gate_qualification_bindings b JOIN arcane_runs r ON r.id=b.run_id JOIN arcane_orders o ON o.run_id=b.run_id AND o.order_id=b.order_id JOIN gate_completion_requests q ON q.request_id=b.request_id WHERE b.request_id=?`, id).Scan(&out.RunID, &out.OrderID, &revision, &attempt, &generation, &milestone, &contractDigest, &contractJSON, &runRepo, &runCommit, &runTree, &runTarget, &runPolicy, &runPlan, &runMode, &runStatus, &actualRevision, &actualAttempt, &actualGeneration, &orderStatus, &hold, &orderMilestone, &out.LeaseUntil, &out.Repository, &out.Route, &out.Target, &out.Commit, &out.Tree, &out.PlanDigest, &out.PolicyDigest, &out.ArtifactID, &out.RequiredProof, &authenticated, &principal, &session, &host, &requestState)
	if err != nil {
		return ActiveGateBinding{}, err
	}
	var q QualificationContract
	if strictProofJSON([]byte(contractJSON), &q, false) != nil || q.digest() != contractDigest || authenticated != 1 || principal == "" || session == "" || host == "" || requestState != "pending" || runMode == "scratch" || runStatus != RunReady && runStatus != RunRunning || orderStatus != "leased" || hold != "" || milestone != MilestoneQualified || q.Milestone != milestone || orderMilestone != milestone || revision < 1 || revision != actualRevision || attempt < 1 || attempt != actualAttempt || generation < 1 || generation != actualGeneration || out.LeaseUntil <= now.UnixMilli() {
		return ActiveGateBinding{}, ErrConflict
	}
	if runRepo != q.Repository || runCommit != q.Commit || runTree != q.Tree || runTarget != q.Target || runPolicy != q.Policy || runPlan != q.PlanDigest || out.Repository != q.Repository || out.Commit != q.Commit || out.Tree != q.Tree || out.Target != q.Target || out.PlanDigest != q.PlanDigest || out.PolicyDigest != q.GatePolicyDigest || out.ArtifactID != q.ArtifactID || out.RequiredProof != q.RequiredProof || out.Route != "build" || q.Name == "" || q.RequiredProof == "" || q.ArtifactID == "" || !softwareCommitSHA.MatchString(q.Commit) || !softwareCommitSHA.MatchString(q.Tree) || !softwareProofDigest(q.PlanDigest) || !softwareProofDigest(q.GatePolicyDigest) || (q.ProofSpecDigest == "" && !softwareProofDigest(q.JudgeProofDigest) || q.ProofSpecDigest != "" && (!softwareProofDigest(q.ProofSpecDigest) || q.JudgeProofDigest != "")) || !filepath.IsAbs(q.GateRepositoryRoot) || !filepath.IsAbs(q.GateEvidenceHome) || !gateBindingOutput.MatchString(q.GateOutputRef) || !gateBindingStep.MatchString(q.GateOutputStep) {
		return ActiveGateBinding{}, ErrConflict
	}
	for _, seg := range strings.Split(q.GateOutputRef, "/") {
		if seg == "." || seg == ".." {
			return ActiveGateBinding{}, ErrConflict
		}
	}
	if q.Target != "windows" && q.Target != "macos" && q.Target != "linux" {
		return ActiveGateBinding{}, ErrConflict
	}
	out.Schema = "legion.arcane.active-gate-binding/1"
	out.RequestID = id
	out.OrderRevision = revision
	out.Attempt = attempt
	out.Generation = generation
	out.ContractDigest = contractDigest
	out.RepositoryRoot = q.GateRepositoryRoot
	out.GateEvidenceHome = q.GateEvidenceHome
	out.OutputRef = q.GateOutputRef
	out.OutputStep = q.GateOutputStep
	out.JudgeProofDigest = q.JudgeProofDigest
	out.ProofSpecDigest = q.ProofSpecDigest
	return out, nil
}

// Uses the existing canonical account Delivery DB only; no caller-controlled
// database path, home override, writable open, or fallback to another store.
func gateBindingCLI(args []string, out, diag io.Writer) int {
	if len(args) != 1 || !gateBindingID.MatchString(args[0]) {
		fmt.Fprintln(diag, "delivery gate-binding: invalid request")
		return 2
	}
	u, err := user.Current()
	if err != nil || !filepath.IsAbs(u.HomeDir) {
		fmt.Fprintln(diag, "delivery gate-binding: account unavailable")
		return 1
	}
	file := filepath.Join(u.HomeDir, ".legion", "delivery", "delivery.db")
	if st, e := os.Lstat(file); e != nil || !st.Mode().IsRegular() {
		fmt.Fprintln(diag, "delivery gate-binding: coordinator unavailable")
		return 1
	}
	p := filepath.ToSlash(file)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	uri := url.URL{Scheme: "file", Path: p, RawQuery: "mode=ro&_pragma=busy_timeout%285000%29"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		fmt.Fprintln(diag, "delivery gate-binding: coordinator unavailable")
		return 1
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	b, err := activeGateBinding(ctx, db, args[0], time.Now().UTC())
	if err != nil {
		fmt.Fprintln(diag, "delivery gate-binding: no active approved binding")
		return 1
	}
	if err = json.NewEncoder(out).Encode(b); err != nil {
		return 1
	}
	return 0
}
