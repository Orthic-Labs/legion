package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunHostOperationFailsWhenAHostReadsBackWrongAfterAZeroExit(t *testing.T) {
	for name, setup := range map[string]func(f *hostFixture){
		"absent before and after": func(f *hostFixture) { os.MkdirAll(filepath.Join(f.home, ".claude"), 0o755) },
		"stale before and after":  func(f *hostFixture) { f.claudeStore(f.userEntry("0.9.0"), filepath.Join(f.home, "elsewhere"), true) },
	} {
		t.Run(name, func(t *testing.T) {
			f := newHostFixture(t, "claude")
			f.runner.effect = nil
			setup(f)
			res, err := RunHostOperation(DefaultHosts(), f.env, OpInstall, HostOperationOptions{Only: []string{"claude"}, Confirm: true})
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range res.Steps {
				if s.Kind == "command" && s.Status != "ok" {
					t.Fatalf("the case needs commands that exit 0: %+v", s)
				}
			}
			if res.Status != "failed" || len(res.Problems) != 1 || !strings.Contains(res.Problems[0], "claude-code: its command exited 0 and it reads back") {
				t.Fatalf("status %s problems %v", res.Status, res.Problems)
			}
		})
	}
}

func TestRunHostOperationIsCompleteWhenTheHostReadsBackCurrent(t *testing.T) {
	f := newHostFixture(t, "claude")
	os.MkdirAll(filepath.Join(f.home, ".claude"), 0o755)
	res, err := RunHostOperation(DefaultHosts(), f.env, OpInstall, HostOperationOptions{Only: []string{"claude"}, Confirm: true})
	if err != nil || res.Status != "complete" || len(res.Problems) != 0 {
		t.Fatalf("err %v status %s problems %v", err, res.Status, res.Problems)
	}
}

func TestRunHostOperationDoesNotFailForAHostItCouldNotRun(t *testing.T) {
	f := newHostFixture(t)
	os.MkdirAll(filepath.Join(f.home, ".claude"), 0o755)
	res, err := RunHostOperation(DefaultHosts(), f.env, OpInstall, HostOperationOptions{Only: []string{"claude"}, Confirm: true})
	if err != nil || res.Status != "complete" {
		t.Fatalf("a harness with no program on PATH is skipped, not failed: err %v %+v", err, res)
	}
	for _, s := range res.Steps {
		if s.Kind == "skip" && strings.Contains(s.Detail, "is not on PATH; its registration commands cannot run") {
			return
		}
	}
	t.Fatalf("the skip does not say why the harness was left alone: %+v", res.Steps)
}
