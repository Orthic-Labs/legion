package skills

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	libraryManifestSchema = 1
	libraryPackageKind    = "skill-library"
	libraryTextProbe      = 8000
	librarySkillFile      = "SKILL.md"
)

var (
	libraryDomains          = []string{"core", "engineering", "design", "writing", "research", "marketing", "operations"}
	libraryIgnoreDirs       = map[string]bool{"__pycache__": true}
	libraryIgnoreFile       = map[string]bool{".DS_Store": true, "Thumbs.db": true}
	libraryVersionRE        = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	libraryPackageVersionRE = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[0-9a-z-]+(\.[0-9a-z-]+)*)?$`)
	libraryIDRE             = regexp.MustCompile(`^[a-z0-9-]+$`)
	libraryHexRE            = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

type LibraryFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

type LibrarySkill struct {
	ID      string        `json:"id"`
	Version string        `json:"version"`
	Path    string        `json:"path"`
	Digest  string        `json:"digest"`
	Domain  string        `json:"domain"`
	Files   []LibraryFile `json:"files"`
}

type libraryPackage struct {
	Kind string `json:"kind"`
}

type libraryManifest struct {
	Schema  int            `json:"schema"`
	Package libraryPackage `json:"package"`
	Skills  []LibrarySkill `json:"skills"`
}

type LibraryReport struct {
	Skills int
	Files  int
	Bytes  int64
}

type LibraryError struct {
	Problems []string
}

func (e *LibraryError) Error() string {
	return fmt.Sprintf("skills: library integrity, %d problem(s)\n%s", len(e.Problems), strings.Join(e.Problems, "\n"))
}

// VerifyLibrary checks the skill-library source tree at root (the directory that
// holds library/manifest.json) against its manifest. It never follows symbolic
// links and never reads outside root/library.
func VerifyLibrary(root string) (LibraryReport, error) {
	if root == "" {
		return LibraryReport{}, errors.New("skills: library root is empty")
	}
	root = filepath.Clean(root)
	if err := libraryDirError(root); err != nil {
		return LibraryReport{}, fmt.Errorf("skills: library root: %w", err)
	}
	if err := libraryDirError(filepath.Join(root, "library")); err != nil {
		return LibraryReport{}, fmt.Errorf("skills: library directory: %w", err)
	}
	data, err := readLibraryRegular(filepath.Join(root, "library", "manifest.json"))
	if err != nil {
		return LibraryReport{}, fmt.Errorf("skills: read library manifest: %w", err)
	}
	var m libraryManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return LibraryReport{}, fmt.Errorf("skills: library manifest is invalid JSON: %w", err)
	}
	if err := validateLibraryPackage(data); err != nil {
		return LibraryReport{}, err
	}
	var raw struct {
		Skills []json.RawMessage `json:"skills"`
	}
	if err := json.Unmarshal(data, &raw); err != nil || len(raw.Skills) != len(m.Skills) {
		return LibraryReport{}, fmt.Errorf("skills: cannot bind manifest entries")
	}
	v := &libraryVerifier{root: root}
	v.manifest(m, raw.Skills)
	sort.Strings(v.problems)
	if len(v.problems) > 0 {
		return v.report, &LibraryError{Problems: v.problems}
	}
	return v.report, nil
}

type libraryVerifier struct {
	root     string
	problems []string
	report   LibraryReport
}

func (v *libraryVerifier) add(format string, args ...any) {
	v.problems = append(v.problems, fmt.Sprintf(format, args...))
}

func (v *libraryVerifier) manifest(m libraryManifest, raw []json.RawMessage) {
	if len(m.Skills) == 0 {
		v.add("manifest: no skills declared")
	}
	ids := make(map[string]bool)
	paths := make(map[string]bool)
	for i, s := range m.Skills {
		if i > 0 && m.Skills[i-1].ID > s.ID {
			v.add("manifest: skills not sorted by id at %q", s.ID)
		}
		if ids[s.ID] {
			v.add("manifest: duplicate skill id %q", s.ID)
			continue
		}
		ids[s.ID] = true
		if paths[s.Path] {
			v.add("manifest: duplicate skill path %q", s.Path)
			continue
		}
		paths[s.Path] = true
		v.skill(s, raw[i])
	}
	v.undeclaredSkills(paths)
}

func (v *libraryVerifier) skill(s LibrarySkill, entry json.RawMessage) {
	label := "skill " + s.ID
	if !libraryIDRE.MatchString(s.ID) {
		v.add("%s: id is not [a-z0-9-]+", label)
		return
	}
	if !libraryVersionRE.MatchString(s.Version) {
		v.add("%s: version %q is not MAJOR.MINOR.PATCH", label, s.Version)
	}
	known := false
	for _, d := range libraryDomains {
		known = known || d == s.Domain
	}
	if !known {
		v.add("%s: unknown domain %q", label, s.Domain)
		return
	}
	if want := "library/" + s.Domain + "/" + s.ID; s.Path != want {
		v.add("%s: path %q must be %q", label, s.Path, want)
		return
	}
	if !libraryHexRE.MatchString(s.Digest) {
		v.add("%s: digest is not lowercase sha256 hex", label)
	}
	dir := filepath.Join(v.root, "library", s.Domain, s.ID)
	for _, p := range []string{
		filepath.Join(v.root, "library"),
		filepath.Join(v.root, "library", s.Domain),
		dir,
	} {
		if !v.checkDir(p, label) {
			return
		}
	}

	declared := make(map[string]LibraryFile)
	hasSkillFile := false
	for _, f := range s.Files {
		if !safeLibraryRel(f.Path) {
			v.add("%s: unsafe path %q", label, f.Path)
			continue
		}
		if _, dup := declared[f.Path]; dup {
			v.add("%s: duplicate declared file %s", label, f.Path)
			continue
		}
		if ignoredLibraryName(path.Base(f.Path)) || hasIgnoredDir(f.Path) {
			v.add("%s: declared file %s is excluded by scan rules", label, f.Path)
			continue
		}
		if !libraryHexRE.MatchString(f.SHA256) {
			v.add("%s: %s: sha256 is not lowercase hex", label, f.Path)
		}
		if f.Size < 0 {
			v.add("%s: %s: negative size", label, f.Path)
		}
		declared[f.Path] = f
		hasSkillFile = hasSkillFile || f.Path == librarySkillFile
	}
	if !hasSkillFile {
		v.add("%s: SKILL.md not declared", label)
	}

	onDisk := make(map[string]string)
	v.walk(dir, "", label, onDisk)

	names := make([]string, 0, len(declared))
	for p := range declared {
		names = append(names, p)
	}
	sort.Strings(names)
	for _, p := range names {
		abs, ok := onDisk[p]
		if !ok {
			v.add("%s: declared file missing %s", label, p)
			continue
		}
		f := declared[p]
		data, err := os.ReadFile(abs)
		if err != nil {
			v.add("%s: %s: %v", label, p, err)
			continue
		}
		if p == librarySkillFile {
			if err := compareEntryLists(entry, data); err != nil {
				v.add("%s: %v", label, err)
			}
			if err := compareEntryMetadata(entry, data); err != nil {
				v.add("%s: %v", label, err)
			}
		}
		norm := libraryNormalize(data)
		sum := sha256.Sum256(norm)
		if got := hex.EncodeToString(sum[:]); got != f.SHA256 {
			v.add("%s: %s: sha256 mismatch, declared %s, actual %s", label, p, f.SHA256, got)
		}
		if int64(len(norm)) != f.Size {
			v.add("%s: %s: size mismatch, declared %d, actual %d", label, p, f.Size, len(norm))
		}
		v.report.Files++
		v.report.Bytes += int64(len(norm))
	}
	disk := make([]string, 0, len(onDisk))
	for p := range onDisk {
		disk = append(disk, p)
	}
	sort.Strings(disk)
	for _, p := range disk {
		if _, ok := declared[p]; !ok {
			v.add("%s: undeclared file %s", label, p)
		}
	}

	if got := libraryFilesDigest(s.Files); got != s.Digest {
		v.add("%s: digest mismatch, declared %s, computed from declared files %s", label, s.Digest, got)
	}
	v.report.Skills++
}

func (v *libraryVerifier) walk(abs, rel, label string, out map[string]string) {
	entries, err := os.ReadDir(abs)
	if err != nil {
		v.add("%s: read %s: %v", label, displayLibraryRel(rel), err)
		return
	}
	for _, e := range entries {
		name := e.Name()
		childRel := name
		if rel != "" {
			childRel = rel + "/" + name
		}
		full := filepath.Join(abs, name)
		if e.Type()&fs.ModeSymlink != 0 {
			v.add("%s: symbolic link %s", label, childRel)
			continue
		}
		if e.IsDir() {
			if !libraryIgnoreDirs[name] {
				v.walk(full, childRel, label, out)
			}
			continue
		}
		if ignoredLibraryName(name) {
			continue
		}
		if !e.Type().IsRegular() {
			v.add("%s: not a regular file %s", label, childRel)
			continue
		}
		if libraryExecutable(childRel) {
			v.add("%s: executable file %s outside assets/", label, childRel)
		}
		out[childRel] = full
	}
}

func (v *libraryVerifier) undeclaredSkills(declared map[string]bool) {
	lib := filepath.Join(v.root, "library")
	top, err := os.ReadDir(lib)
	if err != nil {
		v.add("library: %v", err)
		return
	}
	isDomain := make(map[string]bool)
	for _, d := range libraryDomains {
		isDomain[d] = true
	}
	for _, e := range top {
		name := e.Name()
		if e.Type()&fs.ModeSymlink != 0 {
			v.add("library/%s: symbolic link", name)
			continue
		}
		if !e.IsDir() {
			switch {
			case libraryCodeFile(name):
				v.add("library/%s: executable file", name)
			case !e.Type().IsRegular():
				v.add("library/%s: not a domain directory", name)
			}
			continue
		}
		if name == "_shared" {
			v.walk(filepath.Join(lib, name), "", "library/_shared", make(map[string]string))
			continue
		}
		if !isDomain[name] {
			v.add("library/%s: not a domain directory", name)
			continue
		}
		subs, err := os.ReadDir(filepath.Join(lib, name))
		if err != nil {
			v.add("library/%s: %v", name, err)
			continue
		}
		for _, s := range subs {
			rel := "library/" + name + "/" + s.Name()
			switch {
			case s.Type()&fs.ModeSymlink != 0:
				v.add("%s: symbolic link", rel)
			case s.IsDir():
				if !declared[rel] {
					v.add("%s: undeclared skill directory", rel)
				}
			case libraryCodeFile(s.Name()):
				v.add("%s: executable file", rel)
			}
		}
	}
}

func (v *libraryVerifier) checkDir(abs, label string) bool {
	info, err := os.Lstat(abs)
	if err != nil {
		v.add("%s: %v", label, err)
		return false
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		v.add("%s: symbolic link %s", label, filepath.Base(abs))
		return false
	}
	if !info.IsDir() {
		v.add("%s: %s is not a directory", label, filepath.Base(abs))
		return false
	}
	return true
}

func libraryDirError(abs string) error {
	info, err := os.Lstat(abs)
	if err != nil {
		return err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return fmt.Errorf("%s is a symbolic link", filepath.Base(abs))
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", filepath.Base(abs))
	}
	return nil
}

func readLibraryRegular(name string) ([]byte, error) {
	info, err := os.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", filepath.Base(name))
	}
	return os.ReadFile(name)
}

// libraryNormalize mirrors skill-library/tools/manifest.py: data without a NUL in
// its first 8000 bytes is text and has CRLF rewritten to LF. Other data is kept.
func libraryNormalize(data []byte) []byte {
	probe := data
	if len(probe) > libraryTextProbe {
		probe = probe[:libraryTextProbe]
	}
	if bytes.IndexByte(probe, 0) >= 0 {
		return data
	}
	return bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
}

func libraryFilesDigest(files []LibraryFile) string {
	sorted := append([]LibraryFile(nil), files...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Path < sorted[j].Path })
	var b strings.Builder
	for _, f := range sorted {
		b.WriteString(f.Path)
		b.WriteByte(0)
		b.WriteString(f.SHA256)
		b.WriteByte('\n')
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

func safeLibraryRel(p string) bool {
	if p == "" || strings.ContainsAny(p, "\\:") {
		return false
	}
	for _, r := range p {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

var libraryCodeExts = map[string]bool{
	".js": true, ".mjs": true, ".cjs": true, ".ts": true,
	".py": true, ".sh": true, ".ps1": true, ".cmd": true,
}

// libraryCodeFile mirrors Python os.path.splitext, which ignores leading dots.
func libraryCodeFile(name string) bool {
	return libraryCodeExts[path.Ext(strings.TrimLeft(path.Base(name), "."))]
}

func libraryExecutable(rel string) bool {
	return libraryCodeFile(rel) && !strings.HasPrefix(rel, "assets/") && !strings.Contains(rel, "/assets/")
}

func ignoredLibraryName(name string) bool {
	return libraryIgnoreFile[name] || strings.HasSuffix(name, ".pyc")
}

func hasIgnoredDir(p string) bool {
	parts := strings.Split(p, "/")
	for _, part := range parts[:len(parts)-1] {
		if libraryIgnoreDirs[part] {
			return true
		}
	}
	return false
}

func displayLibraryRel(rel string) string {
	if rel == "" {
		return "."
	}
	return rel
}
