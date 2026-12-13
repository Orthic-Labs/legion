package gatetools

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// SkillLibraryKind is the package kind of the skill library.
const SkillLibraryKind = "skill-library"

// PackageMember is one file of the package tree.
type PackageMember struct {
	Rel  string
	Data []byte
}

func packageTreeFiles(root string, manifest *OMap) []string {
	set := map[string]bool{"library/manifest.json": true, "library/README.md": true}
	skills, _ := manifest.vals["skills"].([]any)
	for _, item := range skills {
		skill := item.(*OMap)
		files, _ := skill.vals["files"].([]any)
		for _, f := range files {
			set[skill.Str("path")+"/"+f.(*OMap).Str("path")] = true
		}
	}
	shared := filepath.Join(root, "library", "_shared")
	var walk func(dir string)
	walk = func(dir string) {
		for _, e := range sortedDir(dir) {
			full := filepath.Join(dir, e.Name())
			if e.IsDir() {
				if !libContains(libSkipDirs, e.Name()) {
					walk(full)
				}
				continue
			}
			if libContains(libSkipNames, e.Name()) || pyExt(e.Name()) == ".pyc" {
				continue
			}
			set[RelSlash(root, full)] = true
		}
	}
	walk(shared)
	return sortedKeys(set)
}

// PackageBuild builds the manifest and the package members of root.
func PackageBuild(root string, opt LibOptions) (*OMap, []byte, []PackageMember, []string, []string) {
	manifest, warnings, errs := LibBuildManifest(root, LibFlavorSkillLibrary, opt)
	if len(errs) > 0 {
		return nil, nil, nil, nil, errs
	}
	data := LibRender(manifest)
	var members []PackageMember
	for _, rel := range packageTreeFiles(root, manifest) {
		if rel == "library/manifest.json" {
			members = append(members, PackageMember{rel, data})
			continue
		}
		path := filepath.Join(root, filepath.FromSlash(rel))
		if !isFile(path) {
			continue
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		members = append(members, PackageMember{rel, LibNormalize(raw)})
	}
	return manifest, data, members, warnings, nil
}

// PackageWriteTree writes the members below outDir.
func PackageWriteTree(outDir string, members []PackageMember) error {
	for _, m := range members {
		if err := writeFileAtomic(filepath.Join(outDir, filepath.FromSlash(m.Rel)), m.Data); err != nil {
			return err
		}
	}
	return nil
}

// PackageTarball packs the members into a reproducible tar.gz: zero mtime, root
// ownership, mode 0644. The tar stream matches Python's PAX output; the gzip
// stream is deflated by Go's compressor.
func PackageTarball(members []PackageMember) ([]byte, error) {
	var raw bytes.Buffer
	tw := tar.NewWriter(&raw)
	for _, m := range members {
		hdr := &tar.Header{
			Typeflag: tar.TypeReg,
			Name:     m.Rel,
			Size:     int64(len(m.Data)),
			Mode:     0o644,
			ModTime:  time.Unix(0, 0),
			Format:   tar.FormatPAX,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return nil, err
		}
		if _, err := tw.Write(m.Data); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	var packed bytes.Buffer
	gz, err := gzip.NewWriterLevel(&packed, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	gz.ModTime = time.Unix(0, 0)
	gz.Name = ""
	if _, err := gz.Write(raw.Bytes()); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return packed.Bytes(), nil
}

// SkillPackage is `legion-dev skill-package`, the port of
// skill-library/tools/package.py. It builds and publishes nothing else.
func SkillPackage(repo string, args []string, out, errOut io.Writer) int {
	root := filepath.Join(repo, "skill-library")
	outDir := ""
	var opt LibOptions
	for i := 0; i < len(args); i++ {
		flag := args[i]
		value := func() (string, bool) {
			if i+1 >= len(args) {
				return "", false
			}
			i++
			return args[i], true
		}
		ok := true
		switch flag {
		case "--root":
			var v string
			v, ok = value()
			if ok {
				root, _ = filepath.Abs(v)
			}
		case "--out":
			outDir, ok = value()
		case "--version":
			opt.Version, ok = value()
		case "--source-commit":
			opt.SourceCommit, ok = value()
		case "--visibility":
			opt.Visibility, ok = value()
			if ok && !libContains(LibVisibilities, opt.Visibility) {
				fmt.Fprintf(errOut, "skill-package: invalid --visibility %q\n", opt.Visibility)
				return 2
			}
		default:
			fmt.Fprintf(errOut, "skill-package: unrecognized arguments: %s\n", flag)
			return 2
		}
		if !ok {
			fmt.Fprintf(errOut, "skill-package: %s expects an argument\n", flag)
			return 2
		}
	}
	if outDir == "" {
		fmt.Fprintln(errOut, "skill-package: --out is required")
		return 2
	}
	manifest, data, members, warnings, errs := PackageBuild(root, opt)
	if len(errs) > 0 {
		for _, line := range errs {
			fmt.Fprintln(errOut, line)
		}
		return 1
	}
	pkg := manifest.vals["package"].(*OMap)
	version := pkg.Str("version")
	outAbs, _ := filepath.Abs(outDir)
	tree := filepath.Join(outAbs, SkillLibraryKind, version)
	if err := PackageWriteTree(tree, members); err != nil {
		fmt.Fprintf(errOut, "skill-package: %v\n", err)
		return 1
	}
	archive, err := PackageTarball(members)
	if err != nil {
		fmt.Fprintf(errOut, "skill-package: %v\n", err)
		return 1
	}
	archiveName := fmt.Sprintf("%s-%s.tar.gz", SkillLibraryKind, version)
	if err := writeFileAtomic(filepath.Join(outAbs, archiveName), archive); err != nil {
		fmt.Fprintf(errOut, "skill-package: %v\n", err)
		return 1
	}
	skills, _ := manifest.vals["skills"].([]any)
	record := NewOMap(
		"schema", 1,
		"kind", SkillLibraryKind,
		"name", pkg.vals["name"],
		"version", version,
		"visibility", pkg.vals["visibility"],
		"manifest_sha256", SHA256Hex(data),
		"skills", len(skills),
		"files", len(members),
		"archive", archiveName,
		"archive_sha256", SHA256Hex(archive),
		"archive_size", len(archive),
	)
	text := DumpIndent(record, 2) + "\n"
	if err := writeFileAtomic(filepath.Join(outAbs, fmt.Sprintf("%s-%s.json", SkillLibraryKind, version)), []byte(text)); err != nil {
		fmt.Fprintf(errOut, "skill-package: %v\n", err)
		return 1
	}
	if len(warnings) > 0 {
		fmt.Fprintf(errOut, "rights not confirmed (C02-R16): %s\n", strings.Join(warnings, ", "))
	}
	fmt.Fprint(out, text)
	return 0
}

func journeySuiteTools(home, goos string) string {
	base := filepath.Join(home, ".local", "share")
	if goos == "darwin" {
		base = filepath.Join(home, "Library", "Application Support")
	}
	return filepath.Join(base, "Orthic Labs", "shared", "tools", SkillLibraryKind)
}

func journeyRun(membrane, home string, args ...string) (int, string, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, membrane, append([]string{"memory"}, args...)...)
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "XDG_") {
			env = append(env, kv)
		}
	}
	cmd.Env = append(env, "HOME="+home)
	cmd.Dir = home
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			code = 1
		}
	}
	return code, stdout.String(), stderr.String()
}

func journeyLastJSON(text string) map[string]any {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		v, err := ParseJSON(strings.TrimSpace(lines[i]))
		if err != nil {
			continue
		}
		if m, ok := v.(map[string]any); ok {
			if _, has := m["event"]; !has {
				return m
			}
		}
	}
	return map[string]any{}
}

func journeyCopyTree(src, dst string) error {
	for _, p := range walkFiles(src) {
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := writeFileAtomic(filepath.Join(dst, filepath.FromSlash(RelSlash(src, p))), data); err != nil {
			return err
		}
	}
	return nil
}

// SkillJourney is `legion-dev skill-journey --membrane PATH`, the port of
// skill-library/tools/journey.py (Linux and macOS, a throwaway HOME).
func SkillJourney(repo string, args []string, out, errOut io.Writer) int {
	membrane := ""
	for i := 0; i < len(args); i++ {
		if args[i] == "--membrane" && i+1 < len(args) {
			membrane = args[i+1]
			i++
			continue
		}
		fmt.Fprintf(errOut, "skill-journey: unrecognized arguments: %s\n", args[i])
		return 2
	}
	if membrane == "" {
		fmt.Fprintln(errOut, "skill-journey: --membrane is required")
		return 2
	}
	membrane, _ = filepath.Abs(membrane)
	root := filepath.Join(repo, "skill-library")
	manifest, data, members, _, errs := PackageBuild(root, LibOptions{})
	if len(errs) > 0 {
		for _, line := range errs {
			fmt.Fprintln(errOut, line)
		}
		return 1
	}
	pkg := manifest.vals["package"].(*OMap)
	version := pkg.Str("version")
	skills, _ := manifest.vals["skills"].([]any)
	var failures []string
	check := func(ok bool, what string) {
		mark := "ok  "
		if !ok {
			mark = "FAIL"
			failures = append(failures, what)
		}
		fmt.Fprintf(out, "%s %s\n", mark, what)
	}
	home, err := os.MkdirTemp("", "skill-library-journey-")
	if err != nil {
		fmt.Fprintf(errOut, "skill-journey: %v\n", err)
		return 1
	}
	defer os.RemoveAll(home)
	goos := runtimeGOOS()
	tools := journeySuiteTools(home, goos)
	if err := PackageWriteTree(filepath.Join(tools, version), members); err != nil {
		fmt.Fprintf(errOut, "skill-journey: %v\n", err)
		return 1
	}
	current := filepath.Join(tools, "current")
	if err := journeyCopyTree(filepath.Join(tools, version), current); err != nil {
		fmt.Fprintf(errOut, "skill-journey: %v\n", err)
		return 1
	}
	numEq := func(v any, n int) bool {
		f, ok := Num(v)
		return ok && int(f) == n
	}
	code, stdout, _ := journeyRun(membrane, home, "ingest-skills")
	report := journeyLastJSON(stdout)
	check(code == 0 && report["source"] == any("library"), "ingest-skills reads the installed library with no flags")
	refused, _ := report["skills_refused"].([]any)
	_, refusedIsList := report["skills_refused"].([]any)
	check(numEq(report["skills_ingested"], len(skills)) && refusedIsList && len(refused) == 0,
		fmt.Sprintf("every skill in the manifest is ingested (%s)", PyStr(report["skills_ingested"])))
	check(report["manifest_sha256"] == any(SHA256Hex(data)), "the ingest names the manifest it read by digest")

	first := skills[0].(*OMap)
	skillMD := filepath.Join(current, filepath.FromSlash(first.Str("path")), "SKILL.md")
	want, _ := os.ReadFile(skillMD)
	code, stdout, stderr := journeyRun(membrane, home, "skill-read", first.Str("id"))
	check(code == 0 && stdout == string(want) && journeyLastJSON(stderr)["source"] == any("library"),
		fmt.Sprintf("skill-read %s returns the installed text, source library", first.Str("id")))

	if f, err := os.OpenFile(skillMD, os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		_, _ = f.WriteString("\nAn edit made after the manifest was sealed.\n")
		f.Close()
	}
	_, stdout, _ = journeyRun(membrane, home, "ingest-skills")
	refusedNow, _ := journeyLastJSON(stdout)["skills_refused"].([]any)
	found := false
	for _, x := range refusedNow {
		if x == any(first.Str("id")) {
			found = true
		}
	}
	check(found, "a skill whose text no longer matches its digest is refused")
	code, stdout, stderr = journeyRun(membrane, home, "skill-read", first.Str("id"))
	check(code == 0 && stdout == string(want) && journeyLastJSON(stderr)["source"] == any("engine"),
		"the engine store still serves the last verified text of that skill")

	_ = os.RemoveAll(current)
	second := skills[1].(*OMap)
	code, stdout, stderr = journeyRun(membrane, home, "skill-read", second.Str("id"))
	check(code == 0 && journeyLastJSON(stderr)["source"] == any("engine") && len(stdout) > 0,
		fmt.Sprintf("with the library removed, skill-read serves %s from the engine store", second.Str("id")))
	code, _, _ = journeyRun(membrane, home, "skill-read", "no-such-skill")
	check(code != 0, "an unknown skill is an error, not empty text")
	fmt.Fprintf(out, "%d failure(s)\n", len(failures))
	if len(failures) > 0 {
		return 1
	}
	return 0
}
