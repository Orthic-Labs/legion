package audit

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// verifyLensReviewSet binds a risk-sampled packet to frozen coverage. Promotion
// lists are read only from the run's provider-owned, bounded artifact.
func verifyLensReviewSet(run, provider string, plan, packet map[string]any, denominator []string) error {
	if strings.TrimSpace(run) == "" || strings.TrimSpace(provider) == "" || plan == nil || packet == nil {
		return errors.New("lens review binding requires run, provider, plan, and packet")
	}
	providers, _ := nestedMap(plan, "nativePlan", "plan")
	items := anySlice(providers["providers"])
	var coverage map[string]any
	for _, raw := range items {
		p, _ := raw.(map[string]any)
		if p["id"] != provider {
			continue
		}
		config, _ := p["configuration"].(map[string]any)
		coverage, _ = config["coverage"].(map[string]any)
		break
	}
	if coverage == nil || coverage["mode"] != "risk-sampled" {
		return nil
	}
	reviewSet := stringListStrict(coverage["reviewSet"])
	frozenDigest, _ := coverage["reviewSetDigest"].(string)
	mandatory := map[string]bool{}
	if strata := anySlice(coverage["strata"]); strata != nil {
		for _, raw := range strata {
			row, _ := raw.(map[string]any)
			if row["name"] == "mandatory" {
				for _, path := range stringListStrict(row["paths"]) {
					mandatory[path] = true
				}
			}
		}
	}
	carried, _ := packet["excerptCoverage"].(map[string]any)
	if carried == nil || carried["coverageMode"] != "risk-sampled" {
		return fmt.Errorf("lens packet for %s does not carry the frozen risk-sampled review set", provider)
	}
	if carried["reviewSetDigest"] != frozenDigest || numberValue(carried["reviewSetCount"]) != len(reviewSet) {
		return fmt.Errorf("lens packet for %s review set differs from the frozen plan", provider)
	}
	promoted, displaced, err := loadLensPromotion(run, provider, carried)
	if err != nil {
		return err
	}
	denom := map[string]bool{}
	for _, path := range denominator {
		denom[path] = true
	}
	for _, path := range promoted {
		if !denom[path] || contains(reviewSet, path) {
			return fmt.Errorf("lens packet for %s promotes a path outside the frozen denominator or already in the review set", provider)
		}
	}
	for _, path := range displaced {
		if !contains(reviewSet, path) || mandatory[path] {
			return fmt.Errorf("lens packet for %s displaces a path outside the frozen sampled set or a mandatory path", provider)
		}
	}
	if effective, ok := carried["effectiveReviewSetDigest"].(string); ok {
		want, err := reviewSetDigest(reviewSet, displaced, promoted)
		if err != nil || effective != want {
			return fmt.Errorf("lens packet for %s effective review set does not match the frozen review set, displaced and promoted paths", provider)
		}
	}
	return nil
}

func loadLensPromotion(run, provider string, carried map[string]any) ([]string, []string, error) {
	ref, refOK := carried["promotionRef"].(string)
	digest, digestOK := carried["promotionDigest"].(string)
	pc, dc, uc := numberValue(carried["promotedCount"]), numberValue(carried["displacedCount"]), numberValue(carried["unpromotedCount"])
	if !refOK && !digestOK {
		if pc != 0 || dc != 0 || uc != 0 {
			return nil, nil, fmt.Errorf("lens packet for %s counts promoted, displaced or unpromoted paths but names no promotion file", provider)
		}
		return nil, nil, nil
	}
	wantRef := "promotion." + provider + ".json"
	if !refOK || !digestOK || ref != wantRef {
		return nil, nil, fmt.Errorf("lens packet for %s has invalid promotion file reference", provider)
	}
	raw, err := boundedRead(filepath.Join(run, ref), 64<<20)
	if err != nil {
		return nil, nil, fmt.Errorf("promotion file %s for %s is missing or unreadable", ref, provider)
	}
	doc, err := decodeVerifyDocument(raw)
	if err != nil {
		return nil, nil, fmt.Errorf("promotion file %s for %s is malformed", ref, provider)
	}
	promoted, displaced, unpromoted := stringListStrict(doc["promoted"]), stringListStrict(doc["displaced"]), stringListStrict(doc["unpromoted"])
	findings := doc["findings"]
	want, err := promotionDigest(promoted, displaced, unpromoted, findings)
	if err != nil || digest != want || doc["digest"] != want {
		return nil, nil, fmt.Errorf("promotion file %s for %s does not match the packet's promotionDigest", ref, provider)
	}
	if len(promoted) != pc || len(displaced) != dc || len(unpromoted) != uc {
		return nil, nil, fmt.Errorf("promotion file %s for %s disagrees with the packet's promotion counts", ref, provider)
	}
	return promoted, displaced, nil
}

func promotionDigest(promoted, displaced, unpromoted []string, findings any) (string, error) {
	b, err := json.Marshal(map[string]any{"promoted": promoted, "displaced": displaced, "unpromoted": unpromoted, "findings": findings})
	if err != nil {
		return "", err
	}
	return canonicalResultDigest(b)
}

func reviewSetDigest(review, displaced, promoted []string) (string, error) {
	set := map[string]bool{}
	for _, p := range review {
		set[p] = true
	}
	for _, p := range displaced {
		delete(set, p)
	}
	for _, p := range promoted {
		set[p] = true
	}
	paths := make([]string, 0, len(set))
	for p := range set {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	b, err := json.Marshal(paths)
	if err != nil {
		return "", err
	}
	return canonicalResultDigest(b)
}

func stringListStrict(v any) []string {
	out := []string{}
	for _, raw := range anySlice(v) {
		if s, ok := raw.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
func numberValue(v any) int {
	switch n := v.(type) {
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	case float64:
		return int(n)
	case int:
		return n
	}
	return 0
}
