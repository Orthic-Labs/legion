package audit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

const ReasoningInvocationKind = "legion-reasoning-invocation"

// ReasoningInvocation is the strict, plan-bound request sent to a reasoning host.
type ReasoningInvocation struct {
	SchemaVersion                                           uint32
	Kind, RequestID, ProviderID, Contract                   string
	PlanDigest, PlanSignature, RepositoryID                 string
	InventoryGeneration, InventoryDigest, DenominatorDigest string
	DenominatorCount                                        uint64
	DenominatorPaths                                        []string
	Packet                                                  json.RawMessage
}

// DecodeReasoningInvocation rejects unknown, omitted or duplicate fields and
// applies the same envelope invariants as Rust ReasoningInvocation::validate.
func DecodeReasoningInvocation(raw []byte) (ReasoningInvocation, error) {
	var out ReasoningInvocation
	fields, err := strictObject(raw, reasoningInvocationFields)
	if err != nil {
		return out, err
	}
	stringField := func(name string, dst *string) error {
		v, err := receiptString(fields[name])
		if err != nil {
			return fmt.Errorf("field %q: %w", name, err)
		}
		*dst = v
		return nil
	}
	version, err := receiptUint(fields["schemaVersion"], 32)
	if err != nil || version != 1 {
		return out, fmt.Errorf("field %q: expected schema version 1", "schemaVersion")
	}
	out.SchemaVersion = uint32(version)
	for n, dst := range map[string]*string{"kind": &out.Kind, "requestId": &out.RequestID, "providerId": &out.ProviderID, "contract": &out.Contract, "planDigest": &out.PlanDigest, "planSignature": &out.PlanSignature, "repositoryId": &out.RepositoryID, "inventoryGeneration": &out.InventoryGeneration, "inventoryDigest": &out.InventoryDigest, "denominatorDigest": &out.DenominatorDigest} {
		if err := stringField(n, dst); err != nil {
			return ReasoningInvocation{}, err
		}
		if strings.TrimSpace(*dst) == "" {
			return ReasoningInvocation{}, fmt.Errorf("field %q is blank", n)
		}
	}
	if out.Kind != ReasoningInvocationKind {
		return ReasoningInvocation{}, errors.New("invalid reasoning invocation kind")
	}
	c, ok := reasoningContractFor(out.ProviderID)
	if !ok {
		return ReasoningInvocation{}, fmt.Errorf("unknown reasoning provider %q", out.ProviderID)
	}
	if out.Contract != c.Contract {
		return ReasoningInvocation{}, errors.New("reasoning provider contract mismatch")
	}
	out.DenominatorCount, err = receiptUint(fields["denominatorCount"], 64)
	if err != nil {
		return ReasoningInvocation{}, fmt.Errorf("field %q: %w", "denominatorCount", err)
	}
	var paths []string
	if len(fields["denominatorPaths"]) == 0 || fields["denominatorPaths"][0] != '[' {
		return ReasoningInvocation{}, errors.New("field denominatorPaths: expected array")
	}
	if err := json.Unmarshal(fields["denominatorPaths"], &paths); err != nil {
		return ReasoningInvocation{}, fmt.Errorf("field denominatorPaths: %w", err)
	}
	if len(paths) != int(out.DenominatorCount) || !sort.StringsAreSorted(paths) {
		return ReasoningInvocation{}, errors.New("reasoning denominator paths must be sorted and unique")
	}
	for i := range paths {
		if strings.TrimSpace(paths[i]) == "" || (i > 0 && paths[i] == paths[i-1]) {
			return ReasoningInvocation{}, errors.New("reasoning denominator paths must be sorted and unique")
		}
	}
	out.DenominatorPaths = paths
	if len(fields["packet"]) == 0 || bytes.Equal(fields["packet"], []byte("null")) {
		return ReasoningInvocation{}, errors.New("reasoning packet is null")
	}
	if err := pwScanDocument(fields["packet"]); err != nil {
		return ReasoningInvocation{}, fmt.Errorf("packet: %w", err)
	}
	out.Packet = append(json.RawMessage(nil), fields["packet"]...)
	return out, nil
}

var reasoningInvocationFields = []string{"schemaVersion", "kind", "requestId", "providerId", "contract", "planDigest", "planSignature", "repositoryId", "inventoryGeneration", "inventoryDigest", "denominatorDigest", "denominatorCount", "denominatorPaths", "packet"}

func strictObject(raw []byte, allowed []string) (map[string]json.RawMessage, error) {
	if !json.Valid(raw) {
		return nil, errors.New("invalid JSON")
	}
	var fields map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if tok != json.Delim('{') {
		return nil, errors.New("expected object")
	}
	set := make(map[string]bool, len(allowed))
	for _, n := range allowed {
		set[n] = true
	}
	fields = map[string]json.RawMessage{}
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, err
		}
		n := t.(string)
		if _, dup := fields[n]; dup {
			return nil, fmt.Errorf("duplicate field %q", n)
		}
		if !set[n] {
			return nil, fmt.Errorf("unknown field %q", n)
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		fields[n] = bytes.TrimSpace(v)
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err == nil {
		return nil, errors.New("trailing data")
	}
	for _, n := range allowed {
		if _, ok := fields[n]; !ok {
			return nil, fmt.Errorf("missing field %q", n)
		}
	}
	return fields, nil
}
