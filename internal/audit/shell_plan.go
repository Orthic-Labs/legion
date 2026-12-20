package audit

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"sort"
)

const shellPlanProviderID = "security.scanner-shellcheck"

var ErrShellPlan = errors.New("shell plan invalid")

// ShellPlan is the frozen ShellCheck denominator and its wire identities.
// Selected is populated only by ParseShellPlanWithInventory, never from a
// scanner report or the provider's sourceSides metadata.
type ShellPlan struct {
	SchemaVersion       uint32
	PlanSchemaVersion   uint32
	Kind                string
	PlanDigest          string
	PlanSignature       string
	RepositoryID        string
	InventoryGeneration string
	InventoryDigest     string
	ProviderID          string
	ProviderVersion     string
	Selector            json.RawMessage
	DenominatorDigest   string
	DenominatorCount    uint64
	Selected            []string
	sourceSides         map[string]any
	baseDigests         map[string]string
	sourceDigests       map[string]string
}

type shellPlanProvider struct {
	ID            string                 `json:"id"`
	Version       string                 `json:"version"`
	Configuration shellPlanConfiguration `json:"configuration"`
}

type shellPlanConfiguration struct {
	Selector          json.RawMessage `json:"selector"`
	DenominatorKind   string          `json:"denominatorKind"`
	Runner            map[string]any  `json:"runner"`
	SourceSides       map[string]any  `json:"sourceSides"`
	DenominatorDigest string          `json:"denominatorDigest"`
	DenominatorCount  uint64          `json:"denominatorCount"`
}

type shellNativePlan struct {
	SchemaVersion uint32          `json:"schemaVersion"`
	Plan          json.RawMessage `json:"plan"`
	Digest        string          `json:"digest"`
	Signature     *string         `json:"signature"`
}

type shellAuditPlan struct {
	SchemaVersion uint32  `json:"schemaVersion"`
	Kind          string  `json:"kind"`
	Repository    string  `json:"repository"`
	PlanDigest    string  `json:"planDigest"`
	PlanSignature *string `json:"planSignature"`
	Binding       struct {
		RepositoryRevision string `json:"repositoryRevision"`
		InventoryDigest    string `json:"inventoryDigest"`
	} `json:"binding"`
	NativePlan shellNativePlan `json:"nativePlan"`
}

type shellRustPlan struct {
	SchemaVersion       uint32              `json:"schemaVersion"`
	RepositoryID        string              `json:"repositoryId"`
	InventoryGeneration string              `json:"inventoryGeneration"`
	InventoryDigest     string              `json:"inventoryDigest"`
	Providers           []shellPlanProvider `json:"providers"`
}

// ParseShellPlan reads the actual audit-provider-plan/nativePlan wire shape.
// A unique provider id, native seal, binding and frozen denominator are all
// required; absent data is an explicit error rather than an inferred default.
func ParseShellPlan(raw []byte) (ShellPlan, error) {
	fail := func(format string, args ...any) (ShellPlan, error) {
		return ShellPlan{}, fmt.Errorf("%w: %s", ErrShellPlan, fmt.Sprintf(format, args...))
	}
	if len(bytes.TrimSpace(raw)) == 0 || !json.Valid(raw) {
		return fail("invalid JSON")
	}
	if err := ValidateEvidenceJSON(raw); err != nil {
		return fail("wire validation: %v", err)
	}
	var artifact shellAuditPlan
	if err := json.Unmarshal(raw, &artifact); err != nil {
		return fail("decode artifact: %v", err)
	}
	if artifact.Kind != "audit-provider-plan" || artifact.SchemaVersion != 1 {
		return fail("unsupported artifact schema or kind")
	}
	if len(artifact.NativePlan.Plan) == 0 || artifact.NativePlan.SchemaVersion != 1 {
		return fail("nativePlan is missing or unsupported")
	}
	var envelope map[string]json.RawMessage
	if json.Unmarshal(raw, &envelope) != nil {
		return fail("invalid plan envelope")
	}
	if sealRaw, present := envelope["seal"]; present {
		seal, e := objectValue(sealRaw)
		if e != nil {
			return fail("invalid seal")
		}
		digest := verifyPlanString(seal["digest"])
		var signature *string
		if digest == "" || json.Unmarshal(seal["signature"], &signature) != nil {
			return fail("invalid plan seal binding")
		}
		if _, exists := envelope["planDigest"]; exists && artifact.PlanDigest != digest {
			return fail("conflicting seal digest")
		}
		if _, exists := envelope["planSignature"]; exists && !reflect.DeepEqual(artifact.PlanSignature, signature) {
			return fail("conflicting seal signature")
		}
		artifact.PlanDigest, artifact.PlanSignature = digest, signature
	}
	if artifact.NativePlan.Digest == "" || artifact.PlanDigest == "" || artifact.NativePlan.Digest != artifact.PlanDigest {
		return fail("plan digest is missing or conflicting")
	}
	if (artifact.NativePlan.Signature == nil) != (artifact.PlanSignature == nil) ||
		(artifact.NativePlan.Signature != nil && *artifact.NativePlan.Signature != *artifact.PlanSignature) {
		return fail("plan signature is missing or conflicting")
	}
	var plan shellRustPlan
	if err := json.Unmarshal(artifact.NativePlan.Plan, &plan); err != nil {
		return fail("decode native plan: %v", err)
	}
	if (plan.SchemaVersion != 1 && plan.SchemaVersion != 2) || plan.RepositoryID == "" || plan.InventoryGeneration == "" || plan.InventoryDigest == "" {
		return fail("native plan identity is incomplete")
	}
	if artifact.Repository == "" || artifact.Repository != plan.RepositoryID ||
		artifact.Binding.RepositoryRevision != plan.InventoryGeneration || artifact.Binding.InventoryDigest != plan.InventoryDigest {
		return fail("artifact identity does not match native plan")
	}

	var chosen *shellPlanProvider
	for i := range plan.Providers {
		if plan.Providers[i].ID != shellPlanProviderID {
			continue
		}
		if chosen != nil {
			return fail("provider %q is not unique", shellPlanProviderID)
		}
		chosen = &plan.Providers[i]
	}
	if chosen == nil {
		return fail("provider %q is missing", shellPlanProviderID)
	}
	var gotSelector, wantSelector any
	if json.Unmarshal(chosen.Configuration.Selector, &gotSelector) != nil ||
		json.Unmarshal(ShellDefaultSelector, &wantSelector) != nil ||
		!reflect.DeepEqual(gotSelector, wantSelector) || chosen.Version == "" ||
		chosen.Configuration.DenominatorKind != "selected-scope" {
		return fail("provider %q configuration is incomplete or conflicting", shellPlanProviderID)
	}
	if chosen.Configuration.Runner["module"] != shellPlanProviderID {
		return fail("provider runner module is missing or conflicting")
	}
	if chosen.Configuration.DenominatorDigest == "" {
		return fail("provider denominator digest is missing")
	}
	return ShellPlan{
		SchemaVersion: artifact.SchemaVersion, PlanSchemaVersion: plan.SchemaVersion,
		Kind: artifact.Kind, PlanDigest: artifact.PlanDigest,
		PlanSignature: valueOrEmpty(artifact.PlanSignature), RepositoryID: plan.RepositoryID,
		InventoryGeneration: plan.InventoryGeneration, InventoryDigest: plan.InventoryDigest,
		ProviderID: chosen.ID, ProviderVersion: chosen.Version,
		Selector:          append(json.RawMessage(nil), chosen.Configuration.Selector...),
		DenominatorDigest: chosen.Configuration.DenominatorDigest,
		DenominatorCount:  chosen.Configuration.DenominatorCount,
		Selected:          nil,
		sourceSides:       chosen.Configuration.SourceSides,
	}, nil
}

// ParseShellPlanWithInventory binds a frozen plan to independently supplied
// inventory bytes. Paths are recomputed by the Rust-mirrored selector; plan
// sourceSides is metadata about selected entries, not a denominator.
func ParseShellPlanWithInventory(planRaw, inventoryRaw []byte) (ShellPlan, error) {
	plan, err := ParseShellPlan(planRaw)
	if err != nil {
		return ShellPlan{}, err
	}
	return bindShellInventory(plan, inventoryRaw)
}

func bindShellInventory(plan ShellPlan, inventoryRaw []byte) (ShellPlan, error) {
	scope, err := BoundShellScope(inventoryRaw, plan.Selector, plan.InventoryDigest)
	if err != nil {
		return ShellPlan{}, fmt.Errorf("%w: inventory binding: %v", ErrShellPlan, err)
	}
	if scope.RepositoryID != plan.RepositoryID || scope.Generation != plan.InventoryGeneration {
		return ShellPlan{}, fmt.Errorf("%w: inventory identity differs from plan", ErrShellPlan)
	}
	plan.baseDigests = map[string]string{}
	plan.sourceDigests = map[string]string{}
	denDigest, err := shellDenominatorDigest(inventoryRaw, plan.Selector, scope.Paths, plan.sourceSides, plan.baseDigests, plan.sourceDigests)
	if err != nil {
		return ShellPlan{}, fmt.Errorf("%w: denominator: %v", ErrShellPlan, err)
	}
	if denDigest != plan.DenominatorDigest || uint64(len(scope.Paths)) != plan.DenominatorCount {
		return ShellPlan{}, fmt.Errorf("%w: frozen denominator differs from inventory", ErrShellPlan)
	}
	plan.Selected = append([]string(nil), scope.Paths...)
	sort.Strings(plan.Selected)
	return plan, nil
}

func shellDenominatorDigest(inventoryRaw, selector []byte, selected []string, sides map[string]any, base, source map[string]string) (string, error) {
	var envelope struct {
		Digest  string            `json:"digest"`
		Entries []json.RawMessage `json:"entries"`
	}
	if err := json.Unmarshal(inventoryRaw, &envelope); err != nil || envelope.Digest == "" {
		return "", errors.New("inventory envelope is malformed")
	}
	wanted := map[string]bool{}
	for _, path := range selected {
		wanted[path] = true
	}
	entries := make([]json.RawMessage, 0, len(selected))
	for _, entry := range envelope.Entries {
		var head struct {
			Path   string  `json:"path"`
			Digest *string `json:"digest"`
		}
		if err := json.Unmarshal(entry, &head); err != nil {
			return "", errors.New("inventory entry is malformed")
		}
		if wanted[head.Path] {
			if head.Digest != nil && shellReceiptDigest(*head.Digest) {
				source[head.Path] = *head.Digest
			}
			if side, ok := sides[head.Path]; ok {
				if side != "base" || head.Digest == nil || !shellReceiptDigest(*head.Digest) {
					return "", errors.New("unbound deleted source")
				}
				base[head.Path] = *head.Digest
			}
			entries = append(entries, entry)
		}
	}
	if len(entries) != len(selected) || len(base) != len(sides) {
		return "", errors.New("selected inventory entry is missing")
	}
	selectorCanon, err := shellSortedJSON(selector)
	if err != nil {
		return "", err
	}
	tuple := make([]byte, 0, len(inventoryRaw)+len(selector))
	tuple = append(tuple, '[')
	tuple = append(tuple, shellQuote(envelope.Digest)...)
	tuple = append(tuple, ',')
	tuple = append(tuple, selectorCanon...)
	tuple = append(tuple, ',', '[')
	for i, entry := range entries {
		if i > 0 {
			tuple = append(tuple, ',')
		}
		normalized, err := shellNormalizedEntry(entry)
		if err != nil {
			return "", err
		}
		tuple = append(tuple, normalized...)
	}
	tuple = append(tuple, ']', ']')
	canon := tuple
	sum := sha256.Sum256(canon)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func shellSortedJSON(raw []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("trailing JSON")
	}
	return shellAppendSorted(nil, value)
}

func shellAppendSorted(out []byte, value any) ([]byte, error) {
	switch v := value.(type) {
	case nil:
		return append(out, "null"...), nil
	case bool:
		return append(out, fmt.Sprint(v)...), nil
	case string:
		return append(out, shellQuote(v)...), nil
	case json.Number:
		return append(out, v.String()...), nil
	case []any:
		out = append(out, '[')
		for i, item := range v {
			if i > 0 {
				out = append(out, ',')
			}
			var err error
			out, err = shellAppendSorted(out, item)
			if err != nil {
				return nil, err
			}
		}
		return append(out, ']'), nil
	case map[string]any:
		keys := make([]string, 0, len(v))
		for key := range v {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		out = append(out, '{')
		for i, key := range keys {
			if i > 0 {
				out = append(out, ',')
			}
			out = append(out, shellQuote(key)...)
			out = append(out, ':')
			var err error
			out, err = shellAppendSorted(out, v[key])
			if err != nil {
				return nil, err
			}
		}
		return append(out, '}'), nil
	default:
		return nil, errors.New("unsupported JSON value")
	}
}

func shellNormalizedEntry(raw []byte) ([]byte, error) {
	var entry map[string]any
	if err := json.Unmarshal(raw, &entry); err != nil {
		return nil, err
	}
	if _, ok := entry["symbols"]; !ok {
		entry["symbols"] = []any{}
	}
	if _, ok := entry["dependencies"]; !ok {
		entry["dependencies"] = []any{}
	}
	if _, ok := entry["packageScripts"]; !ok {
		entry["packageScripts"] = []any{}
	}
	if _, ok := entry["sourceFile"]; !ok {
		entry["sourceFile"] = false
	}
	if _, ok := entry["digest"]; !ok {
		entry["digest"] = nil
	}
	return shellAppendSorted(nil, entry)
}

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
