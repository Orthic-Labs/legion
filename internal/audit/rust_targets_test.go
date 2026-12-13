package audit

import (
	"reflect"
	"testing"
)

func TestRustFeatureSelectionMatchesRustSetSemantics(t *testing.T) {
	s := RustFeatureSelection{Mode: "explicit", Features: []string{"zeta", "alpha", "zeta"}}
	if got, want := s.Label(), "features[alpha+zeta]"; got != want {
		t.Fatalf("Label() = %q, want %q", got, want)
	}
	if got, want := s.ExplicitFeatures(), []string{"alpha", "zeta"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ExplicitFeatures() = %#v, want %#v", got, want)
	}
}
