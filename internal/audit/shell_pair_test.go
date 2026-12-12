package audit

import (
	"encoding/json"
	"testing"
)

func pairReport(raws ...string) ShellReport {
	var r ShellReport
	for i, s := range raws {
		r.Records = append(r.Records, ShellRecord{Ordinal: i, Raw: json.RawMessage(s)})
	}
	return r
}

func pairStatuses(r ShellPairResult) map[int]string {
	m := map[int]string{}
	for _, e := range r.Entries {
		m[e.Ordinal] = e.Status
	}
	return m
}

func TestCompareShellPairsWhitespaceMatchesKeyOrderDiffers(t *testing.T) {
	rep := pairReport(`{"file":"a.sh","line":1}`, `{"file":"b.sh","line":2}`)
	per := []ShellPersistedRaw{
		{Ordinal: 1, Raw: json.RawMessage(`{"line":2,"file":"b.sh"}`)}, // serde preserve_order keeps key order
		{Ordinal: 0, Raw: json.RawMessage(`{"file": "a.sh", "line": 1}`)},
	}
	res := CompareShellPairs(rep, per)
	st := pairStatuses(res)
	if st[0] != ShellPairMatch || st[1] != ShellPairDifferent || res.Complete {
		t.Fatalf("unexpected %+v", res)
	}
}

func TestCompareShellPairsStatuses(t *testing.T) {
	rep := pairReport(
		`{"a":1}`,   // 0 match
		`{"a":2}`,   // 1 different
		`{"a":1.5}`, // 2 non-digestible report
		`{"a":4}`,   // 3 missing
		`{"a":5}`,   // 4 duplicate persisted
	)
	per := []ShellPersistedRaw{
		{Ordinal: 0, Raw: json.RawMessage(`{"a":1}`)},
		{Ordinal: 1, Raw: json.RawMessage(`{"a":3}`)},
		{Ordinal: 2, Raw: json.RawMessage(`{"a":1.5}`)},
		{Ordinal: 4, Raw: json.RawMessage(`{"a":5}`)},
		{Ordinal: 4, Raw: json.RawMessage(`{"a":5}`)},
		{Ordinal: 7, Raw: json.RawMessage(`{"a":7}`)},
		{Ordinal: -1, Raw: json.RawMessage(`{"a":8}`)},
	}
	res := CompareShellPairs(rep, per)
	want := map[int]string{
		-1: ShellPairExtra, 0: ShellPairMatch, 1: ShellPairDifferent,
		2: ShellPairNonDigestible, 3: ShellPairMissing, 4: ShellPairDuplicate, 7: ShellPairExtra,
	}
	got := pairStatuses(res)
	if len(got) != len(want) {
		t.Fatalf("entries %+v", res.Entries)
	}
	for o, s := range want {
		if got[o] != s {
			t.Errorf("ordinal %d = %q, want %q", o, got[o], s)
		}
	}
	if res.Complete {
		t.Error("Complete with failures")
	}
	if res.Entries[0].Ordinal != -1 || res.Entries[len(res.Entries)-1].Ordinal != 7 {
		t.Errorf("not sorted: %+v", res.Entries)
	}
	if res.Count(ShellPairExtra) != 2 {
		t.Errorf("extra count %d", res.Count(ShellPairExtra))
	}
}

func TestCompareShellPairsDetails(t *testing.T) {
	rep := pairReport(`{"a":1.5}`, `{"a":1}`, `{"a":2.5}`)
	per := []ShellPersistedRaw{
		{Ordinal: 0, Raw: json.RawMessage(`{"a":1}`)},
		{Ordinal: 1, Raw: json.RawMessage(`not json`)},
		{Ordinal: 2, Raw: json.RawMessage(`{"a":2.5}`)},
	}
	res := CompareShellPairs(rep, per)
	wantDetail := []string{"report", "persisted", "both"}
	for i, e := range res.Entries {
		if e.Status != ShellPairNonDigestible || e.Detail != wantDetail[i] {
			t.Errorf("entry %d = %+v", i, e)
		}
		if e.ReportDigest != "" && i != 1 {
			t.Errorf("entry %d keeps a digest of a non-digestible record", i)
		}
	}
}

func TestCompareShellPairsDuplicateReportOrdinal(t *testing.T) {
	rep := ShellReport{Records: []ShellRecord{
		{Ordinal: 0, Raw: json.RawMessage(`{"a":1}`)},
		{Ordinal: 0, Raw: json.RawMessage(`{"a":1}`)},
	}}
	res := CompareShellPairs(rep, []ShellPersistedRaw{{Ordinal: 0, Raw: json.RawMessage(`{"a":1}`)}})
	if len(res.Entries) != 1 || res.Entries[0].Status != ShellPairDuplicate || res.Entries[0].Detail != "report" {
		t.Fatalf("%+v", res.Entries)
	}
}

func TestCompareShellPairsEmptyAndLimitations(t *testing.T) {
	res := CompareShellPairs(ShellReport{}, nil)
	if !res.Complete || len(res.Entries) != 0 {
		t.Fatalf("%+v", res)
	}
	if len(ShellPairLimitations) == 0 {
		t.Fatal("limitations empty")
	}
}
