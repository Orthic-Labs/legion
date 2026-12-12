package main

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/audit"
)

const goodRaw = `{"file":"a.sh","line":3,"code":2086,"message":"m","level":"info"}`

func candidate(path, line, rule, ordinal, raw string) string {
	digest, _ := audit.ShellRawDigest([]byte(raw))
	n, _ := strconv.Atoi(ordinal)
	id, _ := audit.ShellCandidateID("", n, digest)
	loc := `"path":` + path + `,"line":` + line
	return `{"id":"` + id + `",` + loc + `,"ruleId":` + rule +
		`,"evidence":[{` + loc + `,"rawFindingDigest":"` + digest + `"}]` +
		`,"source":{"tool":"shellcheck","rawFindingDigest":"` + digest + `","ruleId":` + rule +
		`,"recordOrdinal":` + ordinal + `,"raw":` + raw + `}}`
}

func TestChangedEvidenceCannotMatch(t *testing.T) {
	in := "[" + candidate(`"a.sh"`, "3", `"SC2086"`, "0", goodRaw) + "]"
	for _, change := range [][2]string{
		{`"rawFindingDigest":"`, `"rawFindingDigest":"changed`},
		{`"tool":"shellcheck","rawFindingDigest":"`, `"tool":"shellcheck","rawFindingDigest":"changed`},
		{`"recordOrdinal":0`, `"recordOrdinal":1`},
		{`"evidence":[{"path":"a.sh"`, `"evidence":[{"path":"b.sh"`},
		{`"id":`, `"unbound":`},
	} {
		data := strings.Replace(in, change[0], change[1], 1)
		got, err := compareCandidates([]byte(data), []string{"a.sh"})
		if err != nil || got.Matched != 0 || got.Mismatched+got.Unresolved != 1 {
			t.Fatalf("change %q: got %+v, err %v", change[0], got, err)
		}
	}
}

func TestCompareCandidates(t *testing.T) {
	selected := []string{"a.sh"}
	cases := []struct {
		name string
		in   string
		want candidateCounts
	}{
		{"empty array", `[]`, candidateCounts{}},
		{"recomputed ID with forged position", "[" + candidate(`"a.sh"`, "3", `"SC2086"`, "4", goodRaw) + "]", candidateCounts{Records: 1, Mismatched: 1}},
		{"duplicate candidate", "[" + candidate(`"a.sh"`, "3", `"SC2086"`, "0", goodRaw) + "," + candidate(`"a.sh"`, "3", `"SC2086"`, "0", goodRaw) + "]", candidateCounts{Records: 2, Matched: 1, Mismatched: 1}},
		{"match", `[` + candidate(`"a.sh"`, `3`, `"SC2086"`, `0`, goodRaw) + `]`, candidateCounts{Records: 1, Matched: 1}},
		{"line differs", `[` + candidate(`"a.sh"`, `4`, `"SC2086"`, `0`, goodRaw) + `]`, candidateCounts{Records: 1, Mismatched: 1}},
		{"rule differs", `[` + candidate(`"a.sh"`, `3`, `"SC1"`, `0`, goodRaw) + `]`, candidateCounts{Records: 1, Mismatched: 1}},
		{"path differs", `[` + candidate(`"b.sh"`, `3`, `"SC2086"`, `0`, goodRaw) + `]`, candidateCounts{Records: 1, Mismatched: 1}},
		{"negative ordinal", `[` + candidate(`"a.sh"`, `3`, `"SC2086"`, `-1`, goodRaw) + `]`, candidateCounts{Records: 1, Mismatched: 1}},
		{"invalid raw", `[` + candidate(`"a.sh"`, `3`, `"SC2086"`, `0`, `"x"`) + `]`, candidateCounts{Records: 1, Unresolved: 1}},
		{"missing ordinal", `[{"path":"a.sh","line":3,"ruleId":"SC2086","source":{"raw":` + goodRaw + `}}]`, candidateCounts{Records: 1, Unresolved: 1}},
		{"missing raw", `[{"path":"a.sh","line":3,"ruleId":"SC2086","source":{"recordOrdinal":0}}]`, candidateCounts{Records: 1, Unresolved: 1}},
		{"missing rule", `[{"path":"a.sh","line":3,"source":{"recordOrdinal":0,"raw":` + goodRaw + `}}]`, candidateCounts{Records: 1, Unresolved: 1}},
		{"missing source", `[{"path":"a.sh","line":3,"ruleId":"SC2086"}]`, candidateCounts{Records: 1, Unresolved: 1}},
		{"fractional ordinal", `[` + candidate(`"a.sh"`, `3`, `"SC2086"`, `1.5`, goodRaw) + `]`, candidateCounts{Records: 1, Unresolved: 1}},
		{"non object", `[1]`, candidateCounts{Records: 1, Unresolved: 1}},
		{"unselected", `[` + candidate(`"a.sh"`, `3`, `"SC2086"`, `0`, strings.Replace(goodRaw, "a.sh", "z.sh", 1)) + `]`, candidateCounts{Records: 1, Unresolved: 1}},
		{"null anchor unresolved record", `[` + candidate(`null`, `null`, `"shellcheck.unknown"`, `0`, `{"message":"m"}`) + `]`, candidateCounts{Records: 1, Unresolved: 1}},
		{"mixed", `[` + candidate(`"a.sh"`, `3`, `"SC2086"`, `0`, goodRaw) + `,` + candidate(`"a.sh"`, `9`, `"SC2086"`, `1`, goodRaw) + `,{}]`, candidateCounts{Records: 3, Matched: 1, Mismatched: 1, Unresolved: 1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := compareCandidates([]byte(tc.in), selected)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("got %+v want %+v", got, tc.want)
			}
		})
	}
}

func TestCompareCandidatesRejectsNonArray(t *testing.T) {
	for _, in := range []string{``, `null`, `{}`, `[`, `"x"`} {
		_, err := compareCandidates([]byte(in), []string{"a.sh"})
		if !errors.Is(err, audit.ErrShellReport) {
			t.Fatalf("%q: err %v", in, err)
		}
	}
}

func TestCompareCandidatesNoSelectionStaysUnresolved(t *testing.T) {
	in := `[` + candidate(`"a.sh"`, `3`, `"SC2086"`, `0`, goodRaw) + `]`
	got, err := compareCandidates([]byte(in), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Matched != 0 || got.Unresolved != 1 {
		t.Fatalf("got %+v", got)
	}
}

func TestCompareCandidatesErrorCarriesNoData(t *testing.T) {
	_, err := compareCandidates([]byte(`{"secret":"hunter2"`), nil)
	if err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Fatalf("err %v", err)
	}
}
