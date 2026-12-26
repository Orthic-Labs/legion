package devcli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTelemetryCompareSaysWhetherTwoReadersAgree(t *testing.T) {
	file := func(text string) string {
		path := filepath.Join(t.TempDir(), "rows")
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	one, other := `{"row":"run","origin":"o","run":"1","outcome":"fail"}`, `{"row":"run","origin":"o","run":"2","outcome":"pass"}`
	for _, c := range []struct {
		first, second string
		code          int
		says          string
	}{
		{one + "\n" + other, other + "\n" + one, 0, "The same 2 rows"},
		{one, strings.Replace(one, "fail", "pass", 1), 1, `outcome "fail" and "pass"`},
		{one, "", 1, "only the first has it"},
		{"", "", 2, "nothing to compare"},
		{one, `{"row":"run","new":1}`, 2, "unknown field"},
	} {
		var out, errOut bytes.Buffer
		if code := Run([]string{"telemetry-compare", file(c.first), file(c.second)}, &out, &errOut); code != c.code || !strings.Contains(out.String()+errOut.String(), c.says) {
			t.Errorf("%s and %s: exit %d, %s%s", c.first, c.second, code, out.String(), errOut.String())
		}
	}
}
