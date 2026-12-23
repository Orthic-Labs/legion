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

// supportingSpans are the passages an evidence row names as its support, given as one string or a list.
func supportingSpans(row map[string]any) []string {
	if one, _ := row["supporting_span"].(string); one != "" {
		return []string{one}
	}
	return stringRefs(row["supporting_span"])
}

func trimDigest(s string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "sha256:")
}

// ledgerClusters groups evidence rows into origins: shared DOI, PMID, URL, registrable domain or near-duplicate body.
// The last result holds the kinds of paper identifier of each origin.
func ledgerClusters(evidence []map[string]any) (map[string]string, []any, map[string][3]bool) {
	items := make([]originItem, len(evidence))
	for i, r := range evidence {
		it := originItem{text: sourceText(r)}
		if raw, _ := r["url"].(string); raw != "" {
			if u, self, _ := classifyURI(strings.TrimSpace(raw)); u != nil && !self {
				it.keys, it.domain = uriKeys(u)
			}
		}
		ids := idKeys(r)
		it.paper = identifiedPaper(it.keys, ids, it.text)
		it.keys = append(it.keys, ids...)
		items[i] = it
	}
	roots := clusterOrigins(items)
	names := map[int]string{}
	of := map[string]string{}
	members, keys := map[string][]string{}, map[string][]string{}
	var order []string
	for i, r := range evidence {
		name, ok := names[roots[i]]
		if !ok {
			name = fmt.Sprintf("cluster-%d", len(names)+1)
			names[roots[i]] = name
			order = append(order, name)
		}
		keys[name] = append(keys[name], items[i].keys...)
		if id, _ := r["id"].(string); id != "" {
			of[id] = name
			members[name] = append(members[name], id)
		}
	}
	list, kinds := make([]any, 0, len(order)), map[string][3]bool{}
	for _, name := range order {
		kinds[name] = idKinds(keys[name])
		list = append(list, map[string]any{"id": name, "source_ids": members[name]})
	}
	return of, list, kinds
}

type claimState struct {
	id, ctype       string
	reasons, notes  []string
	declared, level int
	sources         map[string]string
	text            string
	reviewed        string // the source whose passage a current review found supporting
	partly          bool
}

// support is what the ledger can say about a claim. A caller's "supported" without a current review of the
// cited passage is only a claim that nobody has reviewed.
func (st *claimState) support(declared string) string {
	switch {
	case declared != "" && declared != "supported" && declared != "unreviewed":
		return declared
	case st.reviewed == "" || len(st.reasons) > 0:
		return "unreviewed"
	case st.partly:
		return "partially-supported"
	}
	return "supported"
}

func medicalClaim(c map[string]any) bool {
	if d, _ := c["domain"].(string); d == "medical" {
		return true
	}
	return c["study_design"] != nil || c["pico"] != nil
}

// reviewReasons checks a host semantic review verdict against the current claim text, source bytes and the
// passage it was made on, so that moving or replacing the support makes the judgment stale.
func reviewReasons(rv any, c map[string]any, refs []string, rows map[string]map[string]any, shas map[string]string) []string {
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
		if passage, _ := m["passage"].(string); strings.TrimSpace(passage) == "" {
			out = append(out, "semantic_review must quote the passage it judged")
		} else if !strings.Contains(sourceText(rows[sid]), passage) {
			out = append(out, "stale semantic_review: the passage is not in the source text")
		} else if spans := supportingSpans(rows[sid]); len(spans) > 0 && !contains(spans, passage) {
			out = append(out, "stale semantic_review: the passage is not the source's current supporting_span")
		}
		if at, _ := m["locator"].(string); at != idString(rows[sid]["locator"]) {
			out = append(out, "stale semantic_review: locator differs from the source's locator")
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

func ledgerViews(claims []map[string]any, support map[string]string) map[string]any {
	byStatus := map[string][]string{}
	stances := map[string]map[string][]string{}
	for _, c := range claims {
		id, _ := c["id"].(string)
		if id == "" {
			continue
		}
		byStatus[support[id]] = append(byStatus[support[id]], id)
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

func addTo(list *[]string, s string) {
	if !contains(*list, s) {
		*list = append(*list, s)
	}
}

// CheckLedger is the one ledger validator, shared by ledger-check and ledger-render.
func CheckLedger(evidence, claims []map[string]any) map[string]any {
	ok := true
	ids := map[string]bool{}
	shas := map[string]string{}
	primary := map[string]bool{}
	rows := map[string]map[string]any{}
	clusterOf, clusterList, kinds := ledgerClusters(evidence)
	ev := make([]any, 0, len(evidence))
	for _, r := range evidence {
		id, _ := r["id"].(string)
		reasons := []string{}
		if id == "" || ids[id] {
			reasons = append(reasons, "missing or duplicate id")
		}
		if id != "" {
			ids[id], rows[id] = true, r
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
		clusters, primaryClusters, anyPrimary, listed := []string{}, []string{}, false, map[string]bool{}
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
			addTo(&clusters, clusterOf[sid])
			// A source that is primary for one kind of claim is an ordinary source for every other kind.
			if only := stringRefs(rows[sid]["primary_for"]); primary[sid] && (len(only) == 0 || contains(only, st.ctype)) {
				anyPrimary = true
				addTo(&primaryClusters, clusterOf[sid])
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
		} else if apart, unsure := confirmedOrigins(clusters, kinds); len(unsure) > 0 && len(apart) == 1 {
			limit(2, "the cited papers share no kind of identifier and may be one study")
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
		if studies, _ := confirmedOrigins(primaryClusters, kinds); medicalClaim(r) && len(studies) < 2 {
			limit(2, "high confidence in medical claims needs two independent primary studies")
		}
		if rv, present := r["semantic_review"]; present {
			why := reviewReasons(rv, r, refs, rows, shas)
			st.reasons = append(st.reasons, why...)
			if m, _ := rv.(map[string]any); len(why) == 0 {
				st.reviewed, st.partly = idString(m["source_id"]), m["verdict"] == "partially-supported"
			}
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
	support, unreviewed := map[string]string{}, []string{}
	for i, st := range states {
		status := "ok"
		if len(st.reasons) > 0 {
			status = "block"
			ok = false
		}
		declared, _ := claims[i]["status"].(string)
		state := st.support(declared)
		support[st.id] = state
		if st.reviewed == "" {
			unreviewed = append(unreviewed, st.id)
		}
		others := []string{}
		for _, sid := range stringRefs(claims[i]["source_ids"]) {
			if st.reviewed != "" && sid != st.reviewed {
				others = append(others, sid)
			}
		}
		cls = append(cls, map[string]any{"id": st.id, "verdict": status, "support": state, "reviewed_source": st.reviewed, "unreviewed_sources": others, "reasons": st.reasons, "confidence": confidenceName[st.declared], "confidence_effective": confidenceName[st.level], "confidence_notes": st.notes, "binding": map[string]any{"claim_text_sha256": digest([]byte(st.text)), "sources": st.sources}})
	}
	return map[string]any{"overall_ok": ok, "evidence": ev, "claims": cls, "clusters": clusterList, "evidence_verdicts": ev, "verdicts": cls, "views": ledgerViews(claims, support),
		"checked": "structure and hashes; support is the host's judgment and only for the claims it reviewed", "unreviewed_claims": unreviewed, "all_claims_reviewed": len(unreviewed) == 0}
}
