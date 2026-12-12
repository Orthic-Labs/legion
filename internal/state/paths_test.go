package state

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
)

func sha16(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])[:16]
}

func TestDigest16KnownVector(t *testing.T) {
	if got := digest16("abc"); got != "ba7816bf8f01cfea" {
		t.Fatalf("digest16(abc) = %q", got)
	}
}

func TestHostPlatform(t *testing.T) {
	switch HostPlatform() {
	case Windows, Darwin, Linux:
	default:
		t.Fatalf("unexpected host platform %q", HostPlatform())
	}
}

func TestNormalizedAbs(t *testing.T) {
	cases := []struct {
		name     string
		platform Platform
		in       string
		want     string
	}{
		{"linux root", Linux, "/", "/"},
		{"linux double slash root", Linux, "//", "/"},
		{"linux triple slash", Linux, "///a", "/a"},
		{"linux double slash prefix kept", Linux, "//a/b", "//a/b"},
		{"linux case kept trailing slash dropped", Linux, "/Users/Me/Repo/", "/Users/Me/Repo"},
		{"linux dots and doubles", Linux, "/a/./b//c/../d", "/a/b/d"},
		{"linux dotdot at root", Linux, "/../a", "/a"},
		{"linux dotdot past root", Linux, "/a/b/../../..", "/"},
		{"linux backslash becomes slash after collapse", Linux, `/a\b`, "/a/b"},
		{"linux backslash dotdot is not collapsed", Linux, `/a\..\b`, "/a/../b"},
		{"linux non-ascii kept", Linux, "/Ünï/İΣ", "/Ünï/İΣ"},
		{"darwin lowercases", Darwin, "/Users/Me/Repo", "/users/me/repo"},
		{"darwin non-ascii", Darwin, "/ÉCOLE/Ünï/ÀB", "/école/ünï/àb"},
		{"darwin double slash prefix", Darwin, "//Srv/X", "//srv/x"},
		{"win drive", Windows, `C:\Users\Me\Repo`, "c:/users/me/repo"},
		{"win drive root", Windows, `C:\`, "c:"},
		{"win forward slashes and dotdot", Windows, "C:/Foo/../Bar/", "c:/bar"},
		{"win doubles and dots", Windows, `c:\a\.\b\\c`, "c:/a/b/c"},
		{"win dotdot past root", Windows, `C:\a\..\..\b`, "c:/b"},
		{"win non-ascii", Windows, `C:\ÄÖ\Ünï`, "c:/äö/ünï"},
		{"win unc", Windows, `\\Server\Share\Dir`, "//server/share/dir"},
		{"win unc root", Windows, `\\Server\Share\`, "//server/share"},
		{"win unc without trailing", Windows, `\\Server\Share`, "//server/share"},
		{"win unc forward slashes dotdot", Windows, "//Server/Share/A/..", "//server/share"},
		{"win many leading separators after drive", Windows, `C:\\\a`, "c:/a"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := NormalizedAbs(c.platform, c.in)
			if err != nil {
				t.Fatalf("NormalizedAbs(%q, %q) error: %v", c.platform, c.in, err)
			}
			if got != c.want {
				t.Fatalf("NormalizedAbs(%q, %q) = %q, want %q", c.platform, c.in, got, c.want)
			}
		})
	}
}

func TestNormalizedAbsErrors(t *testing.T) {
	cases := []struct {
		name     string
		platform Platform
		in       string
		want     error
	}{
		{"empty linux", Linux, "", ErrNotAbsolute},
		{"empty windows", Windows, "", ErrNotAbsolute},
		{"relative linux", Linux, "a/b", ErrNotAbsolute},
		{"drive path on linux", Linux, `C:\a`, ErrNotAbsolute},
		{"drive relative", Windows, `C:foo`, ErrNotAbsolute},
		{"bare drive", Windows, `C:`, ErrNotAbsolute},
		{"rooted without drive", Windows, `\foo`, ErrNotAbsolute},
		{"forward rooted without drive", Windows, `/foo`, ErrNotAbsolute},
		{"relative windows", Windows, `foo`, ErrNotAbsolute},
		{"extended prefix", Windows, `\\?\C:\a`, ErrUnsupported},
		{"device prefix", Windows, `\\.\pipe\x`, ErrUnsupported},
		{"unc server only", Windows, `\\server`, ErrUnsupported},
		{"unc empty share", Windows, `\\server\`, ErrUnsupported},
		{"unc empty server", Windows, `\\\a`, ErrUnsupported},
		{"trailing dot", Windows, `C:\foo.`, ErrUnsupported},
		{"trailing space", Windows, `C:\foo `, ErrUnsupported},
		{"triple dot", Windows, `C:\...\a`, ErrUnsupported},
		{"stream colon", Windows, `C:\a:b`, ErrUnsupported},
		{"wildcard", Windows, `C:\a*`, ErrUnsupported},
		{"extended prefix forward slashes", Windows, "//?/C:/a", ErrUnsupported},
		{"unc bad share component", Windows, `\\server\sh*re\a`, ErrUnsupported},
		{"relative darwin with dotted capital i", Darwin, "İstanbul", ErrNotAbsolute},
		{"nul byte", Linux, "/a\x00b", ErrInvalidPath},
		{"invalid utf8", Linux, "/\xff", ErrInvalidPath},
		{"unknown platform", Platform("plan9"), "/a", ErrUnsupported},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := NormalizedAbs(c.platform, c.in)
			if !errors.Is(err, c.want) {
				t.Fatalf("NormalizedAbs(%q, %q) = %q, %v; want error %v", c.platform, c.in, got, err, c.want)
			}
			if got != "" {
				t.Fatalf("NormalizedAbs returned %q alongside an error", got)
			}
		})
	}
}

func TestNormalizedAbsUnicodeFold(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"dotted capital i", "/İ", "/i\u0307"},
		{"dotted capital i mid word", "/İstanbul/X", "/i\u0307stanbul/x"},
		{"sigma alone is medial", "/Σ", "/σ"},
		{"sigma initial", "/ΣΑ", "/σα"},
		{"sigma medial", "/ΟΣΑ", "/οσα"},
		{"sigma final at end", "/ΟΔΟΣ", "/οδος"},
		{"sigma final before separator", "/ΟΔΟΣ/Α", "/οδος/α"},
		{"sigma final before digit", "/ΟΣ1", "/ος1"},
		{"sigma after separator is not final", "/Α/Σ", "/α/σ"},
		{"sigma final skips trailing case ignorable dot", "/ΑΣ.%", "/ας.%"},
		{"sigma before case ignorable then cased is medial", "/ΑΣ'Α", "/ασ'α"},
		{"sigma after case ignorable then cased is final", "/Α.Σ", "/α.ς"},
		{"sigma after combining mark", "/Α\u0301Σ", "/α\u0301ς"},
		{"two sigmas", "/ΣΣ", "/σσ"},
		{"two sigmas after letter", "/ΑΣΣ", "/ασς"},
		{"latin cased before sigma", "/AΣ", "/aς"},
	}
	for _, p := range []Platform{Windows, Darwin} {
		for _, c := range cases {
			t.Run(string(p)+" "+c.name, func(t *testing.T) {
				in, want := c.in, c.want
				if p == Windows {
					in = "C:" + in
					want = "c:" + want
				}
				got, err := NormalizedAbs(p, in)
				if err != nil {
					t.Fatalf("NormalizedAbs(%q, %q) error: %v", p, in, err)
				}
				if got != want {
					t.Fatalf("NormalizedAbs(%q, %q) = %q, want %q", p, in, got, want)
				}
			})
		}
	}
}

func TestNormalizedAbsUnicodeFoldLinuxKept(t *testing.T) {
	got, err := NormalizedAbs(Linux, "/İΣ")
	if err != nil || got != "/İΣ" {
		t.Fatalf("NormalizedAbs(linux) = %q, %v", got, err)
	}
}

func TestRepoKey(t *testing.T) {
	cases := []struct {
		name     string
		platform Platform
		in       string
		want     string
	}{
		{"linux", Linux, "/r/.git", sha16("/r/.git")},
		{"linux trailing slash", Linux, "/R/.git/", sha16("/R/.git")},
		{"linux dotdot", Linux, "/R/x/../.git", sha16("/R/.git")},
		{"darwin folds", Darwin, "/R/.GIT", sha16("/r/.git")},
		{"windows backslash", Windows, `C:\R\.git`, sha16("c:/r/.git")},
		{"windows lowercase drive forward", Windows, "c:/r/.GIT/", sha16("c:/r/.git")},
		{"windows unc", Windows, `\\Srv\Sh\.git`, sha16("//srv/sh/.git")},
		{"windows drive root", Windows, `C:\`, sha16("c:")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := RepoKey(c.platform, c.in)
			if err != nil {
				t.Fatalf("RepoKey error: %v", err)
			}
			if len(got) != 16 {
				t.Fatalf("RepoKey length = %d", len(got))
			}
			if got != c.want {
				t.Fatalf("RepoKey(%q, %q) = %q, want %q", c.platform, c.in, got, c.want)
			}
		})
	}
}

func TestRepoKeyPythonGoldens(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{`D:\Claude\legion\.git`, "3a02df74110e278c"},
		{`C:\Users\Me\Repo`, "c3d7102926e68edb"},
		{`\\Server\Share\Dir`, "55e7aa688ae5fb47"},
	}
	for _, c := range cases {
		t.Run(c.in, func(t *testing.T) {
			got, err := RepoKey(Windows, c.in)
			if err != nil {
				t.Fatalf("RepoKey error: %v", err)
			}
			if got != c.want {
				t.Fatalf("RepoKey(windows, %q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

func TestRepoKeyCaseSensitivity(t *testing.T) {
	upper, err := RepoKey(Linux, "/R/.git")
	if err != nil {
		t.Fatal(err)
	}
	lower, err := RepoKey(Linux, "/r/.git")
	if err != nil {
		t.Fatal(err)
	}
	if upper == lower {
		t.Fatal("linux keys must differ by case")
	}
}

func TestRepoKeyMissingCommonDir(t *testing.T) {
	for _, p := range []Platform{Linux, Darwin, Windows} {
		key, err := RepoKey(p, "")
		if !errors.Is(err, ErrNoCommonDir) || key != "" {
			t.Fatalf("RepoKey(%q, empty) = %q, %v", p, key, err)
		}
	}
}

func TestRepoKeyPropagatesPathErrors(t *testing.T) {
	if _, err := RepoKey(Linux, "rel/.git"); !errors.Is(err, ErrNotAbsolute) {
		t.Fatalf("relative: %v", err)
	}
	if _, err := RepoKey(Windows, `\\?\C:\Σ\.git`); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("unsupported form: %v", err)
	}
}

func TestRepoDBPathWithCommonDir(t *testing.T) {
	cases := []struct {
		name     string
		platform Platform
		common   string
		want     string
	}{
		{"linux", Linux, "/r/.git", "/r/.git/legion/state.db"},
		{"linux collapsed and case kept", Linux, "/R/x/../.git/", "/R/.git/legion/state.db"},
		{"linux root", Linux, "/", "/legion/state.db"},
		{"darwin case kept", Darwin, "/Users/Me/.git", "/Users/Me/.git/legion/state.db"},
		{"windows backslashes", Windows, `C:\R\.git`, `C:\R\.git\legion\state.db`},
		{"windows forward slashes", Windows, "C:/R/x/../.git/", `C:\R\.git\legion\state.db`},
		{"windows drive root", Windows, `C:\`, `C:\legion\state.db`},
		{"windows unc", Windows, `\\Srv\Sh\.git`, `\\Srv\Sh\.git\legion\state.db`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := RepoDBPath(c.platform, "", "", c.common)
			if err != nil {
				t.Fatalf("RepoDBPath error: %v", err)
			}
			if got != c.want {
				t.Fatalf("RepoDBPath = %q, want %q", got, c.want)
			}
		})
	}
}

func TestRepoDBPathWithoutCommonDir(t *testing.T) {
	cases := []struct {
		name     string
		platform Platform
		home     string
		project  string
		want     string
	}{
		{"linux", Linux, "/home/a", "/work/P", "/home/a/.legion/nogit/" + sha16("/work/P") + "/state.db"},
		{"linux home trailing slash", Linux, "/home/a/", "/work/P/", "/home/a/.legion/nogit/" + sha16("/work/P") + "/state.db"},
		{"darwin folds project", Darwin, "/Users/a", "/Work/P", "/Users/a/.legion/nogit/" + sha16("/work/p") + "/state.db"},
		{"windows", Windows, `C:\Users\a`, `C:\Work\P`, `C:\Users\a\.legion\nogit\` + sha16("c:/work/p") + `\state.db`},
		{"windows home raw preserved", Windows, "C:/Users/a/", `c:\work\p\..\P`, `C:/Users/a/.legion\nogit\` + sha16("c:/work/p") + `\state.db`},
		{"windows dotted capital i project", Windows, `C:\Users\a`, `C:\İ`, `C:\Users\a\.legion\nogit\` + sha16("c:/i\u0307") + `\state.db`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := RepoDBPath(c.platform, c.home, c.project, "")
			if err != nil {
				t.Fatalf("RepoDBPath error: %v", err)
			}
			if got != c.want {
				t.Fatalf("RepoDBPath = %q, want %q", got, c.want)
			}
		})
	}
}

func TestRepoDBPathErrors(t *testing.T) {
	if _, err := RepoDBPath(Linux, "/home/a", "", ""); !errors.Is(err, ErrNotAbsolute) {
		t.Fatalf("empty project: %v", err)
	}
	if _, err := RepoDBPath(Linux, "home", "/p", ""); !errors.Is(err, ErrNotAbsolute) {
		t.Fatalf("relative home: %v", err)
	}
	if _, err := RepoDBPath(Linux, "", "/p", ""); !errors.Is(err, ErrNotAbsolute) {
		t.Fatalf("empty home: %v", err)
	}
	if _, err := RepoDBPath(Linux, "/h", "/p", "rel/.git"); !errors.Is(err, ErrNotAbsolute) {
		t.Fatalf("relative common: %v", err)
	}
	if _, err := RepoDBPath(Windows, "", "", `\\?\C:\x`); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("unsupported common: %v", err)
	}
}

func TestUserDBPath(t *testing.T) {
	cases := []struct {
		name     string
		platform Platform
		home     string
		want     string
	}{
		{"linux", Linux, "/home/a", "/home/a/.legion/user.db"},
		{"linux trailing slash", Linux, "/home/a/", "/home/a/.legion/user.db"},
		{"darwin case kept", Darwin, "/Users/Me", "/Users/Me/.legion/user.db"},
		{"windows", Windows, `C:\Users\Me`, `C:\Users\Me\.legion\user.db`},
		{"windows trailing backslash", Windows, `C:\Users\Me\`, `C:\Users\Me\.legion\user.db`},
		{"windows forward home preserved", Windows, "C:/Users/Me", `C:/Users/Me\.legion\user.db`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := UserDBPath(c.platform, c.home)
			if err != nil {
				t.Fatalf("UserDBPath error: %v", err)
			}
			if got != c.want {
				t.Fatalf("UserDBPath = %q, want %q", got, c.want)
			}
		})
	}
	if _, err := UserDBPath(Linux, ""); !errors.Is(err, ErrNotAbsolute) {
		t.Fatalf("empty home: %v", err)
	}
	if _, err := UserDBPath(Windows, `\\?\C:\x`); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("unsupported home: %v", err)
	}
}
