package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/Orthic-Labs/legion/internal/audit"
)

var errPackageInput = errors.New("invalid Go package evidence")

// A tree digest prevents accidental cross-snapshot reuse. Neither the
// declaration nor a supplied go list object authenticates a tool run.
func compareGoPackages(scope audit.Go, records, raw []byte, revision, treeDigest string) ([]audit.GoGap, error) {
	if audit.ValidateEvidenceJSON(raw) != nil || audit.ValidateEvidenceJSON(records) != nil {
		return nil, errPackageInput
	}
	var root map[string]json.RawMessage
	var rev, digest string
	var rows []map[string]json.RawMessage
	if json.Unmarshal(raw, &root) != nil || len(root) != 3 ||
		json.Unmarshal(root["revision"], &rev) != nil || rev != revision || rev == "" ||
		json.Unmarshal(root["treeDigest"], &digest) != nil || digest != treeDigest || digest == "" ||
		json.Unmarshal(root["variants"], &rows) != nil || rows == nil {
		return nil, errPackageInput
	}
	expected, _, err := decodeGoVariants(records)
	if err != nil || len(expected) == 0 {
		return nil, errPackageInput
	}
	type key = [2]string
	modules := map[string]bool{}
	for _, m := range scope.Modules {
		modules[m] = true
	}
	pending := make(map[key]bool, len(expected))
	for _, v := range expected {
		k, err := v.PackageVariantKey()
		if err != nil || pending[k] || !modules[v.Module] {
			return nil, errPackageInput
		}
		pending[k] = true
	}
	byVariant := map[key][]audit.GoGap{}
	for _, row := range rows {
		if len(row) != 3 {
			return nil, errPackageInput
		}
		r, err := decodeRecord(json.NewDecoder(bytes.NewReader(row["variant"])), false)
		if err != nil {
			return nil, errPackageInput
		}
		k, err := r.GoVariant.PackageVariantKey()
		if err != nil || !pending[k] {
			return nil, errPackageInput
		}
		delete(pending, k)
		var imports []string
		var packages []json.RawMessage
		if json.Unmarshal(row["imports"], &imports) != nil || imports == nil ||
			json.Unmarshal(row["packages"], &packages) != nil || packages == nil {
			return nil, errPackageInput
		}
		if len(packages) == 0 {
			byVariant[k] = audit.GoPackageGaps(r.GoVariant, imports, nil)
			continue
		}
		var stream bytes.Buffer
		for _, record := range packages {
			stream.Write(record)
			stream.WriteByte(10)
		}
		result, err := audit.GoPackageScopeFor(scope, r.GoVariant, imports, stream.Bytes())
		if err != nil {
			return nil, errPackageInput
		}
		byVariant[k] = result.Gaps
	}
	gaps := []audit.GoGap{}
	for _, v := range expected {
		k, _ := v.PackageVariantKey()
		if pending[k] {
			gaps = append(gaps, audit.GoGap{Kind: audit.GapMissing, Module: v.Module, Variant: k[1], Detail: "missing package observation"})
		}
		gaps = append(gaps, byVariant[k]...)
	}
	return gaps, nil
}
