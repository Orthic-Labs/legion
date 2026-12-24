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

// A release once built as 1.0.22 while the program still said 1.0.21.
func TestRepositoryVersionRecordsAgree(t *testing.T) {
	var out, errOut bytes.Buffer
	if got := checkVersionParity("../..", &out, &errOut); got != 0 {
		t.Fatalf("version records differ:\n%s", errOut.String())
	}
}
