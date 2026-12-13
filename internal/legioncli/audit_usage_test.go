package legioncli

import (
	"bytes"
	"strings"
	"testing"
)

func TestAuditHelpPrintsUsageAndSucceeds(t *testing.T) {
	for _, arg := range []string{"--help", "-h", "help"} {
		var out, errOut bytes.Buffer
		if code := runAudit([]string{arg}, &out, &errOut, false); code != 0 {
			t.Fatalf("%s: exit %d, stderr %q", arg, code, errOut.String())
		}
		if out.String() != auditUsage || errOut.Len() != 0 {
			t.Fatalf("%s: stdout %q stderr %q", arg, out.String(), errOut.String())
		}
	}
}

func TestAuditUsageListsOnlySupportedOptions(t *testing.T) {
	for _, supported := range []string{"--out", "--plan", "--inventory", "--expected", "--shellcheck", "--timeout", "--biome-asset", "--oxlint-asset", "--coverage", "--profile", "--only", "--skip", "--plan-only"} {
		if !strings.Contains(auditUsage, supported) {
			t.Errorf("usage omits supported option %s", supported)
		}
	}
	for _, unsupported := range []string{"--type", "--base", "--url", "--surfaces", "--visual-spec", "--runtime-interactions", "--provider-plan"} {
		if strings.Contains(auditUsage, unsupported) {
			t.Errorf("usage advertises unsupported option %s", unsupported)
		}
	}
}
