package legioncli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Orthic-Labs/legion/internal/updatecheck"
)

func TestTheBackgroundCheckFollowsTheUserSettings(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the release programs are stood in for by shell scripts")
	}
	base := t.TempDir()
	root := filepath.Join(base, "Orthic Labs", "Legion")
	site := filepath.Join(base, "site")
	home := filepath.Join(base, "home")
	for name, value := range map[string]string{"HOME": home, "USERPROFILE": home, "LEGION_UPDATE_CHECK": "", "LEGION_VERSION": "", "LEGION_RELEASE": "", "LEGION_HOME": "", "GITHUB_TOKEN": "", "LEGION_UPDATE_TEST_LOG": filepath.Join(base, "calls.log")} {
		t.Setenv(name, value)
	}
	listed := `[]`
	asked := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		asked++
		_, _ = w.Write([]byte(listed))
	})
	mux.Handle("/", http.FileServer(http.Dir(site)))
	server := httptest.NewServer(mux)
	defer server.Close()
	t.Setenv("LEGION_RELEASE_BASE", server.URL)
	t.Setenv("LEGION_RELEASE_API", server.URL+"/api")
	run := func(args ...string) (int, map[string]any, string) {
		t.Helper()
		var out, errOut bytes.Buffer
		code := runUpdate(append(args, "--root", root), &out, &errOut)
		var got map[string]any
		_ = json.Unmarshal(out.Bytes(), &got)
		return code, got, errOut.String()
	}
	settings := func(text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(home, ".legion"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, ".legion", "config.json"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	installed := func() string {
		t.Helper()
		id, _ := updatecheck.Installed(root)
		return id.Version
	}
	recorded := func() updatecheck.Check {
		t.Helper()
		check, ok := updatecheck.Read(root)
		if !ok {
			t.Fatal("no check is recorded")
		}
		return check
	}
	tree := func(version string) string {
		return updateTree(t, filepath.Join(base, "tree-"+version), version, version, false)
	}
	now := time.Now()

	if code, _, errText := run("--from", tree("1.0.0"), "--no-hosts", "--no-path", "--confirm"); code != 0 {
		t.Fatalf("install 1.0.0: exit %d, %s", code, errText)
	}
	if code, _, _ := run("--background"); code != 2 {
		t.Fatalf("--background without --check: exit %d, want 2", code)
	}
	if code, _, _ := run("--channel", "nightly"); code != 2 {
		t.Fatalf("an unknown channel: exit %d, want 2", code)
	}

	code, got, errText := run("--check", "--background")
	if code != 1 || !strings.Contains(errText, "no Legion release could be read") {
		t.Fatalf("nothing published: exit %d, %v, %s", code, got, errText)
	}
	if _, note, ok := updatecheck.Attempt(root); !ok || !strings.Contains(note, "no Legion release could be read") {
		t.Fatalf("a failed background check leaves its reason: %q %v", note, ok)
	}
	if _, ok := updatecheck.Read(root); ok {
		t.Fatal("a failed check recorded a release")
	}

	publishRelease(t, site, "latest/download", "1.1.0", tree("1.1.0"))
	settings(`{"update":{"check":false,"auto_apply":true}}`)
	if code, got, _ := run("--check", "--background"); code != 0 || got["status"] != "off" {
		t.Fatalf("update.check false: exit %d, %v", code, got)
	}
	if _, ok := updatecheck.Read(root); ok || installed() != "1.0.0" {
		t.Fatal("a check that is off read or installed something")
	}

	settings(`{}`)
	if code, got, errText := run("--check", "--background"); code != 0 || got["status"] != "update-available" {
		t.Fatalf("the daily check: exit %d, %v, %s", code, got, errText)
	}
	if check := recorded(); check.Available.Version != "1.1.0" || check.Channel != "stable" || check.Pin != "" || check.Automatic != nil || installed() != "1.0.0" {
		t.Fatalf("the daily check installs nothing unless asked: %+v, installed %s", check, installed())
	}
	if line := updatecheck.Line(root, now); !strings.Contains(line, "release 1.1.0 is available (installed: 1.0.0)") {
		t.Fatalf("the session line: %q", line)
	}
	if asked != 0 {
		t.Fatal("the stable channel read the list of releases")
	}

	listed = `[{"tag_name":"v1.1.0"},{"tag_name":"v1.2.0-rc.1","prerelease":true},{"tag_name":"v1.2.0-rc.2","prerelease":true},{"tag_name":"v9.0.0","draft":true},{"tag_name":"nightly"},{"tag_name":"v8.0.0/../x"}]`
	publishRelease(t, site, "download/v1.2.0-rc.2", "1.2.0", tree("1.2.0"))
	settings(`{"update":{"channel":"development"}}`)
	if code, got, errText := run("--check", "--background"); code != 0 || got["status"] != "update-available" {
		t.Fatalf("the development channel: exit %d, %v, %s", code, got, errText)
	}
	if check := recorded(); check.Available.Version != "1.2.0" || check.Channel != "development" || !strings.HasSuffix(check.Source, "/download/v1.2.0-rc.2") {
		t.Fatalf("the development channel takes the newest release, pre-releases included: %+v", check)
	}
	settings(`{}`)
	if code, got, _ := run("--channel", "development"); code != 0 || got["target"].(map[string]any)["releaseVersion"] != "1.2.0" {
		t.Fatalf("--channel development: exit %d, %v", code, got)
	}
	if code, got, _ := run("--channel", "stable"); code != 0 || got["target"].(map[string]any)["releaseVersion"] != "1.1.0" {
		t.Fatalf("--channel stable: exit %d, %v", code, got)
	}

	publishRelease(t, site, "download/v1.0.5", "1.0.5", tree("1.0.5"))
	settings(`{"update":{"channel":"development","pin":"1.0.5"}}`)
	if code, got, errText := run("--check", "--background"); code != 0 {
		t.Fatalf("a pin: exit %d, %v, %s", code, got, errText)
	}
	if check := recorded(); check.Available.Version != "1.0.5" || check.Pin != "1.0.5" || installed() != "1.0.0" {
		t.Fatalf("a pin names the one release that is read: %+v", check)
	}
	if code, got, _ := run(); code != 0 || got["target"].(map[string]any)["releaseVersion"] != "1.0.5" {
		t.Fatalf("legion update with a pin: exit %d, %v", code, got)
	}
	if code, got, _ := run("--release", "v1.2.0-rc.2"); code != 0 || got["target"].(map[string]any)["releaseVersion"] != "1.2.0" {
		t.Fatalf("--release wins over the pin: exit %d, %v", code, got)
	}

	settings(`{"update":{"auto_apply":true}}`)
	if code, got, errText := run("--check", "--background"); code != 0 || got["status"] != "applied" {
		t.Fatalf("automatic apply: exit %d, %v, %s", code, got, errText)
	}
	check := recorded()
	if installed() != "1.1.0" || check.Automatic == nil || check.Automatic.Status != updatecheck.AutoApplied || check.Automatic.Release != "1.1.0" {
		t.Fatalf("automatic apply installs the newer release and records it: installed %s, %+v", installed(), check.Automatic)
	}
	if id, err := updateReadIdentity(filepath.Join(root, "previous")); err != nil || id.Version != "1.0.0" {
		t.Fatalf("the release it replaced is kept: %+v %v", id, err)
	}
	if line := updatecheck.Line(root, now); !strings.Contains(line, "release 1.1.0 was installed automatically") {
		t.Fatalf("the session line after an automatic update: %q", line)
	}
	if code, got, _ := run("--check", "--background"); code != 0 || got["status"] != "current" || recorded().Automatic != nil {
		t.Fatalf("a second check the same day: exit %d, %v", code, got)
	}

	publishRelease(t, site, "latest/download", "1.0.0", tree("1.0.0"))
	if code, got, _ := run("--check", "--background"); code != 0 || got["status"] != "update-available" || installed() != "1.1.0" || recorded().Automatic != nil {
		t.Fatalf("an older release is never installed by itself: exit %d, %v, installed %s", code, got, installed())
	}
	if line := updatecheck.Line(root, now); line != "" {
		t.Fatalf("an older release is not offered: %q", line)
	}

	publishRelease(t, site, "latest/download", "1.3.0", tree("1.3.0"))
	recordPath := filepath.Join(site, "latest", "download", updateRecordName)
	raw, _ := os.ReadFile(recordPath)
	var record updateRecord
	_ = json.Unmarshal(raw, &record)
	if err := os.WriteFile(recordPath, []byte(strings.Replace(string(raw), record.Archives[0].SHA256, strings.Repeat("0", 64), 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errText = run("--check", "--background")
	check = recorded()
	if code != 1 || installed() != "1.1.0" || check.Automatic == nil || check.Automatic.Status != updatecheck.AutoFailed || !strings.Contains(check.Automatic.Detail, "does not have the SHA-256") {
		t.Fatalf("a failed automatic update changes nothing and is recorded: exit %d, %s, installed %s, %+v", code, errText, installed(), check.Automatic)
	}
	if line := updatecheck.Line(root, now); !strings.Contains(line, "the automatic update to release 1.3.0 failed") || !strings.Contains(line, "Release 1.1.0 stays installed") {
		t.Fatalf("the session line after a failed automatic update: %q", line)
	}
	report := updateSettingsReport(root)
	if report["autoApply"] != true || report["check"] != true || report["channel"] != "stable" {
		t.Fatalf("legion setup status shows the settings: %v", report)
	}
	if got := updateAvailableRelease(root); got["automatic"] == nil || got["channel"] != "stable" {
		t.Fatalf("legion setup status shows the last automatic update: %v", got)
	}
}
