package hooks

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Orthic-Labs/legion/internal/testkit"
	"modernc.org/sqlite"
)

const pinnedChildEnv = "LEGION_TEST_PINNED_CHILD"

func TestMain(m *testing.M) {
	switch os.Getenv(pinnedChildEnv) {
	case "answer":
		raw, _ := io.ReadAll(os.Stdin)
		fmt.Fprintf(os.Stdout, "stdin=%s args=%s pinned=%s plugin=%s", raw, strings.Join(os.Args[1:], " "), os.Getenv(PinnedEnv), os.Getenv(PluginRootEnv))
		fmt.Fprint(os.Stderr, "child refused")
		os.Exit(2)
	case "records", "records-and-hangs", "ends-and-hangs":
		recordingChild(os.Getenv(pinnedChildEnv))
	case "sleep":
		time.Sleep(time.Minute)
		os.Exit(0)
	case "killed":
		self, _ := os.FindProcess(os.Getpid())
		_ = self.Kill()
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	os.Exit(testkit.Main(m, 6))
}

func TestInputs(t *testing.T) { testkit.Inputs() }

func pinnedChild(t *testing.T, mode string) SessionPin {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(pinnedChildEnv, mode)
	return SessionPin{Program: exe, PluginRoot: "old-plugin", Slot: "previous", Version: "1.0.1", Current: "1.0.2"}
}

func TestThePinnedProgramsAnswerIsPassedOnUnchanged(t *testing.T) {
	pin := pinnedChild(t, "answer")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var out, diag bytes.Buffer
	home, project := t.TempDir(), t.TempDir()
	code, ok := runPinnedProgram(ctx, pin, HostClaude, "pre_tool", []byte(`{"a":1}`), &out, &diag, home, project, "common")
	if !ok || code != 2 || diag.String() != "child refused" {
		t.Fatalf("code=%d ok=%v stderr=%q", code, ok, diag.String())
	}
	got := out.String()
	for _, want := range []string{`stdin={"a":1}`, "--timeout ", "--home " + home, "--project " + project, "--common-dir common", HostClaude + " pre_tool", "pinned=1.0.2", "plugin=old-plugin"} {
		if !strings.Contains(got, want) {
			t.Fatalf("child output %q lacks %q", got, want)
		}
	}
}

func TestAPinnedProgramThatGivesNoAnswerIsNotTrusted(t *testing.T) {
	var out, diag bytes.Buffer
	home, project := t.TempDir(), t.TempDir()
	missing := SessionPin{Program: filepath.Join(t.TempDir(), "absent")}
	if _, ok := runPinnedProgram(context.Background(), missing, HostClaude, "pre_tool", nil, &out, &diag, home, project, ""); ok {
		t.Fatal("a program that cannot start was trusted")
	}
	spent, cancel := context.WithTimeout(context.Background(), pinnedMargin/2)
	defer cancel()
	if _, ok := runPinnedProgram(spent, pinnedChild(t, "answer"), HostClaude, "pre_tool", nil, &out, &diag, home, project, ""); ok {
		t.Fatal("a hand-on with no time left was trusted")
	}
	short, stop := context.WithTimeout(context.Background(), 2*time.Second)
	defer stop()
	began := time.Now()
	if _, ok := runPinnedProgram(short, pinnedChild(t, "sleep"), HostClaude, "pre_tool", nil, &out, &diag, home, project, ""); ok {
		t.Fatal("a program stopped at the deadline was trusted")
	}
	if time.Since(began) > 20*time.Second {
		t.Fatalf("the hand-on outlived its deadline by %s", time.Since(began))
	}
	if runtime.GOOS != "windows" {
		if _, ok := runPinnedProgram(context.Background(), pinnedChild(t, "killed"), HostClaude, "pre_tool", nil, &out, &diag, home, project, ""); ok {
			t.Fatal("a program killed by a signal was trusted")
		}
	}
	if out.Len() != 0 || diag.Len() != 0 {
		t.Fatalf("output from an untrusted hand-on: %q %q", out.String(), diag.String())
	}
}

type failingCloseDriver struct{ inner driver.Driver }

type failingCloseConn struct{ driver.Conn }

func (d failingCloseDriver) Open(name string) (driver.Conn, error) {
	conn, err := d.inner.Open(name)
	if err != nil {
		return nil, err
	}
	return failingCloseConn{conn}, nil
}

func (c failingCloseConn) Close() error {
	return errors.Join(c.Conn.Close(), errors.New("close failed"))
}

func TestRunHostHandsAPinnedSessionOn(t *testing.T) {
	input := `{"session_id":"s-pin","tool_name":"Bash","tool_input":{"command":"pwd"}}`
	run := func(t *testing.T, pin SessionPin, opener driver.Driver) (int, string, string) {
		t.Helper()
		deps := DispatchDependencies{SessionPin: func(context.Context, *sql.DB, Envelope) (SessionPin, bool) { return pin, true }}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		var out, diag bytes.Buffer
		code := RunHost(ctx, []string{HostClaude, "pre_tool"}, strings.NewReader(input), &out, &diag, deps, opener, t.TempDir(), t.TempDir(), "")
		return code, out.String(), diag.String()
	}
	t.Run("the pinned program answers", func(t *testing.T) {
		code, out, diag := run(t, pinnedChild(t, "answer"), &sqlite.Driver{})
		if code != 2 || !strings.Contains(out, "stdin="+input) || diag != "child refused" {
			t.Fatalf("code=%d out=%q stderr=%q", code, out, diag)
		}
	})
	t.Run("the pinned program answers when the stores close badly", func(t *testing.T) {
		code, out, diag := run(t, pinnedChild(t, "answer"), failingCloseDriver{&sqlite.Driver{}})
		if code != 2 || !strings.Contains(out, "stdin="+input) || diag != "child refused" {
			t.Fatalf("code=%d out=%q stderr=%q", code, out, diag)
		}
	})
	t.Run("the current release answers when the pinned program cannot start", func(t *testing.T) {
		code, out, diag := run(t, SessionPin{Program: filepath.Join(t.TempDir(), "absent")}, &sqlite.Driver{})
		if code != 0 || strings.Contains(out, "stdin=") || strings.Contains(diag, "child refused") {
			t.Fatalf("code=%d out=%q stderr=%q", code, out, diag)
		}
	})
}
