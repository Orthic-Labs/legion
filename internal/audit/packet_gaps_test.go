package audit

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestRequiredPacketGaps(t *testing.T) {
	cases := []struct {
		name     string
		provider string
		packet   string
		want     []string
	}{
		{"empty non-adjudicator", "other", `{}`, []string{}},
		{"adjudicator missing candidates", AdjudicatorProviderID, `{}`, []string{"scanner-candidates-unavailable"}},
		{"adjudicator null candidates", AdjudicatorProviderID, `{"scannerCandidates":null}`, []string{"scanner-candidates-unavailable"}},
		{"adjudicator present candidates", AdjudicatorProviderID, `{"scannerCandidates":[]}`, []string{}},
		{"other provider ignores candidates", "other", `{"scannerCandidates":null}`, []string{}},
		{"trigger unfrozen and paths", "p",
			`{"triggerEvidence":{"binding":"unfrozen","unavailablePaths":["a.go",3,"b.go"]}}`,
			[]string{"trigger-evidence-unfrozen", "trigger-check-unavailable:a.go", "trigger-check-unavailable:b.go"}},
		{"trigger frozen", "p", `{"triggerEvidence":{"binding":"frozen"}}`, []string{}},
		{"trigger null", "p", `{"triggerEvidence":null}`, []string{}},
		{"omitted with defaults", "p",
			`{"excerptCoverage":{"omittedPaths":[{"path":"x","reason":"big"},{"path":7},"junk"]}}`,
			[]string{
				"reasoning-materialization-omitted:x:big",
				"reasoning-materialization-omitted:unknown:unknown",
				"reasoning-materialization-omitted:unknown:unknown",
			}},
		{"truncated", "p", `{"excerptCoverage":{"truncatedPaths":["t1",null,"t2"]}}`,
			[]string{"reasoning-materialization-truncated:t1", "reasoning-materialization-truncated:t2"}},
		{"part ceiling set", "p", `{"part":{"overCeiling":{"n":1}}}`, []string{"reasoning-materialization-part-ceiling"}},
		{"part ceiling false still gaps", "p", `{"part":{"overCeiling":false}}`, []string{"reasoning-materialization-part-ceiling"}},
		{"part ceiling null", "p", `{"part":{"overCeiling":null}}`, []string{}},
		{"routing partitions", "p",
			`{"candidateRouting":{"partitions":[{"status":"domain-review-unavailable","domain":"sec"},{"status":"domain-review-unavailable"},{"status":"ok","domain":"z"}]}}`,
			[]string{"candidate-domain-review-unavailable:sec", "candidate-domain-review-unavailable:unknown"}},
		{"routing routes", "p",
			`{"candidateRouting":{"routes":[{"status":"domain-review-unavailable","provider":"pv","candidateId":"c1"},{"status":"domain-review-unavailable"},{"status":"ok","provider":"q"}]}}`,
			[]string{"candidate-route-unavailable:pv:c1", "candidate-route-unavailable:unknown:unknown"}},
		{"order across families", AdjudicatorProviderID,
			`{"triggerEvidence":{"binding":"unfrozen"},"excerptCoverage":{"truncatedPaths":["t"]},"part":{"overCeiling":1},"candidateRouting":{"partitions":[{"status":"domain-review-unavailable","domain":"d"}],"routes":[{"status":"domain-review-unavailable","provider":"p","candidateId":"c"}]}}`,
			[]string{
				"scanner-candidates-unavailable",
				"trigger-evidence-unfrozen",
				"reasoning-materialization-truncated:t",
				"reasoning-materialization-part-ceiling",
				"candidate-domain-review-unavailable:d",
				"candidate-route-unavailable:p:c",
			}},
		{"wrong types ignored", "p",
			`{"triggerEvidence":"x","excerptCoverage":[],"part":5,"candidateRouting":{"partitions":{},"routes":"r"}}`,
			[]string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var packet map[string]any
			if err := json.Unmarshal([]byte(tc.packet), &packet); err != nil {
				t.Fatal(err)
			}
			got := RequiredPacketGaps(tc.provider, packet)
			if got == nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %#v want %#v", got, tc.want)
			}
		})
	}
	if got := RequiredPacketGaps(AdjudicatorProviderID, nil); !reflect.DeepEqual(got, []string{"scanner-candidates-unavailable"}) {
		t.Fatalf("nil packet: %#v", got)
	}
}
