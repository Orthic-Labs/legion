package xtask

import (
	"crypto/sha256"
	"debug/buildinfo"
	"debug/macho"
	"debug/pe"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	recordsManifestKind     = "legion-release-manifest"
	recordsSourceRepository = "https://github.com/Orthic-Labs/legion"
	recordsBuildType        = recordsSourceRepository + "/blob/main/packaging/README.md#the-release-build"
	recordsLocalBuilder     = recordsSourceRepository + "/blob/main/packaging/README.md#a-build-outside-ci"
	recordsSigned           = "signed"
	recordsAdHoc            = "ad-hoc"
	recordsUnsigned         = "unsigned"
)

type releaseModule struct {
	Path    string
	Version string
	Sum     string
}

type ReleaseProgram struct {
	Name      string `json:"name"`
	SHA256    string `json:"sha256"`
	Signature string `json:"signature"`
}

type releasePrograms struct {
	GoVersion string
	Modules   []releaseModule
	Programs  []ReleaseProgram
}

type ManifestEntry struct {
	Path          string           `json:"path"`
	Digest        string           `json:"digest"`
	Bytes         int64            `json:"bytes,omitempty"`
	Type          string           `json:"type,omitempty"`
	Platform      string           `json:"platform,omitempty"`
	Architecture  string           `json:"architecture,omitempty"`
	RuntimeSHA256 string           `json:"runtimeSha256,omitempty"`
	AssetsSHA256  string           `json:"assetsSha256,omitempty"`
	Format        string           `json:"format,omitempty"`
	Kind          string           `json:"kind,omitempty"`
	Status        string           `json:"status,omitempty"`
	Programs      []ReleaseProgram `json:"programs,omitempty"`
}

type ReleaseManifest struct {
	SchemaVersion          int             `json:"schemaVersion"`
	Kind                   string          `json:"kind"`
	Product                string          `json:"product"`
	Version                string          `json:"version"`
	SourceRevision         string          `json:"sourceRevision"`
	GoVersion              string          `json:"goVersion,omitempty"`
	Artifacts              []ManifestEntry `json:"artifacts"`
	Checksums              []ManifestEntry `json:"checksums"`
	SBOMs                  []ManifestEntry `json:"sboms"`
	Provenance             []ManifestEntry `json:"provenance"`
	Notices                []ManifestEntry `json:"notices"`
	Signatures             []ManifestEntry `json:"signatures"`
	Notarization           []ManifestEntry `json:"notarization"`
	QualificationArtifacts []ManifestEntry `json:"qualificationArtifacts"`
}

func ReleaseManifestName(version string) string   { return "legion-" + version + ".manifest.json" }
func ReleaseSBOMName(version string) string       { return "legion-" + version + ".cdx.json" }
func ReleaseProvenanceName(version string) string { return "legion-" + version + ".intoto.jsonl" }
func ReleaseNoticesName(version string) string    { return "legion-" + version + ".NOTICES.txt" }

func recordsMachoBlob(blob []byte) (string, error) {
	order := binary.BigEndian
	if len(blob) < 12 || order.Uint32(blob[0:4]) != 0xfade0cc0 {
		return "none", nil
	}
	count := int(order.Uint32(blob[8:12]))
	directory, adHoc := false, false
	var message []byte
	for i := 0; i < count; i++ {
		entry := 12 + 8*i
		if entry+8 > len(blob) {
			break
		}
		at := int(order.Uint32(blob[entry+4 : entry+8]))
		if at < 0 || at+8 > len(blob) {
			continue
		}
		switch order.Uint32(blob[at : at+4]) {
		case 0xfade0c02:
			directory = true
			if at+16 <= len(blob) && order.Uint32(blob[at+12:at+16])&0x2 != 0 {
				adHoc = true
			}
		case 0xfade0b01:
			length := int(order.Uint32(blob[at+4 : at+8]))
			if length < 8 || at+length > len(blob) {
				return "", errors.New("the signature's certificate part lies outside it")
			}
			if length > 8 {
				message = blob[at+8 : at+length]
			}
		}
	}
	switch {
	case !directory:
		return "none", nil
	case adHoc || message == nil:
		return recordsAdHoc, nil
	}
	signed, err := recordsSignedData(message)
	if err != nil {
		return "", err
	}
	return signed.Status, nil
}

func recordsMachoSignature(path string) (string, error) {
	file, err := macho.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	for _, load := range file.Loads {
		raw := load.Raw()
		if len(raw) < 16 || file.ByteOrder.Uint32(raw[0:4]) != 0x1d {
			continue
		}
		offset, size := int64(file.ByteOrder.Uint32(raw[8:12])), int64(file.ByteOrder.Uint32(raw[12:16]))
		handle, err := os.Open(path)
		if err != nil {
			return "", err
		}
		defer handle.Close()
		info, err := handle.Stat()
		if err != nil || offset+size > info.Size() {
			return "", fmt.Errorf("%s: the code signature lies outside the file", path)
		}
		blob := make([]byte, size)
		if _, err := handle.ReadAt(blob, offset); err != nil {
			return "", err
		}
		found, err := recordsMachoBlob(blob)
		if err != nil {
			return "", fmt.Errorf("%s: %w", path, err)
		}
		return found, nil
	}
	return "none", nil
}

func recordsPESignature(path string) (string, error) {
	file, err := pe.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	var at, size uint32
	switch header := file.OptionalHeader.(type) {
	case *pe.OptionalHeader64:
		at, size = header.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_SECURITY].VirtualAddress, header.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_SECURITY].Size
	case *pe.OptionalHeader32:
		at, size = header.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_SECURITY].VirtualAddress, header.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_SECURITY].Size
	default:
		return "", fmt.Errorf("%s: no optional header", path)
	}
	if at == 0 && size == 0 {
		return "none", nil
	}
	handle, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer handle.Close()
	info, err := handle.Stat()
	if err != nil || at == 0 || size < 8 || int64(at)+int64(size) > info.Size() {
		return "", fmt.Errorf("%s: the certificate table lies outside the file", path)
	}
	table := make([]byte, size)
	if _, err := handle.ReadAt(table, int64(at)); err != nil {
		return "", err
	}
	length := binary.LittleEndian.Uint32(table[0:4])
	if length < 8 || length > size || binary.LittleEndian.Uint16(table[4:6]) != 0x0200 || binary.LittleEndian.Uint16(table[6:8]) != 0x0002 {
		return "", fmt.Errorf("%s: the certificate table does not hold an Authenticode signature", path)
	}
	signed, err := recordsSignedData(table[8:length])
	if err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	return signed.Status, nil
}

func recordsSignature(path, goos string) string {
	var found string
	var err error
	switch goos {
	case "darwin":
		found, err = recordsMachoSignature(path)
	case "windows":
		found, err = recordsPESignature(path)
	default:
		return "not-applicable"
	}
	if err != nil {
		return "unreadable"
	}
	return found
}

func recordsInspectPrograms(bin, goos string) (releasePrograms, error) {
	var found releasePrograms
	entries, err := os.ReadDir(bin)
	if err != nil {
		return found, err
	}
	modules := map[string]releaseModule{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		path := filepath.Join(bin, entry.Name())
		sum, _, err := archiveDigest(path)
		if err != nil {
			return found, err
		}
		found.Programs = append(found.Programs, ReleaseProgram{Name: entry.Name(), SHA256: sum, Signature: recordsSignature(path, goos)})
		info, err := buildinfo.ReadFile(path)
		if err != nil {
			continue
		}
		if found.GoVersion == "" {
			found.GoVersion = info.GoVersion
		}
		for _, dep := range info.Deps {
			if dep.Replace != nil {
				dep = dep.Replace
			}
			modules[dep.Path+"@"+dep.Version] = releaseModule{Path: dep.Path, Version: dep.Version, Sum: dep.Sum}
		}
	}
	for _, module := range modules {
		found.Modules = append(found.Modules, module)
	}
	sort.Slice(found.Modules, func(i, j int) bool {
		return found.Modules[i].Path+"@"+found.Modules[i].Version < found.Modules[j].Path+"@"+found.Modules[j].Version
	})
	return found, nil
}

func recordsSignatureStatus(programs []ReleaseProgram) string {
	if len(programs) == 0 {
		return recordsUnsigned
	}
	status := recordsSigned
	for _, program := range programs {
		switch program.Signature {
		case recordsSigned:
		case recordsAdHoc:
			if status == recordsSigned {
				status = recordsAdHoc
			}
		default:
			return recordsUnsigned
		}
	}
	return status
}

func recordsAllModules(archives []ReleaseArchive) ([]releaseModule, string) {
	seen := map[string]releaseModule{}
	goVersion := ""
	for _, archive := range archives {
		if goVersion == "" {
			goVersion = archive.inspected.GoVersion
		}
		for _, module := range archive.inspected.Modules {
			seen[module.Path+"@"+module.Version] = module
		}
	}
	keys := make([]string, 0, len(seen))
	for key := range seen {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	modules := make([]releaseModule, 0, len(keys))
	for _, key := range keys {
		modules = append(modules, seen[key])
	}
	return modules, goVersion
}

func recordsWriteJSON(path string, value any, indent bool) (ManifestEntry, error) {
	var raw []byte
	var err error
	if indent {
		raw, err = json.MarshalIndent(value, "", "  ")
	} else {
		raw, err = json.Marshal(value)
	}
	if err != nil {
		return ManifestEntry{}, err
	}
	return recordsWriteFile(path, append(raw, '\n'))
}

func recordsWriteFile(path string, raw []byte) (ManifestEntry, error) {
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return ManifestEntry{}, err
	}
	sum := sha256.Sum256(raw)
	return ManifestEntry{Path: filepath.Base(path), Digest: hex.EncodeToString(sum[:]), Bytes: int64(len(raw))}, nil
}

func recordsPurl(module releaseModule) string {
	return "pkg:golang/" + module.Path + "@" + module.Version
}

func recordsWriteSBOM(out string, result ReleaseArchives, modules []releaseModule, goVersion string) (ManifestEntry, error) {
	type hash struct {
		Alg     string `json:"alg"`
		Content string `json:"content"`
	}
	type property struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}
	type component struct {
		Type       string     `json:"type"`
		BomRef     string     `json:"bom-ref"`
		Name       string     `json:"name"`
		Version    string     `json:"version,omitempty"`
		Purl       string     `json:"purl,omitempty"`
		Hashes     []hash     `json:"hashes,omitempty"`
		Properties []property `json:"properties,omitempty"`
	}
	type dependency struct {
		Ref       string   `json:"ref"`
		DependsOn []string `json:"dependsOn"`
	}
	root := component{Type: "application", BomRef: "legion", Name: "legion", Version: result.ReleaseVersion, Purl: "pkg:github/Orthic-Labs/legion@v" + result.ReleaseVersion}
	if result.SourceRevision != "" {
		root.Properties = []property{{Name: "legion:sourceRevision", Value: result.SourceRevision}}
	}
	components := []component{}
	uses := []string{}
	for _, archive := range append(append([]ReleaseArchive{}, result.Archives...), result.Compact...) {
		components = append(components, component{Type: "file", BomRef: "archive:" + archive.File, Name: archive.File, Version: result.ReleaseVersion,
			Hashes:     []hash{{Alg: "SHA-256", Content: archive.SHA256}},
			Properties: []property{{Name: "legion:platform", Value: archive.Platform}, {Name: "legion:architecture", Value: archive.Architecture}}})
	}
	if goVersion != "" {
		version := strings.TrimPrefix(goVersion, "go")
		components = append(components, component{Type: "library", BomRef: "pkg:golang/stdlib@v" + version, Name: "stdlib", Version: "v" + version, Purl: "pkg:golang/stdlib@v" + version})
		uses = append(uses, "pkg:golang/stdlib@v"+version)
	}
	for _, module := range modules {
		item := component{Type: "library", BomRef: recordsPurl(module), Name: module.Path, Version: module.Version, Purl: recordsPurl(module)}
		if module.Sum != "" {
			item.Properties = []property{{Name: "go:sum", Value: module.Sum}}
		}
		components = append(components, item)
		uses = append(uses, recordsPurl(module))
	}
	body := map[string]any{
		"bomFormat":    "CycloneDX",
		"specVersion":  "1.6",
		"version":      1,
		"metadata":     map[string]any{"component": root, "supplier": map[string]string{"name": "Orthic Labs"}},
		"components":   components,
		"dependencies": []dependency{{Ref: "legion", DependsOn: uses}},
	}
	seed, err := json.Marshal(body)
	if err != nil {
		return ManifestEntry{}, err
	}
	id := sha256.Sum256(seed)
	id[6] = id[6]&0x0f | 0x50
	id[8] = id[8]&0x3f | 0x80
	text := hex.EncodeToString(id[:16])
	body["serialNumber"] = "urn:uuid:" + text[0:8] + "-" + text[8:12] + "-" + text[12:16] + "-" + text[16:20] + "-" + text[20:32]
	entry, err := recordsWriteJSON(filepath.Join(out, ReleaseSBOMName(result.ReleaseVersion)), body, true)
	entry.Format = "CycloneDX 1.6 JSON"
	return entry, err
}

func recordsWriteProvenance(out string, result ReleaseArchives, opts ArchiveOptions, goVersion string, epoch int64) (ManifestEntry, error) {
	type subject struct {
		Name   string            `json:"name"`
		Digest map[string]string `json:"digest"`
	}
	subjects := []subject{}
	targets, signed := []string{}, []string{}
	for _, archive := range result.Archives {
		subjects = append(subjects, subject{Name: archive.File, Digest: map[string]string{"sha256": archive.SHA256}})
		targets = append(targets, archive.GOOS+"/"+archive.GOARCH)
		if opts.Signed[archive.GOOS+"/"+archive.GOARCH] != "" {
			signed = append(signed, archive.GOOS+"/"+archive.GOARCH)
		}
	}
	for _, archive := range result.Compact {
		subjects = append(subjects, subject{Name: archive.File, Digest: map[string]string{"sha256": archive.SHA256}})
	}
	source := map[string]any{"uri": "git+" + recordsSourceRepository}
	if result.SourceRevision != "" {
		source["digest"] = map[string]string{"gitCommit": result.SourceRevision}
	}
	resolved := []any{source}
	if goVersion != "" {
		resolved = append(resolved, map[string]any{"uri": "https://go.dev/dl/", "name": "go", "annotations": map[string]string{"version": goVersion}})
	}
	builder := opts.Builder
	if builder == "" {
		builder = recordsLocalBuilder
	}
	run := map[string]any{"builder": map[string]string{"id": builder}}
	if opts.Invocation != "" {
		run["metadata"] = map[string]string{"invocationId": opts.Invocation}
	}
	statement := map[string]any{
		"_type":         "https://in-toto.io/Statement/v1",
		"subject":       subjects,
		"predicateType": "https://slsa.dev/provenance/v1",
		"predicate": map[string]any{
			"buildDefinition": map[string]any{
				"buildType":            recordsBuildType,
				"externalParameters":   map[string]any{"version": result.ReleaseVersion, "targets": targets, "sourceDateEpoch": epoch, "programsSignedBeforePackaging": signed},
				"internalParameters":   map[string]any{"cgo": "CGO_ENABLED=0", "command": "go run ./cmd/xtask package-release"},
				"resolvedDependencies": resolved,
			},
			"runDetails": run,
		},
	}
	entry, err := recordsWriteJSON(filepath.Join(out, ReleaseProvenanceName(result.ReleaseVersion)), statement, false)
	entry.Format = "in-toto Statement v1 with SLSA provenance v1, one JSON line, not signed by itself"
	return entry, err
}

func recordsModuleFolder(cache string, module releaseModule) string {
	var escaped strings.Builder
	for _, c := range module.Path + "@" + module.Version {
		if c >= 'A' && c <= 'Z' {
			escaped.WriteByte('!')
			c += 'a' - 'A'
		}
		escaped.WriteRune(c)
	}
	return filepath.Join(cache, filepath.FromSlash(escaped.String()))
}

func recordsLicenceFiles(folder string) ([]string, error) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, entry := range entries {
		upper := strings.ToUpper(entry.Name())
		if entry.IsDir() {
			continue
		}
		for _, prefix := range []string{"LICENSE", "LICENCE", "COPYING", "NOTICE", "PATENTS"} {
			if strings.HasPrefix(upper, prefix) {
				names = append(names, entry.Name())
				break
			}
		}
	}
	sort.Strings(names)
	return names, nil
}

func recordsWriteNotices(out, repo string, result ReleaseArchives, modules []releaseModule, goVersion string, run CommandRunner) (ManifestEntry, error) {
	var text strings.Builder
	text.WriteString("Legion " + result.ReleaseVersion + ": notices for the software compiled into its programs\n")
	if len(modules) == 0 && goVersion == "" {
		text.WriteString("\nNo Go build information was found in the programs of this build, so no module is listed.\n")
		return recordsWriteFile(filepath.Join(out, ReleaseNoticesName(result.ReleaseVersion)), []byte(text.String()))
	}
	shown, err := run(repo, nil, "go", "env", "GOMODCACHE", "GOROOT")
	lines := strings.Split(strings.TrimSpace(shown), "\n")
	if err != nil || len(lines) != 2 {
		return ManifestEntry{}, fmt.Errorf("package-release: go env did not name the module cache and the Go root: %s", strings.TrimSpace(shown))
	}
	cache, goRoot := strings.TrimSpace(lines[0]), strings.TrimSpace(lines[1])
	section := func(title, folder string) error {
		names, err := recordsLicenceFiles(folder)
		if err != nil || len(names) == 0 {
			return fmt.Errorf("package-release: no licence text for %s in %s", title, folder)
		}
		for _, name := range names {
			raw, err := os.ReadFile(filepath.Join(folder, name))
			if err != nil {
				return err
			}
			text.WriteString("\n" + strings.Repeat("=", 78) + "\n" + title + " (" + name + ")\n" + strings.Repeat("=", 78) + "\n\n")
			text.WriteString(strings.TrimRight(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") + "\n")
		}
		return nil
	}
	if goVersion != "" {
		if err := section("The Go standard library and runtime, "+goVersion, goRoot); err != nil {
			return ManifestEntry{}, err
		}
	}
	for _, module := range modules {
		folder := recordsModuleFolder(cache, module)
		if _, missing := os.Stat(folder); missing != nil {
			if shown, err := run(repo, nil, "go", "mod", "download", module.Path+"@"+module.Version); err != nil {
				return ManifestEntry{}, fmt.Errorf("package-release: %s %s is compiled into a program but is not in the module cache, and it could not be fetched: %s", module.Path, module.Version, strings.TrimSpace(shown))
			}
		}
		if err := section(module.Path+" "+module.Version, folder); err != nil {
			return ManifestEntry{}, err
		}
	}
	return recordsWriteFile(filepath.Join(out, ReleaseNoticesName(result.ReleaseVersion)), []byte(text.String()))
}

func recordsCopyIn(out, from, name string) (ManifestEntry, error) {
	if name != filepath.Base(name) || !assembleToken(strings.ToLower(name)) {
		return ManifestEntry{}, fmt.Errorf("package-release: %q is not a plain file name for the release", name)
	}
	raw, err := os.ReadFile(from)
	if err != nil {
		return ManifestEntry{}, fmt.Errorf("package-release: %w", err)
	}
	if len(raw) == 0 {
		return ManifestEntry{}, fmt.Errorf("package-release: %s is empty", from)
	}
	return recordsWriteFile(filepath.Join(out, name), raw)
}

func recordsNotarization(out string, archive ReleaseArchive, from string) (ManifestEntry, error) {
	if from == "" {
		return ManifestEntry{Path: archive.File, Digest: archive.SHA256, Platform: archive.Platform, Architecture: archive.Architecture, Status: "missing"}, nil
	}
	name := strings.TrimSuffix(strings.TrimSuffix(archive.File, ".tar.gz"), ".zip") + ".notarization.json"
	entry, err := recordsCopyIn(out, from, name)
	if err != nil {
		return entry, err
	}
	raw, _ := os.ReadFile(from)
	var answer struct {
		Status string `json:"status"`
	}
	if json.Unmarshal(raw, &answer) != nil || answer.Status == "" {
		return entry, fmt.Errorf("package-release: %s is not a notarization answer with a status", from)
	}
	entry.Platform, entry.Architecture, entry.Status = archive.Platform, archive.Architecture, strings.ToLower(answer.Status)
	return entry, nil
}

func recordsWrite(out, repo string, result ReleaseArchives, opts ArchiveOptions, epoch int64, run CommandRunner) error {
	version := result.ReleaseVersion
	modules, goVersion := recordsAllModules(result.Archives)
	manifest := ReleaseManifest{SchemaVersion: 1, Kind: recordsManifestKind, Product: "legion", Version: version, SourceRevision: result.SourceRevision, GoVersion: goVersion,
		Artifacts: []ManifestEntry{}, Checksums: []ManifestEntry{}, SBOMs: []ManifestEntry{}, Provenance: []ManifestEntry{}, Notices: []ManifestEntry{},
		Signatures: []ManifestEntry{}, Notarization: []ManifestEntry{}, QualificationArtifacts: []ManifestEntry{}}
	for _, archive := range result.Archives {
		manifest.Artifacts = append(manifest.Artifacts, ManifestEntry{Path: archive.File, Digest: archive.SHA256, Bytes: archive.Bytes, Type: "native",
			Platform: archive.Platform, Architecture: archive.Architecture, RuntimeSHA256: archive.RuntimeSHA256, AssetsSHA256: archive.AssetsSHA256})
		kind := map[string]string{"darwin": "apple-code-signature", "windows": "authenticode"}[archive.GOOS]
		if kind == "" {
			continue
		}
		manifest.Signatures = append(manifest.Signatures, ManifestEntry{Path: archive.File, Digest: archive.SHA256, Platform: archive.Platform, Architecture: archive.Architecture,
			Kind: kind, Status: recordsSignatureStatus(archive.inspected.Programs), Programs: archive.inspected.Programs})
		if archive.GOOS == "darwin" {
			entry, err := recordsNotarization(out, archive, opts.Notarization[archive.GOOS+"/"+archive.GOARCH])
			if err != nil {
				return err
			}
			manifest.Notarization = append(manifest.Notarization, entry)
		}
	}
	for _, archive := range result.Compact {
		manifest.Artifacts = append(manifest.Artifacts, ManifestEntry{Path: archive.File, Digest: archive.SHA256, Bytes: archive.Bytes, Type: "native",
			Platform: archive.Platform, Architecture: archive.Architecture, RuntimeSHA256: archive.RuntimeSHA256, AssetsSHA256: archive.AssetsSHA256})
	}
	for _, name := range []string{archiveSumsName, archiveManifestName} {
		sum, size, err := archiveDigest(filepath.Join(out, name))
		if err != nil {
			return err
		}
		manifest.Checksums = append(manifest.Checksums, ManifestEntry{Path: name, Digest: sum, Bytes: size})
	}
	sbom, err := recordsWriteSBOM(out, result, modules, goVersion)
	if err != nil {
		return err
	}
	manifest.SBOMs = append(manifest.SBOMs, sbom)
	provenance, err := recordsWriteProvenance(out, result, opts, goVersion, epoch)
	if err != nil {
		return err
	}
	manifest.Provenance = append(manifest.Provenance, provenance)
	notices, err := recordsWriteNotices(out, repo, result, modules, goVersion, run)
	if err != nil {
		return err
	}
	manifest.Notices = append(manifest.Notices, notices)
	seen := map[string]bool{}
	for _, from := range opts.Qualification {
		name := "legion-" + version + ".qualification-" + filepath.Base(from)
		if seen[name] {
			return fmt.Errorf("package-release: two qualification records are named %s", filepath.Base(from))
		}
		seen[name] = true
		entry, err := recordsCopyIn(out, from, name)
		if err != nil {
			return err
		}
		manifest.QualificationArtifacts = append(manifest.QualificationArtifacts, entry)
	}
	_, err = recordsWriteJSON(filepath.Join(out, ReleaseManifestName(version)), manifest, true)
	return err
}

func recordsVerify(out, version string) error {
	path := filepath.Join(out, ReleaseManifestName(version))
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("package-release: %w", err)
	}
	var manifest ReleaseManifest
	if json.Unmarshal(raw, &manifest) != nil || manifest.SchemaVersion != 1 || manifest.Kind != recordsManifestKind || manifest.Version != version {
		return fmt.Errorf("package-release: %s is not the release manifest of %s", path, version)
	}
	sections := [][]ManifestEntry{manifest.Artifacts, manifest.Checksums, manifest.SBOMs, manifest.Provenance, manifest.Notices, manifest.Signatures, manifest.Notarization, manifest.QualificationArtifacts}
	for _, required := range sections[:5] {
		if len(required) == 0 {
			return fmt.Errorf("package-release: %s does not list every record of the release", path)
		}
	}
	for _, section := range sections {
		for _, entry := range section {
			if entry.Path == "" || entry.Path != filepath.Base(entry.Path) {
				return fmt.Errorf("package-release: the manifest names a file outside the folder: %q", entry.Path)
			}
			sum, _, err := archiveDigest(filepath.Join(out, entry.Path))
			if err != nil {
				return fmt.Errorf("package-release: %w", err)
			}
			if sum != entry.Digest {
				return fmt.Errorf("package-release: %s does not match the manifest: expected %s, got %s", entry.Path, entry.Digest, sum)
			}
		}
	}
	return nil
}
