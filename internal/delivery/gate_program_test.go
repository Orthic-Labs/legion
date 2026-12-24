package delivery

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func init() {
	switch os.Getenv("LEGION_TEST_AS_GATE") {
	case "":
		return
	case "silent":
		time.Sleep(time.Minute)
	case "answers":
		switch {
		case os.Args[1] == "preflight":
			fmt.Println(onePlan)
		case strings.Contains(os.Getenv("PATH"), "the-compiler") && os.Getenv("CARGO_HOME") == "the-cargo-home":
			fmt.Println(built)
		default:
			fmt.Println(unbuilt)
		}
	}
	os.Exit(0)
}

func pushThroughAGateProgram(t *testing.T, ctx context.Context, does string) Verdict {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	dir, name := t.TempDir(), "gate"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.WriteFile(filepath.Join(dir, name), program, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+filepath.Join(t.TempDir(), "the-compiler"))
	t.Setenv("CARGO_HOME", "the-cargo-home")
	t.Setenv("LEGION_TEST_AS_GATE", does)
	f := &fake{fresh: map[string]bool{tipA: true}, paths: map[string]string{tipA: "a.go\n"}}
	r := RunnerWithin(ctx)
	r.Git = f.runner().Git
	return DecidePush(r, t.TempDir(), []Ref{{"refs/heads/a", tipA, "refs/heads/a", zero}}, Options{})
}

func TestAPushGoesUncheckedWhenTheGateStaysSilent(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	v := pushThroughAGateProgram(t, ctx, "silent")
	if !v.Allow || len(v.Passed) != 0 || len(v.Notes) != 1 ||
		!strings.Contains(v.Notes[0], "gate did not answer before the deadline") || !strings.Contains(v.Notes[0], "was not checked") {
		t.Fatalf("a silent gate must not refuse the push or count as a pass: %+v", v)
	}
}

func TestAStoredPassCountsUnderAnotherHome(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	v := pushThroughAGateProgram(t, context.Background(), "answers")
	if !v.Allow || len(v.Passed) != 1 || len(v.Notes) != 0 {
		t.Fatalf("the gate's stored pass was not taken: %+v", v)
	}
}

func TestTheGateIsAskedInThePushersOwnEnvironment(t *testing.T) {
	v := pushThroughAGateProgram(t, context.Background(), "answers")
	if !v.Allow || len(v.Passed) != 1 || len(v.Notes) != 0 {
		t.Fatalf("the gate did not see the pusher's PATH and CARGO_HOME, so its stored pass was lost: %+v", v)
	}
}
