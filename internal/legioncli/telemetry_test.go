package legioncli

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/Orthic-Labs/legion/internal/telemetrydb"
)

func TestTelemetryReadsEveryHomeOfTheAccountAndNoOther(t *testing.T) {
	account, profile, test := filepath.FromSlash("/me"), filepath.FromSlash("/me/profiles/b/home"), filepath.FromSlash("/tmp/test")
	recorded := []string{"", filepath.Join(filepath.Dir(profile), "config"), filepath.Join(profile, ".claude")}
	both := telemetrydb.Homes{account, profile}
	for _, c := range []struct {
		home     string
		profiles []string
		want     telemetrydb.Homes
	}{
		{account, recorded, both}, {profile, recorded, both}, {test, recorded, telemetrydb.Homes{test}}, {account, nil, telemetrydb.Homes{account}},
	} {
		if got := telemetryHomes(c.home, account, c.profiles); !slices.Equal(got, c.want) {
			t.Errorf("%s with %v: %v, not %v", c.home, c.profiles, got, c.want)
		}
	}
}
