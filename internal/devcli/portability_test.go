package devcli

import (
	"bytes"
	"strings"
	"testing"
)

func TestCheckPortabilityFailsClosedForMissingAllowlist(t *testing.T) {
	var out, errOut bytes.Buffer
	if got := checkPortability(t.TempDir(), &out, &errOut); got == 0 || !strings.Contains(errOut.String(), "invalid portability allowlist") {
		t.Fatalf("result=%d stderr=%q", got, errOut.String())
	}
}
