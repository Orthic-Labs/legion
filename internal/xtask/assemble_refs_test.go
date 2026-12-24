package xtask

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func assembleFixture(t *testing.T, repo string) (string, error) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "payload")
	_, err := AssembleNativeRelease(AssembleOptions{RepoRoot: repo, BinDir: newAssembleBins(t, hostSuffix()), Out: out})
	return out, err
}

func withBody(frontmatterSkill, body string) string {
	return frontmatterSkill + "\n" + body + "\n"
}

func TestExtractedReferencesAreTheOnesASkillRequiresReading(t *testing.T) {
	text := "# T\n\n" +
		"- `../_shared/anti-slop.md` for prose, [guide](specialists/a/GUIDE.md#intro) and [web](https://example.com/x.md)\n" +
		"- see ../../roster/oracle/DOCTRINE.md: read it, and `library/_shared/parametric-design.md`.\n" +
		"- sibling `./page.md:12`, output `./ad-assets/x.png`, command `--dir ./metadata`, placeholder `../x/*.md`\n" +
		"- [anchor](#top) [mail](mailto:a@b.c) [scheme](inflect: true) `library/repo`\n" +
		"```\n../fenced/ignored.md\n[x](ignored.md)\n```\n" +
		"[ref]: ../defs/target.md\n"
	var got []string
	for _, r := range assembleExtractRefs(text) {
		got = append(got, r.target)
	}
	want := []string{"../_shared/anti-slop.md", "specialists/a/GUIDE.md", "../../roster/oracle/DOCTRINE.md", "library/_shared/parametric-design.md", "./page.md", "../defs/target.md"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("references = %q, want %q", got, want)
	}
}

func TestFlattenedLibraryReferencesAreRewrittenToTheDeliveredLocation(t *testing.T) {
	repo := newAssembleRepo(t)
	social := withBody("---\nname: social\ndescription: Social posts.\n---", "- `../../_shared/anti-slop.md` for prose\n- [manual](references/manual.md)\n- `../../engineering/plan/SKILL.md` is in another source domain\n")
	manual := "# Manual\n\nRead `../../../_shared/anti-slop.md` and [the plan](../../../engineering/plan/SKILL.md).\n"
	writeAssembleFile(t, repo, "skill-library/library/marketing/social/SKILL.md", social)
	writeAssembleFile(t, repo, "skill-library/library/marketing/social/references/manual.md", manual)
	writeAssembleFile(t, repo, "skill-library/library/_shared/anti-slop.md", "no slop\n")
	out, err := assembleFixture(t, repo)
	if err != nil {
		t.Fatal(err)
	}
	got := readFile(t, out, "plugin/skills/social/SKILL.md")
	if !strings.Contains(got, "- `../_shared/anti-slop.md` for prose") || strings.Contains(got, "../../_shared") {
		t.Errorf("SKILL.md references were not rewritten to the delivered layout:\n%s", got)
	}
	if got := readFile(t, out, "plugin/skills/social/references/manual.md"); !strings.Contains(got, "`../../_shared/anti-slop.md`") || !strings.Contains(got, "(../../plan/SKILL.md)") {
		t.Errorf("nested references were not rewritten:\n%s", got)
	}
	if !exists(out, "plugin/skills/_shared/anti-slop.md") {
		t.Error("the shared file is not delivered")
	}
	if on := readFile(t, repo, "skill-library/library/marketing/social/SKILL.md"); on != social {
		t.Error("the skill source must stay untouched")
	}
}

func TestCommandSkillDoctrineReferencesResolveInsideThePlugin(t *testing.T) {
	repo := newAssembleRepo(t)
	writeAssembleFile(t, repo, "skills/alchemist/SKILL.md", withBody(strings.TrimSuffix(fixtureCommandSkill[:strings.Index(fixtureCommandSkill, "\n\n# Alchemist")], "\n"), "Method: `../../roster/alchemist/DOCTRINE.md`."))
	writeAssembleFile(t, repo, "roster/alchemist/DOCTRINE.md", "doctrine\n")
	writeAssembleFile(t, repo, "roster/alchemist/SOUL.md", "soul\n")
	writeAssembleFile(t, repo, "roster/alchemist/agent.yaml", "name: alchemist\n")
	out, err := assembleFixture(t, repo)
	if err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, out, "plugin/roster/alchemist/DOCTRINE.md"); got != "doctrine\n" {
		t.Errorf("doctrine = %q", got)
	}
	for _, rel := range []string{"plugin/roster/alchemist/SOUL.md", "plugin/roster/alchemist/agent.yaml"} {
		if exists(out, rel) {
			t.Errorf("only DOCTRINE.md is delivered from the roster, found %s", rel)
		}
	}
}

func TestABrokenRequiredReferenceStopsTheBuildAndNamesIt(t *testing.T) {
	for _, c := range []struct {
		name, rel, body string
		want            []string
	}{
		{"a missing file in a library skill", "skill-library/library/engineering/plan/SKILL.md", withBody(fixtureLibrarySkill[:strings.Index(fixtureLibrarySkill, "\n\n# Plan")], "Read [it](references/missing.md)."),
			[]string{`engineering/plan/SKILL.md references "references/missing.md"`, "in the skill library"}},
		{"a doctrine file that is not delivered", "skills/alchemist/SKILL.md", withBody(fixtureCommandSkill[:strings.Index(fixtureCommandSkill, "\n\n# Alchemist")], "Method: `../../roster/alchemist/DOCTRINE.md`."),
			[]string{`plugin skills "alchemist"`, `"../../roster/alchemist/DOCTRINE.md"`, "resolves to roster/alchemist/DOCTRINE.md", "does not contain it"}},
		{"a shared file that is not delivered", "skill-library/library/engineering/plan/SKILL.md", withBody(fixtureLibrarySkill[:strings.Index(fixtureLibrarySkill, "\n\n# Plan")], "Read `../_shared/absent.md`."),
			[]string{`engineering/plan/SKILL.md references "../_shared/absent.md"`, "in the skill library"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			repo := newAssembleRepo(t)
			writeAssembleFile(t, repo, c.rel, c.body)
			_, err := assembleFixture(t, repo)
			if err == nil {
				t.Fatal("assembly accepted a broken required reference")
			}
			for _, want := range c.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error lacks %q:\n%v", want, err)
				}
			}
		})
	}
}

func TestAReferenceThatEscapesThePluginFolderIsRefused(t *testing.T) {
	repo := newAssembleRepo(t)
	writeAssembleFile(t, repo, "skills/alchemist/SKILL.md", withBody(fixtureCommandSkill[:strings.Index(fixtureCommandSkill, "\n\n# Alchemist")], "Read `../../../share/legion/release.json` and [more](../../../../etc/hosts)."))
	_, err := assembleFixture(t, repo)
	if err == nil {
		t.Fatal("assembly accepted references that leave the plugin")
	}
	for _, want := range []string{`"../../../share/legion/release.json"`, "resolves to ../share/legion/release.json, outside the plugin folder", `"../../../../etc/hosts"`, "outside the plugin folder"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error lacks %q:\n%v", want, err)
		}
	}
	if strings.Contains(err.Error(), "does not contain it") {
		t.Errorf("an escaping reference must be refused as such, never as missing:\n%v", err)
	}
}

func realRepoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "skill-library", "library")); err != nil {
		t.Skip("the real repository is not available")
	}
	return root
}

func assembleRealRepository(t *testing.T) (string, string) {
	t.Helper()
	root := realRepoRoot(t)
	names, err := assembleExpectedBinaries(root, hostSuffix())
	if err != nil {
		t.Fatal(err)
	}
	bins := t.TempDir()
	for _, name := range names {
		writeAssembleFile(t, bins, name, "binary "+name)
	}
	out := filepath.Join(t.TempDir(), "payload")
	if _, err := AssembleNativeRelease(AssembleOptions{RepoRoot: root, BinDir: bins, Out: out}); err != nil {
		t.Fatal(err)
	}
	return root, out
}

func TestTheRealRepositoryAssemblesWithEveryRequiredReferenceResolving(t *testing.T) {
	_, out := assembleRealRepository(t)
	plugin := filepath.Join(out, "plugin")
	if err := assembleCheckPluginReferences(plugin); err != nil {
		t.Fatal(err)
	}
	// `legion status` reads every file the shipped catalog names.
	assets := filepath.Join(out, "share", "legion", "assets")
	var catalog struct {
		Bundles []struct{ ID, Source string }
	}
	if err := json.Unmarshal([]byte(readFile(t, assets, "registry/index.json")), &catalog); err != nil || len(catalog.Bundles) == 0 {
		t.Fatalf("catalog: %d bundles, %v", len(catalog.Bundles), err)
	}
	for _, b := range catalog.Bundles {
		if _, err := os.Stat(filepath.Join(assets, filepath.FromSlash(b.Source))); err != nil {
			t.Errorf("the catalog's %s is not in the release: %v", b.ID, err)
		}
	}
	for _, c := range []struct{ file, ref string }{
		{"skills/marketing/SKILL.md", "../_shared/anti-slop.md"},
		{"skills/social/SKILL.md", "../_shared/parametric-design.md"},
		{"skills/designer/specialists/illustration/GUIDE.md", "../../../_shared/parametric-design.md"},
		{"skills/oracle/SKILL.md", "../../roster/oracle/DOCTRINE.md"},
		{"skills/watchdog/SKILL.md", "../../roster/sentry/DOCTRINE.md"},
		{"skills/council/SKILL.md", "../../roster/council/DOCTRINE.md"},
	} {
		file := filepath.Join(plugin, filepath.FromSlash(c.file))
		if !strings.Contains(readFile(t, plugin, c.file), c.ref) {
			t.Errorf("%s no longer names %s", c.file, c.ref)
			continue
		}
		if !assembleRefExists(plugin, file, c.ref) {
			t.Errorf("%s: %s does not resolve inside the plugin", c.file, c.ref)
		}
	}
}

func TestTheCheckWalksTheAssembledTreeNotTheSources(t *testing.T) {
	_, out := assembleRealRepository(t)
	plugin := filepath.Join(out, "plugin")
	if err := os.Remove(filepath.Join(plugin, "skills", "_shared", "anti-slop.md")); err != nil {
		t.Fatal(err)
	}
	err := assembleCheckPluginReferences(plugin)
	if err == nil {
		t.Fatal("a deleted shared file went unnoticed")
	}
	for _, want := range []string{`plugin skills "social"`, "skills/social/SKILL.md", `"../_shared/anti-slop.md"`, "resolves to skills/_shared/anti-slop.md"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error lacks %q:\n%v", want, err)
		}
	}
	if err := os.Remove(filepath.Join(plugin, "roster", "oracle", "DOCTRINE.md")); err != nil {
		t.Fatal(err)
	}
	if err := assembleCheckPluginReferences(plugin); err == nil || !strings.Contains(err.Error(), `plugin skills "oracle"`) || !strings.Contains(err.Error(), "resolves to roster/oracle/DOCTRINE.md") {
		t.Errorf("a missing doctrine file went unnoticed: %v", err)
	}
}

func TestAPathFromThePluginRootMustBeInThePlugin(t *testing.T) {
	got := assembleExtractRooted("Use `skills/seo/SKILL.md`, see skills/writing/references/a.md. and `skills/<name>/SKILL.md`,\n" +
		"`skills/seo/references/` and skills/seo/scripts/*.py and `skills/seo/SKILL.md` again.\n```\nskills/in/a-fence.md\n```\n")
	if strings.Join(got, ",") != "skills/seo/SKILL.md,skills/writing/references/a.md" {
		t.Fatalf("extracted %v", got)
	}
	plugin := t.TempDir()
	for name, text := range map[string]string{
		"skills/writing/SKILL.md":               "Read `skills/seo/SKILL.md` and `skills/seo/references/gone.md`.\n",
		"skills/writing/skills/local/NOTE.md":   "kept beside the file\n",
		"skills/writing/specialists/a/GUIDE.md": "See `skills/local/NOTE.md`? No: that is beside SKILL.md, not here.\n",
		"skills/seo/SKILL.md":                   "x\n",
	} {
		path := filepath.Join(plugin, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	err := assembleCheckPluginReferences(plugin)
	if err == nil {
		t.Fatal("a path from the plugin root that is not in the plugin went unnoticed")
	}
	for _, want := range []string{"2 broken required reference(s)", `skills/writing/SKILL.md references "skills/seo/references/gone.md"`, `skills/writing/specialists/a/GUIDE.md references "skills/local/NOTE.md"`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error lacks %q:\n%v", want, err)
		}
	}
	if strings.Contains(err.Error(), `"skills/seo/SKILL.md"`) {
		t.Errorf("a path that is in the plugin is reported:\n%v", err)
	}
}

func TestADocumentPathMustResolveInBothLayouts(t *testing.T) {
	for _, c := range []struct{ name, file, text, want string }{
		{"a scheme link", "skill-library/library/engineering/plan/references/a.md", "See [b](legion-skill://plan/references/b.md).\n", "legion-skill:// link"},
		{"a path from the wrong folder", "skill-library/library/engineering/plan/references/a.md", "Load `plan/references/b.md`.\n", `"plan/references/b.md"`},
		{"a missing reference", "skill-library/library/engineering/plan/references/a.md", "Load `references/none.md`.\n", `"references/none.md"`},
		{"a missing shared file", "skill-library/library/engineering/plan/references/a.md", "Load `../../../_shared/none.md`.\n", `none.md"`},
		{"paths that are right or not the package's", "skill-library/library/engineering/plan/references/a.md",
			"Load `references/b.md`, `../references/b.md` and `../../../_shared/shared.md`. Write `docs/plan.md` and `artifacts/motion.md`.\nSee https://example.com/x/references/z.md.\n```\ncat references/none.md `references/none.md`\n```\n", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			repo := newAssembleRepo(t)
			writeAssembleFile(t, repo, "skill-library/library/engineering/plan/references/b.md", "# B\n")
			writeAssembleFile(t, repo, c.file, c.text)
			_, err := AssembleNativeRelease(AssembleOptions{RepoRoot: repo, BinDir: newAssembleBins(t, hostSuffix()), Out: filepath.Join(t.TempDir(), "payload")})
			if c.want == "" && err != nil {
				t.Fatal(err)
			}
			if c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
				t.Fatalf("error = %v, want %s", err, c.want)
			}
		})
	}
}
