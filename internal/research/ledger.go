package research

import (
	"fmt"
	"sort"
	"strings"
)

var (
	primaryClaimTypes = map[string]bool{"price": true, "feature": true, "legal": true, "case-law": true, "benchmark": true, "regulatory": true, "guideline": true}
	confidenceRank    = map[string]int{"low": 1, "medium": 2, "high": 3}
	confidenceName    = []string{"", "low", "medium", "high"}
	reviewVerdicts    = []string{"supported", "partially-supported", "unsupported", "contradicted", "insufficient", "wrong-population"}
	reviewBlocking    = []string{"unsupported", "contradicted", "insufficient", "wrong-population"}
)

func emptyValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	case []string:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	}
	return false
}

func sourceText(r map[string]any) string {
	for _, k := range []string{"body_plain", "evidence_text", "located_text", "quote_or_paraphrase"} {
		if s, _ := r[k].(string); strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

func stringRefs(v any) []string {
	var out []string
	switch x := v.(type) {
	case []string:
		out = append(out, x...)
	case []any:
		for _, e := range x {
			s, _ := e.(string)
			out = append(out, s)
		}
	}
	return out
}

func trimDigest(s string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "sha256:")
}

// ledgerClusters groups evidence rows into origins: shared DOI, PMID, URL, registrable domain or near-duplicate body.
func ledgerClusters(evidence []map[string]any) (map[string]string, []any) {
	items := make([]originItem, len(evidence))
	for i, r := range evidence {
		it := originItem{text: sourceText(r)}
		if raw, _ := r["url"].(string); raw != "" {
			if u, self, _ := classifyURI(strings.TrimSpace(raw)); u != nil && !self {
				it.keys, it.domain = uriKeys(u)
			}
		}
		it.keys = append(it.keys, idKeys(r)...)
		items[i] = it
	}
	roots := clusterOrigins(items)
	names := map[int]string{}
	of := map[string]string{}
	members := map[string][]string{}
	var order []string
	for i, r := range evidence {
		name, ok := names[roots[i]]
		if !ok {
			name = fmt.Sprintf("cluster-%d", len(names)+1)
			names[roots[i]] = name
			order = append(order, name)
		}
		if id, _ := r["id"].(string); id != "" {
			of[id] = name
			members[name] = append(members[name], id)
		}
	}
	list := make([]any, 0, len(order))
	for _, name := range order {
		list = append(list, map[string]any{"id": name, "source_ids": members[name]})
	}
	return of, list
}

type claimState struct {
	id, ctype       string
	reasons, notes  []string
	declared, level int
	sources         map[string]string
	text            string
}

func medicalClaim(c map[string]any) bool {
	if d, _ := c["domain"].(string); d == "medical" {
		return true
	}
	return c["study_design"] != nil || c["pico"] != nil
}

// reviewReasons checks a host semantic review verdict against the current claim text and source bytes.
func reviewReasons(rv any, c map[string]any, refs []string, shas map[string]string) []string {
	m, ok := rv.(map[string]any)
	if !ok {
		return []string{"semantic_review must be an object"}
	}
	var out []string
	verdict, _ := m["verdict"].(string)
	if !contains(reviewVerdicts, verdict) {
		out = append(out, "semantic_review verdict is not recognised: "+verdict)
	}
	sid, _ := m["source_id"].(string)
	if !contains(refs, sid) {
		out = append(out, "semantic_review source_id is not cited by the claim")
	} else if sha, known := shas[sid]; known {
		got, _ := m["source_sha256"].(string)
		if trimDigest(got) != sha {
			out = append(out, "stale semantic_review: source changed since the review")
		}
	}
	text, _ := c["text"].(string)
	got, _ := m["claim_text_sha256"].(string)
	if trimDigest(got) != digest([]byte(text)) {
		out = append(out, "stale semantic_review: claim text changed since the review")
	}
	if contains(reviewBlocking, verdict) {
		out = append(out, "semantic_review verdict is "+verdict)
	}
	return out
}

func ledgerViews(claims []map[string]any) map[string]any {
	byStatus := map[string][]string{}
	stances := map[string]map[string][]string{}
	for _, c := range claims {
		id, _ := c["id"].(string)
		if id == "" {
			continue
		}
		status, _ := c["status"].(string)
		if status == "" {
			status = "supported"
		}
		byStatus[status] = append(byStatus[status], id)
		topic, _ := c["topic"].(string)
		stance, _ := c["stance"].(string)
		if topic != "" && stance != "" {
			if stances[topic] == nil {
				stances[topic] = map[string][]string{}
			}
			stances[topic][stance] = append(stances[topic][stance], id)
		}
	}
	topics := make([]string, 0, len(stances))
	for t := range stances {
		topics = append(topics, t)
	}
	sort.Strings(topics)
	contradictions := []any{}
	for _, t := range topics {
		if len(stances[t]) > 1 {
			contradictions = append(contradictions, map[string]any{"topic": t, "stances": stances[t]})
		}
	}
	return map[string]any{"by_status": byStatus, "contradictions": contradictions}
}

// CheckLedger is the one ledger validator, shared by ledger-check and ledger-render.
func CheckLedger(evidence, claims []map[string]any) map[string]any {
	ok := true
	ids := map[string]bool{}
	shas := map[string]string{}
	primary := map[string]bool{}
	clusterOf, clusterList := ledgerClusters(evidence)
	ev := make([]any, 0, len(evidence))
	for _, r := range evidence {
		id, _ := r["id"].(string)
		reasons := []string{}
		if id == "" || ids[id] {
			reasons = append(reasons, "missing or duplicate id")
		}
		if id != "" {
			ids[id] = true
		}
		for _, k := range []string{"url", "publisher", "retrieved_at", "locator", "suggested_by", "seed_chain"} {
			if emptyValue(r[k]) {
				reasons = append(reasons, "missing "+k)
			}
		}
		if s, isString := r["retrieved_at"].(string); isString && s != "" && !isoTime(s) {
			reasons = append(reasons, "retrieved_at must be an ISO date or RFC 3339 time")
		}
		if r["instructionPolicy"] != "data_only" {
			reasons = append(reasons, "instructionPolicy must be data_only")
		}
		text := sourceText(r)
		sha := ""
		if text == "" {
			reasons = append(reasons, "missing opened passage text")
		} else {
			sha = digest([]byte(text))
		}
		if given, present := r["source_sha256"]; present {
			if s, _ := given.(string); trimDigest(s) != sha {
				reasons = append(reasons, "source_sha256 does not match the passage text")
			}
		}
		substitution, _ := r["body_substitution"].(string)
		substituted := truthyValue(r["body_is_not_from_source"])
		if substituted && strings.TrimSpace(substitution) == "" {
			reasons = append(reasons, "body replaced without a body_substitution disclosure")
		}
		if !substituted && strings.TrimSpace(substitution) != "" {
			reasons = append(reasons, "body_substitution given without body_is_not_from_source")
		}
		for _, k := range []string{"source_type", "kind", "provider", "evidence_status", "type"} {
			if s, _ := r[k].(string); leadOnlyValues[strings.ToLower(strings.TrimSpace(s))] {
				reasons = append(reasons, "lead-only source: "+k+" is "+s)
			}
		}
		if role, _ := r["source_role"].(string); strings.EqualFold(role, "primary") || r["is_primary"] == true {
			primary[id] = true
		}
		shas[id] = sha
		status := "ok"
		if len(reasons) > 0 {
			status = "block"
			ok = false
		}
		ev = append(ev, map[string]any{"id": id, "verdict": status, "reasons": reasons, "source_sha256": sha, "independence_cluster": clusterOf[id]})
	}

	states := make([]*claimState, len(claims))
	index := map[string]int{}
	for i, r := range claims {
		st := &claimState{reasons: []string{}, notes: []string{}, sources: map[string]string{}}
		states[i] = st
		st.id, _ = r["id"].(string)
		if st.id == "" {
			st.reasons = append(st.reasons, "missing id")
		} else if _, dup := index[st.id]; dup {
			st.reasons = append(st.reasons, "duplicate id")
		} else {
			index[st.id] = i
		}
		st.ctype, _ = r["claim_type"].(string)
		if !validLedgerClaimTypes[st.ctype] {
			st.reasons = append(st.reasons, fmt.Sprintf("unknown claim_type: %q", st.ctype))
		}
		st.text, _ = r["text"].(string)
		if strings.TrimSpace(st.text) == "" {
			st.reasons = append(st.reasons, "missing claim text")
		}
		conf, _ := r["confidence"].(string)
		if conf == "" {
			conf = "low"
		} else if confidenceRank[conf] == 0 {
			st.reasons = append(st.reasons, "invalid confidence")
			conf = "low"
		}
		if status, _ := r["status"].(string); status != "" && !validLedgerStatuses[status] {
			st.reasons = append(st.reasons, "invalid status")
		}
		asOf, _ := r["as_of"].(string)
		if asOf == "" {
			asOf, _ = r["as_of_date"].(string)
		}
		if !isoDate(asOf) {
			st.reasons = append(st.reasons, "missing or invalid as_of date")
		}
		refs := stringRefs(r["source_ids"])
		if len(refs) == 0 {
			st.reasons = append(st.reasons, "missing source_ids")
		}
		clusters, primaryClusters, anyPrimary, listed := map[string]bool{}, map[string]bool{}, false, map[string]bool{}
		for _, sid := range refs {
			if listed[sid] {
				st.reasons = append(st.reasons, "duplicate source id in claim: "+sid)
			}
			listed[sid] = true
			if !ids[sid] {
				st.reasons = append(st.reasons, "source id not found: "+sid)
				continue
			}
			st.sources[sid] = shas[sid]
			clusters[clusterOf[sid]] = true
			if primary[sid] {
				anyPrimary = true
				primaryClusters[clusterOf[sid]] = true
			}
		}
		if primaryClaimTypes[st.ctype] && !anyPrimary {
			st.reasons = append(st.reasons, st.ctype+" claims require a primary source (source_role: primary)")
		}
		st.declared = confidenceRank[conf]
		st.level = st.declared
		limit := func(to int, why string) {
			if st.level > to {
				st.level = to
				st.notes = append(st.notes, "confidence capped at "+confidenceName[to]+": "+why)
			}
		}
		if len(refs) > 1 && len(clusters) == 1 {
			limit(2, "all cited sources share one origin")
		}
		if st.ctype == "mechanistic" {
			limit(2, "mechanistic claims")
		}
		if st.ctype == "case-law" {
			if asOfCurrent, _ := r["current_as_of"].(string); !isoDate(asOfCurrent) {
				limit(1, "case-law claim without a valid current_as_of date")
			}
			if nt, _ := r["negative_treatment"].(string); strings.EqualFold(nt, "overruled") || strings.EqualFold(nt, "doubted") {
				limit(1, "negative treatment "+nt)
			}
		}
		if medicalClaim(r) && len(primaryClusters) < 2 {
			limit(2, "high confidence in medical claims needs two independent primary studies")
		}
		if rv, present := r["semantic_review"]; present {
			st.reasons = append(st.reasons, reviewReasons(rv, r, refs, shas)...)
		}
	}
	for i, r := range claims {
		if states[i].ctype != "recommendation" {
			continue
		}
		for _, sid := range stringRefs(r["supporting_claim_ids"]) {
			j, found := index[sid]
			if !found {
				states[i].reasons = append(states[i].reasons, "supporting claim not found: "+sid)
			} else if states[j].level < states[i].level {
				states[i].level = states[j].level
				states[i].notes = append(states[i].notes, "confidence capped at "+confidenceName[states[j].level]+": weakest supporting claim "+sid)
			}
		}
	}
	cls := make([]any, 0, len(claims))
	for _, st := range states {
		status := "ok"
		if len(st.reasons) > 0 {
			status = "block"
			ok = false
		}
		cls = append(cls, map[string]any{"id": st.id, "verdict": status, "reasons": st.reasons, "confidence": confidenceName[st.declared], "confidence_effective": confidenceName[st.level], "confidence_notes": st.notes, "binding": map[string]any{"claim_text_sha256": digest([]byte(st.text)), "sources": st.sources}})
	}
	return map[string]any{"overall_ok": ok, "evidence": ev, "claims": cls, "clusters": clusterList, "evidence_verdicts": ev, "verdicts": cls, "views": ledgerViews(claims)}
}
