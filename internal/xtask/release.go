package xtask

// Release admission, stage-summary & evidence verification are pure release
// policy functions. GitHub/git observations are supplied by command wiring;
// this package never invokes credentials or external processes.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type RequiredReleaseStage struct {
	Stage, Platform, Architecture string
}

var RequiredReleaseStages = []RequiredReleaseStage{
	{Stage: "candidate", Platform: "windows", Architecture: "x86_64"},
	{Stage: "candidate", Platform: "macos", Architecture: "arm64"},
	{Stage: "windows-sign", Platform: "windows", Architecture: "x86_64"},
	{Stage: "macos-sign", Platform: "macos", Architecture: "arm64"},
	{Stage: "installed-qualification"},
}

type CIRun struct {
	Status, Conclusion string
	DatabaseID         any
}

// AdmissionChecks contains read-only observations made by git/gh wiring.
type AdmissionChecks struct {
	DeclaredVersion string
	SourceKnown     bool
	SourceAncestor  bool
	SameSHARuns     []CIRun
	TagOrRelease    bool
}

type AdmissionResult struct {
	Status              string `json:"status"`
	Version             string `json:"version"`
	SourceRevision      string `json:"sourceRevision"`
	SignedQualification bool   `json:"signedQualification"`
	Publish             bool   `json:"publish"`
	DryRun              bool   `json:"dryRun"`
}

func releaseSemver(v string) bool {
	core, pre, hasPre := strings.Cut(v, "-")
	p := strings.Split(core, ".")
	if len(p) != 3 {
		return false
	}
	for _, part := range p {
		if !semverNumber(part) {
			return false
		}
	}
	if !hasPre {
		return true
	}
	for _, id := range strings.Split(pre, ".") {
		if id == "" {
			return false
		}
		numeric := true
		for _, c := range id {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
			if c < '0' || c > '9' {
				numeric = false
			}
		}
		if numeric && !semverNumber(id) {
			return false
		}
	}
	return true
}

func semverNumber(part string) bool {
	if part == "" || (len(part) > 1 && part[0] == '0') {
		return false
	}
	for _, c := range part {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func envValue(env map[string]string, key string) string { return env[key] }

// AdmitRelease validates all deterministic admission gates. Callers own
// output-file writing & process observations; no effect occurs here.
func AdmitRelease(env map[string]string, checks AdmissionChecks) (AdmissionResult, error) {
	dry := envValue(env, "RIGHT_GIT_DRY_RUN") == "true"
	workflow := envValue(env, "RIGHT_GIT_WORKFLOW_REF")
	if dry {
		if !strings.HasPrefix(workflow, "refs/heads/") || workflow == "refs/heads/" {
			return AdmissionResult{}, fmt.Errorf("release chain admission dry run requires dispatch from a branch (refs/heads/*), got: %s", workflow)
		}
	} else if workflow != "refs/heads/main" {
		return AdmissionResult{}, fmt.Errorf("release chain admission requires dispatch from refs/heads/main, got: %s", workflow)
	}
	if !dry && envValue(env, "RIGHT_GIT_RUN_ATTEMPT") != "1" {
		return AdmissionResult{}, fmt.Errorf("release chain admission requires the first run attempt, got: %s", envValue(env, "RIGHT_GIT_RUN_ATTEMPT"))
	}
	version := envValue(env, "RIGHT_GIT_RELEASE_VERSION")
	if !releaseSemver(version) {
		return AdmissionResult{}, fmt.Errorf("release chain admission requires an exact semver release version, got: %s", version)
	}
	publish := envValue(env, "RIGHT_GIT_PUBLISH") == "true"
	if dry && publish {
		return AdmissionResult{}, fmt.Errorf("release chain admission refuses publish=true together with dry_run=true")
	}
	if checks.DeclaredVersion != version {
		return AdmissionResult{}, fmt.Errorf("release chain admission version %s contradicts release/version.json %s", version, checks.DeclaredVersion)
	}
	revision := envValue(env, "RIGHT_GIT_SOURCE_REVISION")
	if len(revision) != 40 || revision != strings.ToLower(revision) || !allHex(revision) {
		return AdmissionResult{}, fmt.Errorf("release chain admission requires an exact 40-character lowercase source revision SHA")
	}
	if !checks.SourceKnown {
		return AdmissionResult{}, fmt.Errorf("release chain admission source revision does not resolve to a known commit")
	}
	if !dry && !checks.SourceAncestor {
		return AdmissionResult{}, fmt.Errorf("release chain admission source revision is not an ancestor of refs/remotes/origin/main")
	}
	if err := greenCI(revision, checks.SameSHARuns); err != nil {
		return AdmissionResult{}, err
	}
	signed := envValue(env, "RIGHT_GIT_SIGNED_QUALIFICATION") == "true"
	if publish && !signed {
		return AdmissionResult{}, fmt.Errorf("release chain admission requires signed_qualification=true whenever publish=true")
	}
	if !dry && checks.TagOrRelease {
		return AdmissionResult{}, fmt.Errorf("release chain admission version v%s already has a tag or release (drafts included)", version)
	}
	return AdmissionResult{Status: "admitted", Version: version, SourceRevision: revision, SignedQualification: signed, Publish: publish, DryRun: dry}, nil
}

func allHex(s string) bool {
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func greenCI(revision string, runs []CIRun) error {
	if len(runs) == 0 {
		return fmt.Errorf("release chain admission found no ci.yml run for %s", revision)
	}
	for _, run := range runs {
		if run.Status != "completed" {
			return fmt.Errorf("release chain admission requires terminal same-SHA CI; run(s) still in progress")
		}
	}
	green := false
	var failed []string
	for _, run := range runs {
		if run.Conclusion == "success" {
			green = true
		} else if run.Conclusion != "cancelled" && run.Conclusion != "skipped" {
			failed = append(failed, fmt.Sprintf("%v:%s", run.DatabaseID, run.Conclusion))
		}
	}
	if !green {
		return fmt.Errorf("release chain admission requires a successful ci.yml run for %s", revision)
	}
	if len(failed) != 0 {
		return fmt.Errorf("release chain admission found a non-green same-SHA CI run: %s", strings.Join(failed, ", "))
	}
	return nil
}

type EvidenceFile struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

type StageSummary struct {
	SchemaVersion  int            `json:"schemaVersion"`
	Stage          string         `json:"stage"`
	Action         string         `json:"action"`
	Producer       string         `json:"producer,omitempty"`
	Status         string         `json:"status"`
	ExitCode       *int64         `json:"exitCode"`
	Version        string         `json:"version"`
	SourceRevision string         `json:"sourceRevision"`
	Platform       string         `json:"platform,omitempty"`
	Architecture   string         `json:"architecture,omitempty"`
	RunID          string         `json:"runId,omitempty"`
	RunAttempt     string         `json:"runAttempt,omitempty"`
	Evidence       []EvidenceFile `json:"evidence"`
	RecordedAt     string         `json:"recordedAt"`
}

// BuildStageSummary validates env & returns a summary; evidenceRoot is read
// only. Use command wiring to persist JSON if a workflow requires it.
func BuildStageSummary(env map[string]string, evidenceRoot string, now time.Time) (StageSummary, error) {
	action, stage := envValue(env, "RIGHT_GIT_STAGE_ACTION"), envValue(env, "RIGHT_GIT_STAGE")
	if action != "init" && action != "finalize" {
		return StageSummary{}, fmt.Errorf("release chain stage-summary requires RIGHT_GIT_STAGE_ACTION of init or finalize, got: %s", action)
	}
	if stage == "" || envValue(env, "RIGHT_GIT_RELEASE_VERSION") == "" || envValue(env, "RIGHT_GIT_SOURCE_REVISION") == "" {
		return StageSummary{}, fmt.Errorf("release chain stage-summary requires RIGHT_GIT_STAGE, RIGHT_GIT_RELEASE_VERSION & RIGHT_GIT_SOURCE_REVISION")
	}
	status := "STARTED"
	var exit *int64
	if action == "finalize" {
		status = strings.ToUpper(envValue(env, "RIGHT_GIT_STAGE_STATUS"))
		if status != "SUCCEEDED" && status != "FAILED" {
			return StageSummary{}, fmt.Errorf("release chain stage-summary requires RIGHT_GIT_STAGE_STATUS of succeeded or failed, got: %s", envValue(env, "RIGHT_GIT_STAGE_STATUS"))
		}
		code, err := strconv.ParseInt(envValue(env, "RIGHT_GIT_STAGE_EXIT_CODE"), 10, 64)
		if err != nil {
			return StageSummary{}, fmt.Errorf("release chain stage-summary finalize requires a numeric RIGHT_GIT_STAGE_EXIT_CODE")
		}
		exit = &code
		if status == "SUCCEEDED" && code != 0 {
			return StageSummary{}, fmt.Errorf("release chain stage-summary cannot mark a nonzero exit code SUCCEEDED")
		}
	}
	evidence, err := collectEvidence(evidenceRoot)
	if err != nil {
		return StageSummary{}, err
	}
	return StageSummary{SchemaVersion: 1, Stage: stage, Action: action, Producer: envValue(env, "RIGHT_GIT_STAGE_PRODUCER"), Status: status, ExitCode: exit, Version: envValue(env, "RIGHT_GIT_RELEASE_VERSION"), SourceRevision: envValue(env, "RIGHT_GIT_SOURCE_REVISION"), Platform: envValue(env, "RIGHT_GIT_RELEASE_PLATFORM"), Architecture: envValue(env, "RIGHT_GIT_RELEASE_ARCHITECTURE"), RunID: envValue(env, "RIGHT_GIT_RUN_ID"), RunAttempt: envValue(env, "RIGHT_GIT_RUN_ATTEMPT"), Evidence: evidence, RecordedAt: now.UTC().Format("2006-01-02T15:04:05.000Z")}, nil
}

func collectEvidence(root string) ([]EvidenceFile, error) {
	if root == "" {
		return []EvidenceFile{}, nil
	}
	if _, err := os.Stat(root); os.IsNotExist(err) {
		return []EvidenceFile{}, nil
	} else if err != nil {
		return nil, err
	}
	var out []EvidenceFile
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("non-regular evidence file: %s", path)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		h := sha256.Sum256(b)
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		out = append(out, EvidenceFile{Name: filepath.ToSlash(rel), SHA256: hex.EncodeToString(h[:]), Size: info.Size()})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, err
}

type EvidenceVerification struct {
	SchemaVersion  int              `json:"schemaVersion"`
	Verified       bool             `json:"verified"`
	Version        string           `json:"version"`
	SourceRevision string           `json:"sourceRevision"`
	RunID          string           `json:"runId"`
	RunAttempt     string           `json:"runAttempt"`
	Stages         []map[string]any `json:"stages"`
}

// VerifyEvidence checks matching finalized summaries & required successful
// stages. It only reads JSON, returning no release or filesystem effects.
func VerifyEvidence(env map[string]string, root string) (EvidenceVerification, error) {
	version, revision, runID, attempt := envValue(env, "RIGHT_GIT_RELEASE_VERSION"), envValue(env, "RIGHT_GIT_SOURCE_REVISION"), envValue(env, "RIGHT_GIT_RUN_ID"), envValue(env, "RIGHT_GIT_RUN_ATTEMPT")
	if version == "" || revision == "" || runID == "" || attempt == "" || root == "" {
		return EvidenceVerification{}, fmt.Errorf("release chain evidence-verification requires RIGHT_GIT_RELEASE_VERSION, RIGHT_GIT_SOURCE_REVISION, RIGHT_GIT_RUN_ID, RIGHT_GIT_RUN_ATTEMPT & RIGHT_GIT_STAGE_SUMMARY_ROOT")
	}
	var summaries []StageSummary
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink in summary root: %s", path)
		}
		if d.IsDir() || d.Name() != "stage-summary.json" {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var s StageSummary
		if err := json.Unmarshal(b, &s); err != nil {
			return fmt.Errorf("invalid stage-summary.json at %s: %w", path, err)
		}
		if s.SchemaVersion != 1 {
			return fmt.Errorf("invalid stage-summary.json at %s: schemaVersion must be 1", path)
		}
		if s.Action == "finalize" && s.Version == version && s.SourceRevision == revision && s.RunID == runID && s.RunAttempt == attempt {
			summaries = append(summaries, s)
		}
		return nil
	})
	if err != nil {
		return EvidenceVerification{}, err
	}
	for _, required := range RequiredReleaseStages {
		matches := 0
		for _, s := range summaries {
			if s.Stage == required.Stage && (required.Platform == "" || s.Platform == required.Platform) && (required.Architecture == "" || s.Architecture == required.Architecture) {
				matches++
				if s.Status != "SUCCEEDED" {
					return EvidenceVerification{}, fmt.Errorf("release chain evidence-verification stage did not succeed: %s", required.Stage)
				}
				if s.ExitCode == nil || *s.ExitCode != 0 {
					return EvidenceVerification{}, fmt.Errorf("release chain evidence-verification stage has nonzero or missing exit code: %s", required.Stage)
				}
			}
		}
		if matches == 0 {
			return EvidenceVerification{}, fmt.Errorf("release chain evidence-verification is missing a required stage summary: %s", required.Stage)
		}
		if matches > 1 {
			return EvidenceVerification{}, fmt.Errorf("release chain evidence-verification has duplicate required stage summaries: %s", required.Stage)
		}
	}
	stages := make([]map[string]any, 0, len(summaries))
	for _, s := range summaries {
		stages = append(stages, map[string]any{"stage": s.Stage, "platform": s.Platform, "architecture": s.Architecture, "status": s.Status})
	}
	return EvidenceVerification{SchemaVersion: 1, Verified: true, Version: version, SourceRevision: revision, RunID: runID, RunAttempt: attempt, Stages: stages}, nil
}
