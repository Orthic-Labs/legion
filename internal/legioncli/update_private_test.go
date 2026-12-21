package legioncli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type privateSite struct {
	api     *httptest.Server
	storage *httptest.Server
	public  *httptest.Server
	files   map[string]string
	listed  []string
	leaked  bool
}

func newPrivateSite(t *testing.T, token string) *privateSite {
	t.Helper()
	site := &privateSite{files: map[string]string{}}
	site.storage = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			site.leaked = true
			http.Error(w, "the token was sent to the storage host", http.StatusBadRequest)
			return
		}
		http.ServeFile(w, r, site.files[strings.TrimPrefix(r.URL.Path, "/blob/")])
	}))
	site.public = httptest.NewServer(http.NotFoundHandler())
	site.api = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			http.Error(w, "Bad credentials", http.StatusUnauthorized)
			return
		}
		switch {
		case strings.HasPrefix(r.URL.Path, "/assets/"):
			if r.Header.Get("Accept") != "application/octet-stream" {
				http.Error(w, "asset metadata, not the file", http.StatusNotAcceptable)
				return
			}
			http.Redirect(w, r, site.storage.URL+"/blob/"+strings.TrimPrefix(r.URL.Path, "/assets/"), http.StatusFound)
		case r.URL.Path == "/latest" || strings.HasPrefix(r.URL.Path, "/tags/"):
			site.listed = append(site.listed, r.URL.Path)
			tag := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/tags/"), "/")
			var assets []map[string]string
			for key := range site.files {
				if folder, name, _ := strings.Cut(key, "/"); folder == tag {
					assets = append(assets, map[string]string{"name": name, "url": site.api.URL + "/assets/" + key})
				}
			}
			if len(assets) == 0 {
				http.NotFound(w, r)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": tag, "assets": assets})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(func() { site.api.Close(); site.storage.Close(); site.public.Close() })
	return site
}

func (s *privateSite) publish(t *testing.T, tag, version, tree, dir string) {
	t.Helper()
	publishRelease(t, dir, tag, version, tree)
	entries, err := os.ReadDir(filepath.Join(dir, tag))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		s.files[tag+"/"+e.Name()] = filepath.Join(dir, tag, e.Name())
	}
}

func TestUpdateReadsAPrivateReleaseWithATokenAndAPinnedVersion(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the release programs are stood in for by shell scripts")
	}
	base := t.TempDir()
	root := filepath.Join(base, "Orthic Labs", "Legion")
	t.Setenv("LEGION_UPDATE_TEST_LOG", filepath.Join(base, "calls.log"))
	t.Setenv("LEGION_HOME", "")
	t.Setenv("LEGION_RELEASE", "")
	site := newPrivateSite(t, "secret")
	t.Setenv("LEGION_RELEASE_BASE", site.public.URL)
	t.Setenv("LEGION_RELEASE_API", site.api.URL)
	v1 := updateTree(t, filepath.Join(base, "v1"), "1.0.10", "1.0.10", false)
	v2 := updateTree(t, filepath.Join(base, "v2"), "2.0.0", "2.0.0", false)
	site.publish(t, "latest", "2.0.0", v2, filepath.Join(base, "site"))
	site.publish(t, "v1.0.10", "1.0.10", v1, filepath.Join(base, "site"))
	run := func(args ...string) (int, map[string]any, string) {
		t.Helper()
		var out, errOut bytes.Buffer
		code := runUpdate(append(args, "--root", root, "--no-hosts", "--no-path"), &out, &errOut)
		var got map[string]any
		_ = json.Unmarshal(out.Bytes(), &got)
		return code, got, errOut.String()
	}
	target := func(got map[string]any) string {
		m, _ := got["target"].(map[string]any)
		return fmt.Sprint(m["releaseVersion"])
	}

	t.Setenv("GITHUB_TOKEN", "")
	if code, _, errText := run("--check"); code != 1 || !strings.Contains(errText, "no Legion release could be read") {
		t.Fatalf("a private release without a token: exit %d, %s", code, errText)
	}
	t.Setenv("GITHUB_TOKEN", "wrong")
	code, got, errText := run("--check")
	if code != 1 || !strings.Contains(errText, "no Legion release could be read") {
		t.Fatalf("a token that is refused: exit %d, %v, %s", code, got, errText)
	}

	t.Setenv("GITHUB_TOKEN", "secret")
	if code, got, errText = run("--check"); code != 0 || target(got) != "2.0.0" {
		t.Fatalf("the newest release with the token: exit %d, %v, %s", code, got, errText)
	}
	t.Setenv("LEGION_VERSION", "1.0.10")
	if code, got, errText = run("--check"); code != 0 || target(got) != "1.0.10" {
		t.Fatalf("LEGION_VERSION pins the release: exit %d, %v, %s", code, got, errText)
	}
	t.Setenv("LEGION_VERSION", "v1.0.10")
	if code, got, errText = run("--check"); code != 0 || target(got) != "1.0.10" {
		t.Fatalf("LEGION_VERSION with its v: exit %d, %v, %s", code, got, errText)
	}
	if code, got, errText = run("--check", "--release", "latest"); code != 0 || target(got) != "2.0.0" {
		t.Fatalf("--release wins over LEGION_VERSION: exit %d, %v, %s", code, got, errText)
	}
	if code, got, errText = run(); code != 0 || got["status"] != "applied" {
		t.Fatalf("the pinned install: exit %d, %v, %s", code, got, errText)
	}
	id, err := updateReadIdentity(filepath.Join(root, "current"))
	if err != nil || id.Version != "1.0.10" {
		t.Fatalf("installed %v %v, want 1.0.10", id, err)
	}
	if site.leaked {
		t.Fatal("the token left the host it was given for")
	}
	if strings.Join(site.listed, " ") != "/latest /tags/v1.0.10 /tags/v1.0.10 /latest /tags/v1.0.10" {
		t.Fatalf("release listings read: %v", site.listed)
	}
}
