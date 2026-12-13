package audit

// Interpret cargo-outdated receipts against sealed repository inputs without invoking Cargo.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

type RustOutdatedDependency struct {
	Name, Project, Compat, Latest string
	Kind                          *string
	Platform                      *string
}

type RustOutdatedReport struct {
	CrateName    string
	Dependencies []RustOutdatedDependency
	FindingCount int
	MajorsBehind int
	Digest       string
}

var rustOutdatedVersion = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-((0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*)(\.(0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*))*))?(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`)

// ParseRustOutdatedReport applies the same closed-shape and semver checks as
// the Rust provider. Unknown keys, duplicate dependency names, and malformed
// status values are rejected.
func ParseRustOutdatedReport(raw []byte) (RustOutdatedReport, error) {
	if err := ValidateEvidenceJSON(raw); err != nil {
		return RustOutdatedReport{}, err
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil || object == nil || len(object) != 2 {
		return RustOutdatedReport{}, errors.New("cargo-outdated-report-shape")
	}
	var name string
	if err := json.Unmarshal(object["crate_name"], &name); err != nil || name == "" {
		return RustOutdatedReport{}, errors.New("cargo-outdated-root-package")
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(object["dependencies"], &rows); err != nil || rows == nil {
		return RustOutdatedReport{}, errors.New("cargo-outdated-dependencies")
	}
	out := RustOutdatedReport{CrateName: name, Dependencies: make([]RustOutdatedDependency, 0, len(rows))}
	seen := map[string]struct{}{}
	for _, rawRow := range rows {
		var row map[string]json.RawMessage
		if err := json.Unmarshal(rawRow, &row); err != nil || row == nil || len(row) != 6 {
			return RustOutdatedReport{}, errors.New("cargo-outdated-dependency-shape")
		}
		var d RustOutdatedDependency
		for _, key := range []string{"name", "project", "compat", "latest"} {
			var value string
			if err := json.Unmarshal(row[key], &value); err != nil {
				return RustOutdatedReport{}, fmt.Errorf("cargo-outdated-%s", key)
			}
			switch key {
			case "name":
				d.Name = value
			case "project":
				d.Project = value
			case "compat":
				d.Compat = value
			case "latest":
				d.Latest = value
			}
		}
		if d.Name == "" || !validRustOutdatedVersion(d.Project) || !rustOutdatedStatus(d.Compat) || !rustOutdatedStatus(d.Latest) {
			return RustOutdatedReport{}, errors.New("cargo-outdated-dependency-value")
		}
		if _, ok := seen[d.Name]; ok {
			return RustOutdatedReport{}, errors.New("cargo-outdated-duplicate-dependency")
		}
		seen[d.Name] = struct{}{}
		if err := json.Unmarshal(row["kind"], &d.Kind); err != nil || (d.Kind != nil && *d.Kind != "Normal" && *d.Kind != "Development" && *d.Kind != "Build") {
			return RustOutdatedReport{}, errors.New("cargo-outdated-kind")
		}
		if err := json.Unmarshal(row["platform"], &d.Platform); err != nil || (d.Platform != nil && *d.Platform == "") {
			return RustOutdatedReport{}, errors.New("cargo-outdated-platform")
		}
		if (d.Compat != "---" && d.Compat != d.Project) || (d.Latest != "---" && d.Latest != d.Project) {
			out.FindingCount++
		}
		if validRustOutdatedVersion(d.Latest) && rustOutdatedMajor(d.Project) > 0 && rustOutdatedMajor(d.Latest) > rustOutdatedMajor(d.Project) {
			out.MajorsBehind++
		}
		out.Dependencies = append(out.Dependencies, d)
	}
	sum := sha256.Sum256(raw)
	out.Digest = "sha256:" + hex.EncodeToString(sum[:])
	return out, nil
}

func validRustOutdatedVersion(v string) bool { return rustOutdatedVersion.MatchString(v) }
func rustOutdatedStatus(v string) bool {
	return v == "---" || v == "Removed" || validRustOutdatedVersion(v)
}
func rustOutdatedMajor(v string) int { var n int; _, _ = fmt.Sscanf(v, "%d", &n); return n }
func rustOutdatedDigest(v string) bool {
	if len(v) != len("sha256:")+64 || v[:len("sha256:")] != "sha256:" {
		return false
	}
	return canonicalDigest(v)
}

type RustOutdatedVerification struct {
	Report          RustOutdatedReport
	LockPath        string
	Denominator     []string
	Covered         bool
	ExecutionProven bool
	Gaps            []string
}

type RustOutdatedDenominatorEntry struct {
	Path   string
	Digest string
}

// RustOutdatedEvidence is the attested boundary around cargo-outdated output.
// Equality checks are intentional: callers must obtain both sides from the
// sealed source/copy/runtime receipts, rather than from report JSON.
type RustOutdatedEvidence struct {
	ExpectedCrate       string
	ExecutedLock        string
	ExecutedLockDigest  string
	Denominator         []RustOutdatedDenominatorEntry
	ExitCode            *int
	Completed           bool
	Cwd                 string
	ExpectedCwd         string
	SourceDigest        string
	CopiedSourceDigest  string
	RuntimeDigest       string
	CopiedRuntimeDigest string
}

// VerifyRustOutdatedEvidence binds parsed output to one completed execution,
// copied source/runtime identities, cwd, and one exact denominator lock.
func VerifyRustOutdatedEvidence(raw []byte, evidence RustOutdatedEvidence) (RustOutdatedVerification, error) {
	report, err := ParseRustOutdatedReport(raw)
	if err != nil {
		return RustOutdatedVerification{}, err
	}
	denominator := make([]string, 0, len(evidence.Denominator))
	for _, entry := range evidence.Denominator {
		denominator = append(denominator, entry.Path)
	}
	out := RustOutdatedVerification{Report: report, LockPath: evidence.ExecutedLock, Denominator: denominator}
	if evidence.ExpectedCrate == "" || report.CrateName != evidence.ExpectedCrate {
		out.Gaps = append(out.Gaps, "cargo-outdated-input-or-report-unproven")
	}
	if evidence.ExitCode == nil || *evidence.ExitCode != 0 || !evidence.Completed {
		out.Gaps = append(out.Gaps, "cargo-outdated-execution-unproven")
	} else {
		out.ExecutionProven = true
	}
	if evidence.Cwd == "" || evidence.ExpectedCwd == "" || evidence.Cwd != evidence.ExpectedCwd {
		out.Gaps = append(out.Gaps, "cargo-outdated-cwd-unproven")
	}
	if !rustOutdatedDigest(evidence.SourceDigest) || evidence.SourceDigest != evidence.CopiedSourceDigest ||
		!rustOutdatedDigest(evidence.RuntimeDigest) || evidence.RuntimeDigest != evidence.CopiedRuntimeDigest {
		out.Gaps = append(out.Gaps, "cargo-outdated-copy-or-runtime-unproven")
	}
	if evidence.ExecutedLock == "" || !rustOutdatedDigest(evidence.ExecutedLockDigest) {
		out.Gaps = append(out.Gaps, "cargo-outdated-lock-uncovered")
	} else {
		matches := 0
		for _, entry := range evidence.Denominator {
			if entry.Path == evidence.ExecutedLock && entry.Digest == evidence.ExecutedLockDigest {
				matches++
			} else {
				out.Gaps = append(out.Gaps, "cargo-outdated-lock-uncovered:"+entry.Path)
			}
		}
		if matches != 1 {
			out.Gaps = append(out.Gaps, "cargo-outdated-lock-uncovered:"+evidence.ExecutedLock)
		} else {
			out.Covered = len(evidence.Denominator) == 1
		}
	}
	sort.Strings(out.Gaps)
	return out, nil
}

// verifyRustOutdatedObservation binds the provider's affirmative result to its
// authenticated execution receipt, copied-input evidence, & signed denominator.
// It performs no process or repository discovery: all source bytes come from
// the already authenticated inventory.
func verifyRustOutdatedObservation(root string, slot, result map[string]any, inventory []byte, digest string) error {
	config, ok := slot["configuration"].(map[string]any)
	if !ok {
		return errors.New("rust-outdated-configuration-missing")
	}
	paths, err := frozenProviderPaths(inventory, digest, config)
	if err != nil {
		return fmt.Errorf("rust-outdated-denominator: %w", err)
	}
	coverage, ok := result["coverage"].(map[string]any)
	if !ok || coverage["denominator_digest"] != config["denominatorDigest"] {
		return errors.New("rust-outdated-signed-denominator-missing")
	}
	expected, expectedOK := numberAny(config["denominatorCount"])
	covered, coveredOK := numberAny(coverage["expected"])
	examined, examinedOK := numberAny(coverage["examined"])
	if !expectedOK || !coveredOK || !examinedOK || covered != expected || examined != 1 {
		return errors.New("rust-outdated-signed-denominator-mismatch")
	}
	details, ok := result["details"].(map[string]any)
	if !ok {
		return errors.New("rust-outdated-details-missing")
	}
	input, ok := details["rustOutdatedInput"].(map[string]any)
	if !ok {
		return errors.New("rust-outdated-input-missing")
	}
	resolution, ok := details["rustOutdatedResolution"].(map[string]any)
	if !ok || resolution["valid"] != true || resolution["inventoryDigest"] != digest || resolution["sourceUnchanged"] != true || resolution["runtimeUnchanged"] != true {
		return errors.New("rust-outdated-resolution-unproven")
	}
	receipt, ok := details["executionReceipt"].(map[string]any)
	exitCode, exitOK := numberAny(receipt["exitCode"])
	if !ok || receipt["state"] != "completed" || receipt["complete"] != true || !exitOK || exitCode != 0 {
		return errors.New("rust-outdated-execution-unproven")
	}
	if receipt["cwd"] != resolution["executionCwd"] || resolution["sourceCwd"] != input["cwd"] || resolution["executionCwd"] == nil || resolution["sourceCwd"] == nil {
		return errors.New("rust-outdated-workspace-mismatch")
	}
	count, ok := numberAny(details["findingsCount"])
	if !ok || count > 0 && len(anySlice(result["findings"])) == 0 || count == 0 && len(anySlice(result["findings"])) > 0 {
		return errors.New("rust-outdated-finding-count-mismatch")
	}
	// Native runs retain the immutable output digest and parsed count.
	// When raw output accompanies them it must reconcile with both identities.
	stdout, ok := nestedMap(receipt, "stdout")
	size, typed := numberAny(stdout["bytes"])
	parser, _ := nestedMap(receipt, "parser")
	if !ok || !typed || size == 0 || !canonicalDigest(stringValue(stdout["digest"])) || stdout["immutable"] != true || parser["attempted"] != true || parser["succeeded"] != true {
		return errors.New("rust-outdated-report-receipt-unproven")
	}
	manifest, _ := input["manifest"].(map[string]any)
	lock, _ := input["lock"].(map[string]any)
	manifestPath, _ := manifest["path"].(string)
	manifestDigest, _ := manifest["digest"].(string)
	lockPath, _ := lock["path"].(string)
	lockDigest, _ := lock["digest"].(string)
	crateName, _ := manifest["name"].(string)
	if manifestPath == "" || lockPath == "" || !canonicalDigest(manifestDigest) || !canonicalDigest(lockDigest) || crateName == "" {
		return errors.New("rust-outdated-input-or-report-unproven")
	}
	if reportValue, supplied := details["toolOutput"]; supplied {
		report, err := ParseRustOutdatedReport(marshalRuntimeJSON(reportValue))
		if err != nil || report.CrateName != crateName || uint64(report.FindingCount) != count {
			return errors.New("rust-outdated-output-contradiction")
		}
	}
	if input["analysisScope"] != "executed-root-package-direct-dependencies" || resolution["allowedChangedPath"] != lockPath || resolution["postimageError"] != nil {
		return errors.New("rust-outdated-scope-unproven")
	}
	if input["denominatorDigest"] != config["denominatorDigest"] {
		return errors.New("rust-outdated-denominator-binding-mismatch")
	}
	if !paths[lockPath] {
		return errors.New("rust-outdated-lock-outside-denominator")
	}
	if len(paths) != 1 {
		return errors.New("rust-outdated-denominator-not-single-lock")
	}
	var inv inventoryDoc
	if err := json.Unmarshal(inventory, &inv); err != nil {
		return err
	}
	before, ok := nestedMap(resolution, "preimage")
	after, checked := nestedMap(resolution, "postimage")
	if !ok || !checked || len(before) == 0 || len(before) != len(after) || before[lockPath] != lockDigest || before[manifestPath] != manifestDigest {
		return errors.New("rust-outdated-copy-input-mismatch")
	}
	if err := verifyRustCopy(root, resolution, before, after, manifestPath, lockPath, len(inv.Entries)); err != nil {
		return err
	}
	runtime, _ := nestedMap(resolution, "runtime")
	identities := map[string]string{}
	var runtimeDir string
	for _, name := range []string{"cargo", "rustc"} {
		identity, ok := nestedMap(runtime, name)
		file := stringValue(identity["path"])
		hash := stringValue(identity["digest"])
		if !ok || !canonicalDigest(hash) || !filepath.IsAbs(file) || strings.TrimSuffix(filepath.Base(file), ".exe") != name || runtimeDir != "" && filepath.Dir(file) != runtimeDir {
			return errors.New("rust-outdated-runtime-mismatch")
		}
		identities[name] = hash
		runtimeDir = filepath.Dir(file)
	}
	if identities["cargo"] == identities["rustc"] {
		return errors.New("rust-outdated-identical-runtime-proxies")
	}
	bound := map[string]bool{}
	for _, entry := range inv.Entries {
		prior, present := before[entry.Path]
		if !present {
			return errors.New("rust-outdated-copy-missing-input")
		}
		if entry.Digest == nil || *entry.Digest != prior || bound[entry.Path] || !canonicalDigest(stringValue(after[entry.Path])) || entry.Path != lockPath && after[entry.Path] != prior {
			return errors.New("rust-outdated-copy-drift")
		}
		bound[entry.Path] = true
	}
	if len(bound) != len(before) {
		return errors.New("rust-outdated-copy-outside-inventory")
	}
	foundManifest, foundLock := false, false
	for _, entry := range inv.Entries {
		if entry.Path != manifestPath && entry.Path != lockPath {
			continue
		}
		if entry.Path == manifestPath {
			foundManifest = true
		}
		if entry.Path == lockPath {
			foundLock = true
		}
		if entry.Digest == nil || (entry.Path == manifestPath && *entry.Digest != manifestDigest) || (entry.Path == lockPath && *entry.Digest != lockDigest) {
			return errors.New("rust-outdated-input-digest-mismatch")
		}
		if _, err := readSealedInput(root, entry, inventoryReadLimit); err != nil {
			return fmt.Errorf("rust-outdated-input-unreadable:%s: %w", entry.Path, err)
		}
	}
	if !foundManifest || !foundLock {
		return errors.New("rust-outdated-input-outside-inventory")
	}
	return nil
}

// verifyRustCopy validates only the sealed copy record. Never access scratch
// or executable paths supplied by a receipt, which may already be gone.
func verifyRustCopy(root string, resolution, before, after map[string]any, manifestPath, lockPath string, entries int) error {
	if entries == 0 || entries > 100000 || len(before) != entries || len(after) != entries {
		return errors.New("rust-outdated-copy-size-mismatch")
	}
	hash, err := canonicalResultDigest(marshalRuntimeJSON(before))
	if err != nil || resolution["preimageDigest"] != hash {
		return errors.New("rust-outdated-preimage-digest-mismatch")
	}
	source := stringValue(resolution["sourceRoot"])
	copyRoot := stringValue(resolution["executionRoot"])
	local, err := filepath.Abs(root)
	if err != nil || !filepath.IsAbs(source) || !filepath.IsAbs(copyRoot) {
		return errors.New("rust-outdated-copy-roots-invalid")
	}
	if runtime.GOOS == "windows" {
		source = windowsHistoryRoot(source)
		local = windowsHistoryRoot(local)
		copyRoot = windowsHistoryRoot(copyRoot)
	}
	rel, relErr := filepath.Rel(source, copyRoot)
	if !samePath(local, source) || relErr == nil && (rel == "." || filepath.IsLocal(rel)) {
		return errors.New("rust-outdated-copy-roots-unbound")
	}
	lock := filepath.FromSlash(lockPath)
	dir := filepath.Dir(lock)
	if !filepath.IsLocal(lock) || filepath.ToSlash(filepath.Join(dir, "Cargo.lock")) != lockPath ||
		filepath.ToSlash(filepath.Join(dir, "Cargo.toml")) != manifestPath ||
		stringValue(resolution["sourceCwd"]) != filepath.Join(source, dir) ||
		stringValue(resolution["executionCwd"]) != filepath.Join(copyRoot, dir) {
		return errors.New("rust-outdated-copy-cwd-mismatch")
	}
	for path := range before {
		native := filepath.FromSlash(path)
		leaf := filepath.Base(native)
		if (leaf == "config" || leaf == "config.toml") && filepath.Base(filepath.Dir(native)) == ".cargo" {
			return errors.New("rust-outdated-copy-cargo-config")
		}
	}
	deltas := []map[string]any{}
	if !sameJSON(before[lockPath], after[lockPath]) {
		deltas = append(deltas, map[string]any{"path": lockPath, "beforeDigest": before[lockPath], "afterDigest": after[lockPath]})
	}
	if !sameJSON(resolution["deltas"], deltas) {
		return errors.New("rust-outdated-copy-delta-mismatch")
	}
	return nil
}
