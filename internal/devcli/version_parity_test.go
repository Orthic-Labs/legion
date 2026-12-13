package devcli

import (
	"bytes"
	"testing"
)

func TestCheckVersionParityMissingRootFails(t *testing.T) {
	var out, errOut bytes.Buffer
	if got := checkVersionParity(t.TempDir(), &out, &errOut); got == 0 || errOut.Len() == 0 {
		t.Fatalf("got code %d, stderr %q", got, errOut.String())
	}
}
