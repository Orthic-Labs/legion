package audit

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	journalMaxBytes = 64 << 20
	journalMaxLines = 100000
	journalMaxLine  = 1 << 20
)

// VerifyRunJournal verifies only persisted journal evidence. Caller authenticates
// planRaw & supplies custody key; this function never discovers either.
func VerifyRunJournal(run string, planRaw, key []byte) (map[string]any, error) {
	if strings.TrimSpace(run) == "" || filepath.IsAbs(run) == false {
		return nil, errors.New("journal run must be an absolute directory")
	}
	if len(key) == 0 {
		return nil, errors.New("journal key is required")
	}
	var plan struct {
		Seal struct {
			Digest string `json:"digest"`
		} `json:"seal"`
	}
	if err := json.Unmarshal(planRaw, &plan); err != nil || plan.Seal.Digest == "" {
		return nil, errors.New("plan seal digest is missing or invalid")
	}
	result := map[string]any{"status": "failed", "eventCount": 0, "defects": []string{}}
	defects := []string{}
	add := func(code, detail string) { defects = append(defects, "journal-defect:"+code+": "+detail) }
	eventsRaw, err := boundedRead(filepath.Join(run, "events.jsonl"), journalMaxBytes)
	if err != nil {
		add("unreadable", err.Error())
		result["defects"] = defects
		return result, nil
	}
	events, finalized, effective := parseJournalEvents(eventsRaw, plan.Seal.Digest, &defects)
	result["eventCount"] = len(events)
	result["finalized"] = finalized
	if effective != "" {
		result["effectivePlanDigest"] = effective
	}
	headRaw, err := boundedRead(filepath.Join(run, "events.head.json"), 16<<10)
	if err != nil {
		add("seal_missing", err.Error())
	} else {
		verifyJournalHead(headRaw, events, plan.Seal.Digest, &defects)
	}
	anchorRaw, err := boundedRead(filepath.Join(run, "journal-anchor.json"), 16<<10)
	if err != nil {
		add("anchor_missing", err.Error())
	} else {
		verifyJournalAnchor(anchorRaw, events, plan.Seal.Digest, key, &defects)
	}
	if report, e := boundedRead(filepath.Join(run, "report.json"), journalMaxBytes); e == nil && ValidateEvidenceJSON(report) == nil {
		var doc struct {
			Claims struct {
				JournalSealedAt struct {
					Sequence uint64 `json:"sequence"`
					Digest   string `json:"digest"`
				} `json:"journalSealedAt"`
			} `json:"claims"`
		}
		if json.Unmarshal(report, &doc) == nil && doc.Claims.JournalSealedAt.Digest != "" {
			c := doc.Claims.JournalSealedAt
			if c.Sequence == 0 || c.Sequence > uint64(len(events)) || events[c.Sequence-1].Digest != c.Digest {
				add("expected_head_mismatch", "report head is not present in journal")
			}
		}
		if got := bytesDigest(report); currentReportDigest(events) != "" && got != currentReportDigest(events) {
			add("report_digest_mismatch", "report is not the finalized journal payload")
		}
	} else {
		add("report_unavailable", "cannot read finalized report")
	}
	result["defects"] = defects
	if len(defects) == 0 {
		result["status"] = "verified"
		settled, kinds := map[string]string{}, map[string]string{}
		for _, event := range events {
			switch event.Kind {
			case "provider_finished", "provider_skipped", "provider_failed":
				settled[event.Subject] = event.PayloadDigest
				kinds[event.Subject] = event.Kind
			}
		}
		result["providerSettlements"] = settled
		result["providerOutcomes"] = kinds
		result["finalReportDigest"] = currentReportDigest(events)
	}
	return result, nil
}

type journalEvent struct {
	Sequence                                         uint64
	PreviousDigest                                   *string
	Digest, PlanDigest, Kind, Subject, PayloadDigest string
	At                                               uint64
}

func parseJournalEvents(raw []byte, plan string, defects *[]string) ([]journalEvent, bool, string) {
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) > journalMaxLines+1 {
		*defects = append(*defects, "journal-defect:limits: too many events")
		lines = lines[:journalMaxLines+1]
	}
	var out []journalEvent
	effective := plan
	finalized := false
	open, done := map[string]bool{}, map[string]bool{}
	var prev string
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			*defects = append(*defects, fmt.Sprintf("journal-defect:malformed: blank event at line %d", i+1))
			continue
		}
		if len(line) > journalMaxLine {
			*defects = append(*defects, "journal-defect:limits: event line too large")
			continue
		}
		var fields map[string]json.RawMessage
		if ValidateEvidenceJSON([]byte(line)) != nil || json.Unmarshal([]byte(line), &fields) != nil {
			*defects = append(*defects, fmt.Sprintf("journal-defect:malformed: line %d", i+1))
			continue
		}
		allowed := map[string]bool{"sequence": true, "previousDigest": true, "digest": true, "planDigest": true, "kind": true, "subject": true, "payloadDigest": true, "at": true}
		for k := range fields {
			if !allowed[k] {
				*defects = append(*defects, "journal-defect:malformed: unknown event field "+k)
			}
		}
		var e journalEvent
		if json.Unmarshal([]byte(line), &e) != nil || e.Subject == "" || e.PayloadDigest == "" || fields["at"] == nil || string(fields["at"]) == "null" || e.Sequence == 0 || e.Digest == "" || e.PlanDigest == "" || e.Kind == "" {
			*defects = append(*defects, fmt.Sprintf("journal-defect:malformed: line %d", i+1))
			continue
		}
		if e.Sequence != uint64(len(out)+1) {
			*defects = append(*defects, "journal-defect:sequence_gap: event sequence is not dense")
		}
		if (e.PreviousDigest == nil && prev != "") || (e.PreviousDigest != nil && *e.PreviousDigest != prev) {
			*defects = append(*defects, "journal-defect:previous_digest_mismatch: event chain is broken")
		}
		if eventDigest(e) != e.Digest {
			*defects = append(*defects, "journal-defect:digest_mismatch: event digest differs from content")
		}
		if len(out) == 0 && (e.Kind != "plan_frozen" || e.PlanDigest != plan) {
			*defects = append(*defects, "journal-defect:first_event_not_plan_frozen: first event is not bound to plan")
		}
		knownKind := map[string]bool{"plan_frozen": true, "provider_started": true, "provider_finished": true, "provider_failed": true, "provider_skipped": true, "retry_scheduled": true, "breaker_tripped": true, "fallback_used": true, "amendment_applied": true, "report_finalized": true, "report_updated": true, "run_resumed": true}
		if !knownKind[e.Kind] {
			*defects = append(*defects, "journal-defect:unsupported: event kind is not supported")
		}
		if len(out) > 0 && e.Kind == "plan_frozen" || !finalized && e.Kind == "report_updated" {
			*defects = append(*defects, "journal-defect:ordering: misplaced plan or report event")
		}
		if e.Kind == "amendment_applied" {
			if e.Subject != effective {
				*defects = append(*defects, "journal-defect:plan_mismatch: amendment predecessor differs")
			}
			effective = e.PlanDigest
		} else if e.PlanDigest != effective {
			*defects = append(*defects, "journal-defect:plan_mismatch: event plan differs")
		}
		if finalized && e.Kind != "report_updated" {
			*defects = append(*defects, "journal-defect:after_finalized: event follows finalization")
		}
		switch e.Kind {
		case "provider_started":
			if open[e.Subject] || done[e.Subject] {
				*defects = append(*defects, "journal-defect:ordering: provider started twice")
			}
			open[e.Subject] = true
		case "provider_finished", "provider_failed":
			if !open[e.Subject] {
				*defects = append(*defects, "journal-defect:ordering: provider closed without start")
			}
			delete(open, e.Subject)
			if e.Kind == "provider_finished" {
				done[e.Subject] = true
			}
		case "provider_skipped":
			if open[e.Subject] || done[e.Subject] {
				*defects = append(*defects, "journal-defect:ordering: provider skipped after activity")
			}
			done[e.Subject] = true
		case "report_finalized":
			if len(open) > 0 {
				*defects = append(*defects, "journal-defect:ordering: report finalized with open provider")
			}
			finalized = true
		}
		prev = e.Digest
		out = append(out, e)
	}
	if len(out) == 0 {
		effective = ""
	}
	if !finalized {
		*defects = append(*defects, "journal-defect:not_finalized: report_finalized is missing")
	}
	return out, finalized, effective
}

func eventDigest(e journalEvent) string {
	m := map[string]any{"at": e.At, "kind": e.Kind, "payloadDigest": e.PayloadDigest, "planDigest": e.PlanDigest, "previousDigest": e.PreviousDigest, "sequence": e.Sequence, "subject": e.Subject}
	b, _ := json.Marshal(m)
	digest, _ := CanonicalEvidenceDigest(b)
	return digest
}
func bytesDigest(b []byte) string { s := sha256.Sum256(b); return "sha256:" + hex.EncodeToString(s[:]) }
func currentReportDigest(es []journalEvent) string {
	for i := len(es) - 1; i >= 0; i-- {
		if es[i].Kind == "report_finalized" || es[i].Kind == "report_updated" {
			return es[i].PayloadDigest
		}
	}
	return ""
}
func boundedRead(path string, max int) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > int64(max) {
		return nil, errors.New("journal artifact absent, unsupported or oversized")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("journal artifact unreadable")
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !os.SameFile(st, info) {
		return nil, errors.New("journal artifact changed")
	}
	buf, err := io.ReadAll(io.LimitReader(f, int64(max)+1))
	if err != nil || len(buf) > max {
		return nil, errors.New("journal artifact unreadable or oversized")
	}
	return buf, nil
}

// Go struct decoding matches names case-insensitively. Require exact wire
// keys first so case variants cannot replace signed fields.
func exactJournalRecord(raw []byte, dest any, keys ...string) bool {
	var fields map[string]json.RawMessage
	if ValidateEvidenceJSON(raw) != nil || json.Unmarshal(raw, &fields) != nil || len(fields) != len(keys) {
		return false
	}
	for _, key := range keys {
		if fields[key] == nil || string(fields[key]) == "null" {
			return false
		}
	}
	return json.Unmarshal(raw, dest) == nil
}

func verifyJournalHead(raw []byte, es []journalEvent, plan string, defects *[]string) {
	var h struct {
		PlanDigest string  `json:"planDigest"`
		Sequence   uint64  `json:"sequence"`
		Digest     *string `json:"digest"`
		Finalized  bool    `json:"finalized"`
	}
	if !exactJournalRecord(raw, &h, "planDigest", "sequence", "digest", "finalized") {
		*defects = append(*defects, "journal-defect:seal_mismatch: invalid head")
		return
	}
	if h.PlanDigest != plan || h.Sequence != uint64(len(es)) || h.Sequence == 0 || h.Digest == nil || es[h.Sequence-1].Digest != *h.Digest {
		*defects = append(*defects, "journal-defect:seal_mismatch: head does not match journal")
	}
	if !h.Finalized || len(es) == 0 {
		*defects = append(*defects, "journal-defect:truncated: finalized head is empty")
	}
}
func verifyJournalAnchor(raw []byte, es []journalEvent, plan string, key []byte, defects *[]string) {
	var a struct {
		Format, PlanDigest, EffectivePlanDigest string
		Sequence                                uint64
		Digest, Signature                       string
	}
	if !exactJournalRecord(raw, &a, "format", "planDigest", "effectivePlanDigest", "sequence", "digest", "signature") {
		*defects = append(*defects, "journal-defect:anchor_invalid: invalid anchor")
		return
	}
	if a.Format != "audit-journal-anchor/v1" || a.PlanDigest != plan || a.Sequence != uint64(len(es)) || a.Sequence == 0 || es[a.Sequence-1].Digest != a.Digest || es[a.Sequence-1].PlanDigest != a.EffectivePlanDigest {
		*defects = append(*defects, "journal-defect:anchor_mismatch: anchor does not match journal")
	}
	m := map[string]any{"digest": a.Digest, "effectivePlanDigest": a.EffectivePlanDigest, "format": "audit-journal-anchor/v1", "planDigest": a.PlanDigest, "sequence": a.Sequence}
	b, _ := json.Marshal(m)
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("legion-audit-journal-anchor-v1\x00"))
	mac.Write(b)
	want := "hmac-sha256:" + hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(want), []byte(a.Signature)) {
		*defects = append(*defects, "journal-defect:anchor_signature: anchor signature is invalid")
	}
}
