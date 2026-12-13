package audit

import (
	"encoding/json"
	"testing"
)

func TestCompareShellGapsExtractsOnlySelectedUnexamined(t *testing.T) {
	obs := ShellObservation{CoverageGaps: []json.RawMessage{
		json.RawMessage(`{"kind":"scanner-input-unexamined","path":"a.sh"}`),
		json.RawMessage(`{"kind":"scanner-input-unreadable","path":"b.sh"}`),
		json.RawMessage(`{"kind":"future-scanner-gap"}`),
	}}
	got, err := CompareShellGaps(obs, []string{"a.sh"})
	if err != nil || len(got.Unexamined) != 1 || got.Unexamined[0] != "a.sh" || got.Unresolved != 1 || got.Known["scanner-input-unreadable"] != 1 || len(got.Unexpected) != 1 || got.Unexpected[0] != "b.sh" {
		t.Fatalf("got=%+v err=%v", got, err)
	}
}

func TestCompareShellGapsRejectsMalformedPaths(t *testing.T) {
	for _, raw := range []json.RawMessage{
		json.RawMessage(`{"kind":"scanner-input-unexamined","path":"../a.sh"}`),
		json.RawMessage(`{"kind":"scanner-input-unexamined","path":null}`),
		json.RawMessage(`{"kind":"scanner-input-unexamined","path":"dir/a:b.sh"}`),
		json.RawMessage(`{"kind":"scanner-output-invalid","paths":["../outside"]}`),
	} {
		if _, err := CompareShellGaps(ShellObservation{CoverageGaps: []json.RawMessage{raw}}, []string{"a.sh"}); err == nil {
			t.Fatalf("accepted malformed gap: %s", raw)
		}
	}
	if _, err := CompareShellGaps(ShellObservation{}, []string{"../a.sh"}); err == nil {
		t.Fatal("accepted malformed selected path")
	}
}

func TestShellGapContradictionsRemainVisible(t *testing.T) {
	gap := json.RawMessage(`{"kind":"scanner-input-unexamined","path":"one.sh"}`)
	extra := json.RawMessage(`{"kind":"scanner-input-unexamined","path":"two.sh"}`)
	obs := ShellObservation{CoverageGaps: []json.RawMessage{gap, gap, extra}}
	got, err := CompareShellGaps(obs, []string{"one.sh"})
	if err != nil || len(got.Unexamined) != 1 || len(got.Duplicates) != 1 || len(got.Unexpected) != 1 || got.Known["scanner-input-unexamined"] != 3 {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := CompareShellGaps(obs, []string{"one.sh", "one.sh"}); err == nil {
		t.Fatal("duplicate selection")
	}
}
