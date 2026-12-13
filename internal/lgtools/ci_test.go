package lgtools

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/repoctx"
)

func TestCITests(t *testing.T) {
	text := "FAILED pkg/a_test.py::TestX - boom\n--- FAIL: TestY (0.00s)\nFAILED pkg/a_test.py::TestX\n"
	got := strings.Join(ciTests(text), "|")
	if want := "pkg/a_test.py::TestX|TestY"; got != want {
		t.Errorf("ciTests = %q, want %q", got, want)
	}
}

func TestCIID(t *testing.T) {
	cases := []struct {
		in   any
		want string
	}{
		{123.0, "123"}, {"abc", "abc"}, {nil, ""}, {1.5, "1.5"}, {true, ""},
	}
	for _, c := range cases {
		if got := ciID(c.in); got != c.want {
			t.Errorf("ciID(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestRunCIGhFailures(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"missing gh", exec.ErrNotFound, "lg-ci: gh CLI not found\n"},
		{"gh failure", &GhFailure{Message: "boom"}, "lg-ci: gh failed: boom\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			gh := func(args ...string) (string, error) { return "", c.err }
			var out, errOut bytes.Buffer
			code := RunCI([]string{"--run", "7"}, &out, &errOut, CIDeps{Proj: t.TempDir(), GH: gh})
			if code != 1 {
				t.Errorf("exit = %d, want 1", code)
			}
			if got := errOut.String(); got != string(repoctx.WriteText(c.want)) {
				t.Errorf("stderr = %q, want %q", got, c.want)
			}
		})
	}
}

func TestRunCIRunLogJobsAndTests(t *testing.T) {
	logText := "build\tstep one\t2026-01-01T00:00:00.1Z FAILED pkg/a_test.py::TestX\n" +
		"build\tstep one\tsecond line\nlint\tfmt\tclean\n"
	gh := func(args ...string) (string, error) {
		if len(args) >= 2 && args[0] == "run" && args[1] == "view" {
			return logText, nil
		}
		return "", fmt.Errorf("unexpected gh call %v", args)
	}
	saved := func(text, proj, prefix string) (string, error) { return "logs/" + prefix + ".log", nil }
	var out, errOut bytes.Buffer
	code := RunCI([]string{"--run", "42", "--no-model"}, &out, &errOut, CIDeps{Proj: t.TempDir(), GH: gh, SaveLog: saved})
	if code != 0 {
		t.Fatalf("exit = %d, stderr %q", code, errOut.String())
	}
	text := strings.ReplaceAll(out.String(), "\r\n", "\n")
	for _, want := range []string{
		"lg-ci: run 42: 2 failed job/step(s)\n",
		"## j1 [unclassified] build / step one\nlog: logs/ci-42-1.log\n",
		"failing: pkg/a_test.py::TestX\n",
		"## j2 [unclassified] lint / fmt\nlog: logs/ci-42-2.log\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("output missing %q:\n%s", want, text)
		}
	}
}
