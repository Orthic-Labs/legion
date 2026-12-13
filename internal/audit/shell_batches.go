package audit

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"strings"
)

const ShellBatchUnknown = "UNKNOWN"

// security/producer.rs builds request_id from provider and inventory.
// rightkit-evidence-effects executor.rs prefixes the request ID.
const shellReceiptPrefix = "receipt:security-producer:" + shellPlanProviderID + ":"
const shellEmptyConfig = "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
const shellPolicyID = "audit-native-owner-admission-v1"
const shellOwnerPolicyID = "audit-native-owner-admission-v2"

type ShellBatchObservation struct {
	Status                                                     string
	Runs                                                       int
	MissingPaths, UnexpectedPaths, DuplicatePaths, Diagnostics []string
	ReceiptMatchesLast                                         bool
}

// MissingPaths describes inputs without a structurally consistent batch.
// It is not a claim about applicability, execution or examined paths.
func ParseShellBatchObservation(raw []byte, selected []string, inventoryDigest string) (ShellBatchObservation, error) {
	out := ShellBatchObservation{Status: ShellBatchUnknown}
	if ValidateEvidenceJSON(raw) != nil {
		return out, errors.New("invalid batch JSON")
	}
	details, ok := shellObject(raw)
	if !ok {
		return out, errors.New("invalid batch details")
	}
	producer, ok := shellObject(details["producer"])
	tool, _ := pwString(producer["tool"])
	mode, _ := pwString(producer["mode"])
	offline, _ := pwBool(producer["offline"])
	var runs []json.RawMessage
	if !ok || tool != "shellcheck" || !offline || mode != "tool" || json.Unmarshal(producer["runs"], &runs) != nil || len(runs) == 0 {
		out.Diagnostics = []string{"no-offline-shellcheck-batches"}
		return out, nil
	}
	out.Runs = len(runs)
	if len(runs) > 1 {
		out.Diagnostics = append(out.Diagnostics, "ambiguous-repeated-request-id")
	}
	wanted := selectedSet(selected)
	seen, covered := map[string]bool{}, map[string]bool{}
	var last json.RawMessage
	for _, run := range runs {
		row, _ := shellObject(run)
		last = row["receipt"]
		paths, err := pwStringArray(row["paths"])
		if err != nil || len(paths) == 0 {
			out.Diagnostics = append(out.Diagnostics, "invalid-batch-paths")
			continue
		}
		valid := true
		for _, p := range paths {
			if shellCheckPath(p) != nil || strings.Contains(p, ":") {
				valid = false
				out.Diagnostics = append(out.Diagnostics, "invalid-batch-path")
				continue
			}
			if seen[p] {
				valid = false
				out.DuplicatePaths = append(out.DuplicatePaths, p)
			}
			seen[p] = true
			if !wanted[p] {
				valid = false
				out.UnexpectedPaths = append(out.UnexpectedPaths, p)
			}
		}
		base, err := pwString(row["base"])
		config, _ := pwString(row["ownedConfigDigest"])
		if err != nil || base != "" || config != shellEmptyConfig {
			valid = false
			out.Diagnostics = append(out.Diagnostics, "invalid-batch-base-or-config")
		}
		_, problem := shellBatchReceipt(last, paths, inventoryDigest)
		if problem != "" {
			valid = false
			out.Diagnostics = append(out.Diagnostics, problem)

		}
		if valid && len(runs) == 1 {
			for _, p := range paths {
				covered[p] = true
			}
		}
	}
	for _, p := range out.DuplicatePaths {
		delete(covered, p)
	}
	terminal, err1 := shellSortedJSON(details["executionReceipt"])
	final, err2 := shellSortedJSON(last)
	out.ReceiptMatchesLast = err1 == nil && err2 == nil && len(final) > 0 && final[0] == '{' && bytes.Equal(terminal, final)
	if !out.ReceiptMatchesLast {
		out.Diagnostics = append(out.Diagnostics, "terminal-receipt-missing-or-different")
	}
	for _, p := range selected {
		if !out.ReceiptMatchesLast || !covered[p] {
			out.MissingPaths = append(out.MissingPaths, p)
		}
	}
	sort.Strings(out.MissingPaths)
	sort.Strings(out.UnexpectedPaths)
	sort.Strings(out.DuplicatePaths)
	sort.Strings(out.Diagnostics)
	return out, nil
}

func shellBatchReceipt(raw json.RawMessage, paths []string, inventoryDigest string) (string, string) {
	receipt, ok := shellObject(raw)
	if !ok {
		return "", "invalid-batch-receipt"
	}
	id, err := pwID(receipt["receiptId"])
	if err != nil || !shellReceiptDigest(inventoryDigest) || id != shellReceiptPrefix+inventoryDigest {
		return "", "invalid-receipt-id"
	}
	offline, _ := pwBool(receipt["offline"])
	complete, _ := pwBool(receipt["complete"])
	exit, err := pwUint(receipt["exitCode"], 32)
	if !offline || !complete || err != nil || exit > 1 {
		return "", "invalid-execution-flags"
	}
	state, stateErr := pwString(receipt["state"])
	policy, policyErr := pwString(receipt["policyId"])
	if stateErr != nil || state != "completed" {
		return "", "invalid-execution-state"
	}
	// producer.rs projects policyId only. Neither the legacy fallback
	// nor the owner policy identifier authenticates admission offline.
	if policyErr != nil || (policy != shellPolicyID && policy != shellOwnerPolicyID) {
		return "", "invalid-policy-id"
	}
	// Successful shell projections omit requestId/providerId/planId. When a
	// producer includes them, reject only values that contradict known bindings.
	if raw, present := receipt["planId"]; present {
		plan, err := pwID(raw)
		if err != nil || plan != inventoryDigest {
			return "", "invalid-plan-id"
		}
	}
	if raw, present := receipt["providerId"]; present {
		provider, err := pwID(raw)
		if err != nil || provider != shellPlanProviderID {
			return "", "invalid-provider-id"
		}
	}
	if raw, present := receipt["requestId"]; present {
		request, err := pwID(raw)
		expected := "security-producer:" + shellPlanProviderID + ":" + inventoryDigest
		if err != nil || request != expected {
			return "", "invalid-request-id"
		}
	}
	tool, _ := shellObject(receipt["tool"])
	name, _ := pwString(tool["name"])
	digest, _ := pwString(tool["executableDigest"])
	outer, _ := pwString(receipt["executableDigest"])
	if name != "shellcheck" || !shellReceiptDigest(digest) || digest != outer {
		return "", "invalid-tool-identity"
	}
	artifact, _ := shellObject(receipt["stdoutArtifact"])
	a, _ := pwString(artifact["digest"])
	b, _ := pwString(receipt["stdoutDigest"])
	n, e1 := pwUint(artifact["bytes"], 64)
	m, e2 := pwUint(receipt["stdoutBytes"], 64)
	if !shellReceiptDigest(a) || a != b || e1 != nil || e2 != nil || n != m {
		return "", "invalid-stdout-binding"
	}
	argv, err := pwStringArray(receipt["argv"])
	prefix := []string{"shellcheck", "--norc", "-f", "json", "--severity=style", "--"}
	if err != nil || len(argv) != len(prefix)+len(paths) || !slices.Equal(argv[:len(prefix)], prefix) {
		return "", "invalid-shellcheck-argv"
	}
	for i, p := range paths {
		if argv[len(prefix)+i] != "./"+p {
			return "", "batch-argv-path-mismatch"
		}
	}
	return id, ""
}

func shellReceiptDigest(s string) bool {
	if len(s) != 71 || !strings.HasPrefix(s, "sha256:") || strings.ToLower(s) != s {
		return false
	}
	_, err := hex.DecodeString(s[7:])
	return err == nil
}
