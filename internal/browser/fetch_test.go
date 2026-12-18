package browser

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
)

type refuseTransport struct{ t *testing.T }

func (r refuseTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r.t.Errorf("the network was used: %s", req.URL)
	return nil, errors.New("network refused by the test")
}

func fakeExecutableName() string {
	if runtime.GOOS == "windows" {
		return "cft-test/browser.exe"
	}
	return "cft-test/browser"
}

func zipOf(t *testing.T, entries map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	for name, body := range entries {
		header := &zip.FileHeader{Name: name, Method: zip.Store}
		header.SetMode(0o755)
		part, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func digestOf(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

type served struct {
	manager *Manager
	root    string
	hits    *atomic.Int32
}

func serve(t *testing.T, body []byte, pinned string, pinnedBytes int64) served {
	t.Helper()
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Write(body)
	}))
	t.Cleanup(server.Close)
	root := filepath.Join(t.TempDir(), "browser")
	pin := Pin{SchemaVersion: 1, Product: "chrome-for-testing", Version: "1.2.3.4", Artifacts: map[string]Artifact{
		PlatformKey(): {URL: server.URL + "/chrome.zip", Bytes: pinnedBytes, SHA256: pinned, Executable: fakeExecutableName()},
	}}
	return served{manager: &Manager{root: root, pin: pin, platform: PlatformKey(), client: server.Client()}, root: root, hits: &hits}
}

func assertNoInstallLeftovers(t *testing.T, root string) {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for _, entry := range entries {
		t.Errorf("left behind in Legion's folder: %s", entry.Name())
	}
}

func TestEmbeddedPinIsWellFormed(t *testing.T) {
	pin, err := LoadPin()
	if err != nil {
		t.Fatal(err)
	}
	for _, platform := range []string{"darwin-arm64", "darwin-amd64", "linux-amd64", "windows-amd64"} {
		art, err := pin.For(platform)
		if err != nil {
			t.Fatalf("%s: %v", platform, err)
		}
		if !strings.HasPrefix(art.URL, officialStorage+pin.Version+"/") {
			t.Errorf("%s: %s is not on the official storage", platform, art.URL)
		}
		if _, err := art.Verified(); err != nil && !errors.Is(err, ErrPinEmpty) {
			t.Errorf("%s: %v", platform, err)
		}
	}
	if _, err := pin.For("plan9-mips"); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Errorf("an unpinned platform was accepted: %v", err)
	}
}

func TestPinRefusesAddressesOffTheOfficialStorage(t *testing.T) {
	good := Artifact{URL: officialStorage + "1.2.3.4/linux64/chrome-linux64.zip", Bytes: 5, Executable: "chrome-linux64/chrome"}
	pin := Pin{SchemaVersion: 1, Product: "chrome-for-testing", Version: "1.2.3.4", Artifacts: map[string]Artifact{"linux-amd64": good}}
	if err := pin.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(Artifact) Artifact{
		"another host":     func(a Artifact) Artifact { a.URL = "https://example.com/1.2.3.4/chrome.zip"; return a },
		"plain http":       func(a Artifact) Artifact { a.URL = "http://storage.googleapis.com/chrome-for-testing-public/1.2.3.4/x.zip"; return a },
		"another version":  func(a Artifact) Artifact { a.URL = officialStorage + "9.9.9.9/linux64/x.zip"; return a },
		"a query string":   func(a Artifact) Artifact { a.URL += "?x=1"; return a },
		"a short hash":     func(a Artifact) Artifact { a.SHA256 = "abc"; return a },
		"an upper hash":    func(a Artifact) Artifact { a.SHA256 = strings.Repeat("A", 64); return a },
		"an escaping exe":  func(a Artifact) Artifact { a.Executable = "../chrome"; return a },
		"an absolute exe":  func(a Artifact) Artifact { a.Executable = "/usr/bin/google-chrome"; return a },
		"no size":          func(a Artifact) Artifact { a.Bytes = 0; return a },
		"a backslash exe":  func(a Artifact) Artifact { a.Executable = `chrome\chrome.exe`; return a },
		"an empty address": func(a Artifact) Artifact { a.URL = ""; return a },
	} {
		bad := pin
		bad.Artifacts = map[string]Artifact{"linux-amd64": mutate(good)}
		if bad.Validate() == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestEmptyPinRefusesBeforeAnyNetworkOrFolder(t *testing.T) {
	root := filepath.Join(t.TempDir(), "browser")
	pin := Pin{SchemaVersion: 1, Product: "chrome-for-testing", Version: "1.2.3.4", Artifacts: map[string]Artifact{
		PlatformKey(): {URL: officialStorage + "1.2.3.4/x/x.zip", Bytes: 5, SHA256: "", Executable: fakeExecutableName()},
	}}
	manager := &Manager{root: root, pin: pin, platform: PlatformKey(), client: &http.Client{Transport: refuseTransport{t}}}
	if _, err := manager.Ensure(context.Background()); !errors.Is(err, ErrPinEmpty) {
		t.Fatalf("an empty pin did not refuse: %v", err)
	}
	if _, err := manager.Executable(); !errors.Is(err, ErrPinEmpty) {
		t.Fatalf("an empty pin located a browser: %v", err)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("Legion's folder was created for a refused pin: %v", err)
	}
}

func TestUnpinnedPlatformRefusesBeforeTheNetwork(t *testing.T) {
	manager := &Manager{root: filepath.Join(t.TempDir(), "browser"), pin: Pin{SchemaVersion: 1, Product: "chrome-for-testing", Version: "1.2.3.4", Artifacts: map[string]Artifact{}}, platform: "plan9-mips", client: &http.Client{Transport: refuseTransport{t}}}
	if _, err := manager.Ensure(context.Background()); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("an unpinned platform did not refuse: %v", err)
	}
}

func TestWrongHashRefusesAndNothingIsUnpacked(t *testing.T) {
	archive := zipOf(t, map[string][]byte{fakeExecutableName(): []byte("browser")})
	s := serve(t, archive, strings.Repeat("0", 64), int64(len(archive)))
	_, err := s.manager.Ensure(context.Background())
	if !errors.Is(err, ErrHashMismatch) {
		t.Fatalf("a wrong hash was accepted: %v", err)
	}
	if s.hits.Load() != 1 {
		t.Fatalf("the archive was fetched %d times", s.hits.Load())
	}
	assertNoInstallLeftovers(t, s.root)
	if _, err := s.manager.Executable(); err == nil {
		t.Fatal("a browser is installed after a hash mismatch")
	}
}

func TestHashIsCheckedBeforeTheArchiveIsOpened(t *testing.T) {
	escape := filepath.Join(filepath.Dir(t.TempDir()), "legion-browser-escape.txt")
	hostile := zipOf(t, map[string][]byte{"../../../" + filepath.Base(escape): []byte("owned")})
	s := serve(t, hostile, strings.Repeat("1", 64), int64(len(hostile)))
	_, err := s.manager.Ensure(context.Background())
	if !errors.Is(err, ErrHashMismatch) {
		t.Fatalf("the hash was not checked first: %v", err)
	}
	if _, statErr := os.Stat(escape); statErr == nil {
		os.Remove(escape)
		t.Fatal("an entry of an unverified archive was written")
	}
	assertNoInstallLeftovers(t, s.root)
}

func TestWrongSizeRefuses(t *testing.T) {
	archive := zipOf(t, map[string][]byte{fakeExecutableName(): []byte("browser")})
	s := serve(t, archive, digestOf(archive), int64(len(archive))-1)
	if _, err := s.manager.Ensure(context.Background()); err == nil {
		t.Fatal("an archive of another size than the pin was accepted")
	}
	assertNoInstallLeftovers(t, s.root)
}

func TestHostileArchiveWithTheRightHashStillCannotEscape(t *testing.T) {
	escape := filepath.Join(filepath.Dir(t.TempDir()), "legion-browser-escape-2.txt")
	hostile := zipOf(t, map[string][]byte{"../../../" + filepath.Base(escape): []byte("owned")})
	s := serve(t, hostile, digestOf(hostile), int64(len(hostile)))
	if _, err := s.manager.Ensure(context.Background()); err == nil {
		t.Fatal("a zip-slip archive was unpacked")
	}
	if _, statErr := os.Stat(escape); statErr == nil {
		os.Remove(escape)
		t.Fatal("a zip-slip entry was written outside the folder")
	}
	assertNoInstallLeftovers(t, s.root)
}

func TestArchiveWithoutTheExecutableRefuses(t *testing.T) {
	archive := zipOf(t, map[string][]byte{"cft-test/other": []byte("x")})
	s := serve(t, archive, digestOf(archive), int64(len(archive)))
	if _, err := s.manager.Ensure(context.Background()); err == nil || !strings.Contains(err.Error(), "does not contain") {
		t.Fatalf("an archive without the executable was accepted: %v", err)
	}
	assertNoInstallLeftovers(t, s.root)
}

func TestVerifiedArchiveInstallsOnceAndIsReused(t *testing.T) {
	archive := zipOf(t, map[string][]byte{fakeExecutableName(): []byte("browser"), "cft-test/data/file.txt": []byte("data")})
	s := serve(t, archive, digestOf(archive), int64(len(archive)))
	exe, err := s.manager.Ensure(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(exe, s.root+string(filepath.Separator)) {
		t.Fatalf("the browser is outside Legion's folder: %s", exe)
	}
	if body, err := os.ReadFile(exe); err != nil || string(body) != "browser" {
		t.Fatalf("unpacked content: %q %v", body, err)
	}
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(exe); err != nil || info.Mode().Perm()&0o100 == 0 {
			t.Fatalf("the browser is not executable: %v %v", info, err)
		}
	}
	again, err := s.manager.Ensure(context.Background())
	if err != nil || again != exe {
		t.Fatalf("second Ensure: %q %v", again, err)
	}
	if s.hits.Load() != 1 {
		t.Fatalf("the archive was downloaded %d times", s.hits.Load())
	}
	entries, _ := os.ReadDir(s.root)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "download-") || strings.HasPrefix(entry.Name(), "staging-") {
			t.Errorf("temporary %s left behind", entry.Name())
		}
	}
}

func TestChangedPinReplacesAnOlderInstall(t *testing.T) {
	archive := zipOf(t, map[string][]byte{fakeExecutableName(): []byte("browser")})
	s := serve(t, archive, digestOf(archive), int64(len(archive)))
	if _, err := s.manager.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(s.manager.installDir(), verifiedMarker)
	if err := os.WriteFile(marker, []byte(strings.Repeat("2", 64)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.manager.Executable(); !errors.Is(err, ErrNotInstalled) {
		t.Fatalf("an install verified under another hash was trusted: %v", err)
	}
	if _, err := s.manager.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s.hits.Load() != 2 {
		t.Fatalf("the archive was fetched %d times", s.hits.Load())
	}
}

func TestDownloadUnavailableIsAnError(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(server.Close)
	root := filepath.Join(t.TempDir(), "browser")
	pin := Pin{SchemaVersion: 1, Product: "chrome-for-testing", Version: "1.2.3.4", Artifacts: map[string]Artifact{
		PlatformKey(): {URL: server.URL + "/missing.zip", Bytes: 5, SHA256: strings.Repeat("3", 64), Executable: fakeExecutableName()},
	}}
	manager := &Manager{root: root, pin: pin, platform: PlatformKey(), client: server.Client()}
	if _, err := manager.Ensure(context.Background()); err == nil || !strings.Contains(err.Error(), "unavailable") {
		t.Fatalf("a missing download was not reported: %v", err)
	}
	assertNoInstallLeftovers(t, root)
}

func TestRedirectIsRefused(t *testing.T) {
	archive := zipOf(t, map[string][]byte{fakeExecutableName(): []byte("browser")})
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(archive) }))
	t.Cleanup(target.Close)
	redirector := httptest.NewServer(http.RedirectHandler(target.URL, http.StatusFound))
	t.Cleanup(redirector.Close)
	root := filepath.Join(t.TempDir(), "browser")
	pin := Pin{SchemaVersion: 1, Product: "chrome-for-testing", Version: "1.2.3.4", Artifacts: map[string]Artifact{
		PlatformKey(): {URL: redirector.URL + "/x.zip", Bytes: int64(len(archive)), SHA256: digestOf(archive), Executable: fakeExecutableName()},
	}}
	manager := NewManagerWith(root, pin, PlatformKey())
	if _, err := manager.Ensure(context.Background()); err == nil {
		t.Fatal("a redirected download was followed")
	}
	assertNoInstallLeftovers(t, root)
}
