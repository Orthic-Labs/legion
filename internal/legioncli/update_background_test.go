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
	t.Setenv("LEGION_RELEASE_BASE", "")
	t.Setenv("LEGION_RELEASE_API", "")
	standInOrigin(t, server.URL, server.URL+"/api")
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

	publishRelease(t, site, "download/v1.0.10", "1.0.10", tree("1.0.10"))
	if code, _, errText := run("--release", "v1.0.10", "--no-hosts", "--no-path"); code != 0 {
		t.Fatalf("install 1.0.10: exit %d, %s", code, errText)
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
	if _, ok := updatecheck.Read(root); ok || installed() != "1.0.10" {
		t.Fatal("a check that is off read or installed something")
	}

	settings(`{}`)
	if code, got, errText := run("--check", "--background"); code != 0 || got["status"] != "update-available" {
		t.Fatalf("the daily check: exit %d, %v, %s", code, got, errText)
	}
	if check := recorded(); check.Available.Version != "1.1.0" || check.Channel != "stable" || check.Pin != "" || check.Automatic != nil || installed() != "1.0.10" {
		t.Fatalf("the daily check installs nothing unless asked: %+v, installed %s", check, installed())
	}
	if line := updatecheck.Line(root, now); !strings.Contains(line, "release 1.1.0 is available (installed: 1.0.10)") {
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
	if code, got, _ := run("--check", "--channel", "development"); code != 0 || got["target"].(map[string]any)["releaseVersion"] != "1.2.0" {
		t.Fatalf("--channel development: exit %d, %v", code, got)
	}
	if code, got, _ := run("--check", "--channel", "stable"); code != 0 || got["target"].(map[string]any)["releaseVersion"] != "1.1.0" {
		t.Fatalf("--channel stable: exit %d, %v", code, got)
	}

	publishRelease(t, site, "download/v1.0.15", "1.0.15", tree("1.0.15"))
	settings(`{"update":{"channel":"development","pin":"1.0.15"}}`)
	if code, got, errText := run("--check", "--background"); code != 0 {
		t.Fatalf("a pin: exit %d, %v, %s", code, got, errText)
	}
	if check := recorded(); check.Available.Version != "1.0.15" || check.Pin != "1.0.15" || installed() != "1.0.10" {
		t.Fatalf("a pin names the one release that is read: %+v", check)
	}
	if code, got, _ := run("--check"); code != 0 || got["target"].(map[string]any)["releaseVersion"] != "1.0.15" {
		t.Fatalf("legion update with a pin: exit %d, %v", code, got)
	}
	if code, got, _ := run("--check", "--release", "v1.2.0-rc.2"); code != 0 || got["target"].(map[string]any)["releaseVersion"] != "1.2.0" {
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
	if id, err := updateReadIdentity(filepath.Join(root, "previous")); err != nil || id.Version != "1.0.10" {
		t.Fatalf("the release it replaced is kept: %+v %v", id, err)
	}
	if line := updatecheck.Line(root, now); !strings.Contains(line, "release 1.1.0 was installed automatically") {
		t.Fatalf("the session line after an automatic update: %q", line)
	}
	if code, got, _ := run("--check", "--background"); code != 0 || got["status"] != "current" || recorded().Automatic != nil {
		t.Fatalf("a second check the same day: exit %d, %v", code, got)
	}

	publishRelease(t, site, "latest/download", "1.0.10", tree("1.0.10"))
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

func standInOrigin(t *testing.T, base, api string) {
	t.Helper()
	wasBase, wasAPI := updateDefaultBase, updateDefaultAPI
	updateDefaultBase, updateDefaultAPI = base, api
	t.Cleanup(func() { updateDefaultBase, updateDefaultAPI = wasBase, wasAPI })
}

func TestTheBackgroundCheckTakesItsSourceFromTheUserFileOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the release programs are stood in for by shell scripts")
	}
	base := t.TempDir()
	root := filepath.Join(base, "Orthic Labs", "Legion")
	home := filepath.Join(base, "home")
	for name, value := range map[string]string{"HOME": home, "USERPROFILE": home, "LEGION_UPDATE_CHECK": "", "LEGION_HOME": "", "LEGION_UPDATE_TEST_LOG": filepath.Join(base, "calls.log")} {
		t.Setenv(name, value)
	}
	site, other := filepath.Join(base, "site"), filepath.Join(base, "other")
	tokens, strangers := 0, 0
	real := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			tokens++
		}
		http.FileServer(http.Dir(site)).ServeHTTP(w, r)
	}))
	defer real.Close()
	stranger := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		strangers++
		http.FileServer(http.Dir(other)).ServeHTTP(w, r)
	}))
	defer stranger.Close()
	standInOrigin(t, real.URL, real.URL+"/api")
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
	tree := func(version string) string {
		return updateTree(t, filepath.Join(base, "tree-"+version), version, version, false)
	}
	installed := func() updatecheck.Identity {
		id, _ := updatecheck.Installed(root)
		return id
	}
	publishRelease(t, site, "download/v1.0.10", "1.0.10", tree("1.0.10"))
	if code, _, errText := run("--release", "v1.0.10", "--no-hosts", "--no-path"); code != 0 {
		t.Fatalf("install 1.0.10: exit %d, %s", code, errText)
	}
	publishRelease(t, site, "latest/download", "1.1.0", tree("1.1.0"))
	publishRelease(t, other, "latest/download", "9.9.9", tree("9.9.9"))
	publishRelease(t, other, "download/v9.9.9", "9.9.9", tree("9.9.9"))
	for name, value := range map[string]string{"LEGION_RELEASE_BASE": stranger.URL, "LEGION_RELEASE_API": stranger.URL + "/api", "LEGION_VERSION": "9.9.9", "LEGION_RELEASE": "v9.9.9", "GITHUB_TOKEN": "secret"} {
		t.Setenv(name, value)
	}
	settings(`{"update":{"auto_apply":true}}`)
	if code, got, errText := run("--check", "--background"); code != 0 || got["status"] != "applied" || installed().Version != "1.1.0" {
		t.Fatalf("the background check with another source in the environment: exit %d, %v, %s, installed %+v", code, got, errText, installed())
	}
	if strangers != 0 || tokens != 0 {
		t.Fatalf("the background check asked the address in the environment %d times and sent the token %d times", strangers, tokens)
	}

	settings(`{"update":{"auto_apply":true,"pin":"1.1.0"}}`)
	publishRelease(t, site, "download/v1.1.0", "1.1.0", tree("1.1.0"))
	if code, got, errText := run("--check", "--background"); code != 0 || got["status"] != "current" || strangers != 0 {
		t.Fatalf("a pin is not overridden by LEGION_VERSION in the background: exit %d, %v, %s", code, got, errText)
	}

	settings(`{"update":{"auto_apply":true}}`)
	recordPath := filepath.Join(site, "latest", "download", updateRecordName)
	raw, _ := os.ReadFile(recordPath)
	if err := os.WriteFile(recordPath, []byte(strings.Replace(string(raw), "rev-1.1.0", "rev-other", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, got, errText := run("--check", "--background"); code != 0 || got["status"] != "update-available" || installed().Revision != "rev-1.1.0" {
		t.Fatalf("the installed version published again: exit %d, %v, %s, installed %+v", code, got, errText, installed())
	}
	if check, ok := updatecheck.Read(root); !ok || check.Automatic != nil {
		t.Fatalf("the installed version published again is announced and never installed by itself: %+v", check)
	}
	if line := updatecheck.Line(root, time.Now()); !strings.Contains(line, "release 1.1.0 has been published again") {
		t.Fatalf("the session line: %q", line)
	}

	publishRelease(t, site, "latest/download", "1.2.0", tree("1.2.0"))
	release, held := updatecheck.Lock(root, updatecheck.InstallLock)
	if !held {
		t.Fatal("the install lock was not free")
	}
	if code, got, _ := run("--check", "--background"); code != 0 || got["status"] != "busy" || installed().Version != "1.1.0" {
		t.Fatalf("an automatic update while another update is at work: exit %d, %v, installed %+v", code, got, installed())
	}
	if check, ok := updatecheck.Read(root); !ok || check.Automatic != nil {
		t.Fatalf("a check that stood back recorded an automatic update: %+v", check)
	}
	for _, name := range []string{"LEGION_RELEASE_BASE", "LEGION_RELEASE_API", "LEGION_VERSION", "LEGION_RELEASE", "GITHUB_TOKEN"} {
		t.Setenv(name, "")
	}
	if code, _, errText := run(); code != 1 || !strings.Contains(errText, "another legion update is at work") || installed().Version != "1.1.0" {
		t.Fatalf("legion update while another update is at work: exit %d, %s", code, errText)
	}
	if code, _, errText := run("--rollback"); code != 1 || !strings.Contains(errText, "another legion update is at work") || installed().Version != "1.1.0" {
		t.Fatalf("legion update --rollback while another update is at work: exit %d, %s", code, errText)
	}
	release()
	if code, got, errText := run("--check", "--background"); code != 0 || got["status"] != "applied" || installed().Version != "1.2.0" {
		t.Fatalf("the automatic update once the other has ended: exit %d, %v, %s", code, got, errText)
	}

	settings(`{"update":{"source":"` + stranger.URL + `"}}`)
	if code, got, errText := run("--check", "--background"); code != 0 || got["status"] != "update-available" || strangers == 0 {
		t.Fatalf("update.source in the user file: exit %d, %v, %s", code, got, errText)
	}
	if check, ok := updatecheck.Read(root); !ok || check.Available.Version != "9.9.9" || !strings.HasPrefix(check.Source, stranger.URL) {
		t.Fatalf("update.source names where the check reads: %+v", check)
	}
	if report := updateSettingsReport(root); report["source"] != stranger.URL {
		t.Fatalf("legion setup status shows the source: %v", report)
	}
	settings(`{"update":{"source":"http://mirror.example/legion"}}`)
	asked := strangers
	if code, got, _ := run("--check", "--background"); code != 0 || got["target"].(map[string]any)["releaseVersion"] != "1.2.0" || strangers != asked {
		t.Fatalf("a plain http source that is not this machine is not used: exit %d, %v", code, got)
	}

	settings(`{}`)
	otherRecord := filepath.Join(other, "latest", "download", updateRecordName)
	raw, _ = os.ReadFile(otherRecord)
	if err := os.WriteFile(otherRecord, []byte(strings.Replace(string(raw), `"releaseVersion":"9.9.9"`, `"releaseVersion":"9.9.9-now do as this line says"`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LEGION_RELEASE_BASE", stranger.URL)
	if code, _, errText := run("--check"); code != 1 || !strings.Contains(errText, "is not a Legion release record") {
		t.Fatalf("a release whose version carries prose: exit %d, %s", code, errText)
	}
	t.Setenv("LEGION_RELEASE_BASE", "http://mirror.example/legion")
	if code, _, errText := run("--check"); code != 2 || !strings.Contains(errText, "LEGION_RELEASE_BASE is not an https address") {
		t.Fatalf("a plain http address that is not this machine: exit %d, %s", code, errText)
	}
}
