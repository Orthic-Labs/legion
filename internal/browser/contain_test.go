package browser

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestInstalledBrowsersAndBrowserVariablesAreNeverConsulted(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the decoy browsers are shell scripts")
	}
	decoys := t.TempDir()
	marker := filepath.Join(decoys, "decoy-was-started")
	script := "#!/bin/sh\necho started > " + marker + "\nsleep 60\n"
	var firstDecoy string
	for _, name := range []string{"chrome", "google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "msedge", "chrome-headless-shell"} {
		path := filepath.Join(decoys, name)
		if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		if firstDecoy == "" {
			firstDecoy = path
		}
	}
	t.Setenv("PATH", decoys+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, name := range []string{"CHROME_PATH", "CHROME_BIN", "QA_BROWSER", "BROWSER", "GOOGLE_CHROME_BIN", "PUPPETEER_EXECUTABLE_PATH", "PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH", "CHROMIUM_PATH", "EDGE_PATH"} {
		t.Setenv(name, firstDecoy)
	}
	t.Setenv("PUPPETEER_CACHE_DIR", decoys)
	t.Setenv("PLAYWRIGHT_BROWSERS_PATH", decoys)

	exeBytes, err := os.ReadFile(mustExecutable(t))
	if err != nil {
		t.Fatal(err)
	}
	archive := zipOf(t, map[string][]byte{fakeExecutableName(): exeBytes})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(archive) }))
	t.Cleanup(server.Close)
	root := filepath.Join(t.TempDir(), "browser")
	pin := Pin{SchemaVersion: 1, Product: "chrome-for-testing", Version: "1.2.3.4", Artifacts: map[string]Artifact{
		PlatformKey(): {URL: server.URL + "/chrome.zip", Bytes: int64(len(archive)), SHA256: digestOf(archive), Executable: fakeExecutableName()},
	}}
	manager := &Manager{root: root, pin: pin, platform: PlatformKey(), client: server.Client()}
	exe, err := manager.Ensure(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	run := newFakeRun(t, "hold", "")
	run.cfg = Config{Exe: exe, ProfileRoot: manager.ProfileRoot()}
	var pids map[string]int
	err = Run(context.Background(), run.cfg, func(ctx context.Context, b *Browser) error {
		run.waitReady(t)
		pids = run.pids(t)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("a browser installed on the machine was started")
	}
	started, err := os.ReadFile(filepath.Join(run.pidDir, "exe.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(started), root+string(filepath.Separator)) && !strings.HasPrefix(string(started), evalDir(t, root)+string(filepath.Separator)) {
		t.Fatalf("the started browser %s is not the one under Legion's folder %s", started, root)
	}
	for name, pid := range pids {
		if processAlive(pid) {
			t.Errorf("%s %d still running", name, pid)
		}
	}
	entries, err := os.ReadDir(manager.ProfileRoot())
	if err != nil || len(entries) != 0 {
		t.Fatalf("profile folder not empty: %v %v", entries, err)
	}
}

func mustExecutable(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return exe
}

func evalDir(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func TestBrowserPackageSourceNeverNamesAnInstalledBrowser(t *testing.T) {
	forbidden := []string{
		"exec.LookPath", "os.Getenv", "os.LookupEnv", "os.Environ", "env.Value", "env.NonEmpty", "env.Capture", "env.Global",
		"CHROME_PATH", "CHROME_BIN", "QA_BROWSER", "/Applications/", "Program Files", "google-chrome", "chromium", "msedge",
		"puppeteer", "playwright", "PUPPETEER", "PLAYWRIGHT",
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	cli, err := filepath.Glob(filepath.Join("..", "legioncli", "audit_visual.go"))
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, cli...)
	checked := 0
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		checked++
		for _, word := range forbidden {
			if strings.Contains(string(raw), word) {
				t.Errorf("%s mentions %q", file, word)
			}
		}
	}
	if checked < 8 {
		t.Fatalf("only %d source files were scanned", checked)
	}
}
