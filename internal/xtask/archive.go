package xtask

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

type ReleaseTarget struct {
	GOOS   string
	GOARCH string
}

type ArchiveOptions struct {
	RepoRoot string
	Out      string
	Targets  []ReleaseTarget
	Force    bool
	Epoch    int64
	Signed   map[string]string

	Notarization  map[string]string
	Qualification []string
	Builder       string
	Invocation    string
	Compact       bool
}

type ReleaseArchive struct {
	File          string `json:"file"`
	Platform      string `json:"platform"`
	Architecture  string `json:"architecture"`
	GOOS          string `json:"goos"`
	GOARCH        string `json:"goarch"`
	Bytes         int64  `json:"bytes"`
	SHA256        string `json:"sha256"`
	RuntimeSHA256 string `json:"runtimeSha256"`
	AssetsSHA256  string `json:"assetsSha256"`
	Entries       int    `json:"entries"`
	Signed        bool   `json:"signed"`

	inspected releasePrograms
	compact   *ReleaseArchive
	pending   *archiveCompactJob
}

type ReleaseArchives struct {
	SchemaVersion  int              `json:"schemaVersion"`
	Kind           string           `json:"kind"`
	Status         string           `json:"status"`
	ReleaseVersion string           `json:"releaseVersion"`
	SourceRevision string           `json:"sourceRevision,omitempty"`
	Signed         bool             `json:"signed"`
	Output         string           `json:"output,omitempty"`
	Archives       []ReleaseArchive `json:"archives"`
	Compact        []ReleaseArchive `json:"compact,omitempty"`
}

const (
	archiveManifestName = "release-archives.json"
	archiveSumsName     = "SHA256SUMS"
	archiveKind         = "legion-release-archives"
	archiveDefaultEpoch = 315532800
)

func DefaultReleaseTargets() []ReleaseTarget {
	return []ReleaseTarget{
		{GOOS: "darwin", GOARCH: "arm64"},
		{GOOS: "windows", GOARCH: "amd64"},
		{GOOS: "linux", GOARCH: "amd64"},
		{GOOS: "linux", GOARCH: "arm64"},
	}
}

func ParseReleaseTargets(value string) ([]ReleaseTarget, error) {
	if strings.TrimSpace(value) == "" {
		return DefaultReleaseTargets(), nil
	}
	var targets []ReleaseTarget
	seen := map[string]bool{}
	for _, item := range strings.Split(value, ",") {
		parts := strings.Split(strings.TrimSpace(item), "/")
		if len(parts) != 2 || !assembleToken(parts[0]) || !assembleToken(parts[1]) {
			return nil, fmt.Errorf("package-release: a target is written os/arch, as in linux/amd64: %q", item)
		}
		key := parts[0] + "/" + parts[1]
		if seen[key] {
			return nil, fmt.Errorf("package-release: target %s is listed twice", key)
		}
		seen[key] = true
		targets = append(targets, ReleaseTarget{GOOS: parts[0], GOARCH: parts[1]})
	}
	return targets, nil
}

func PackageReleaseArchives(opts ArchiveOptions, run CommandRunner) (ReleaseArchives, error) {
	result := ReleaseArchives{SchemaVersion: 1, Kind: archiveKind}
	if opts.RepoRoot == "" {
		return result, fmt.Errorf("package-release: a repository root is required")
	}
	if runtime.GOOS == "windows" {
		return result, fmt.Errorf("package-release: run it on Linux or macOS; a Windows file system does not keep the executable bit the archives record")
	}
	repo, err := filepath.Abs(opts.RepoRoot)
	if err != nil {
		return result, err
	}
	version, err := assembleReleaseVersion(repo)
	if err != nil {
		return result, err
	}
	out := opts.Out
	if out == "" {
		out = filepath.Join(repo, "dist", "release", "legion-"+version)
	}
	if out, err = filepath.Abs(out); err != nil {
		return result, err
	}
	if err := archivePrepareOutput(repo, out, opts.Force); err != nil {
		return result, err
	}
	targets := opts.Targets
	if len(targets) == 0 {
		targets = DefaultReleaseTargets()
	}
	epoch := opts.Epoch
	if epoch <= 0 {
		epoch = archiveDefaultEpoch
	}
	work, err := os.MkdirTemp("", "legion-package-release-")
	if err != nil {
		return result, err
	}
	defer os.RemoveAll(work)
	var jobs []*archiveCompactJob
	defer func() { archiveWaitCompact(jobs) }()
	result.ReleaseVersion = version
	result.SourceRevision = assembleGitHead(repo)
	result.Output = out
	for key := range opts.Signed {
		known := false
		for _, target := range targets {
			known = known || key == target.GOOS+"/"+target.GOARCH
		}
		if !known {
			return result, fmt.Errorf("package-release: signed programs were given for %s, which is not a target of this release", key)
		}
	}
	for key := range opts.Notarization {
		if opts.Signed[key] == "" || !strings.HasPrefix(key, "darwin/") {
			return result, fmt.Errorf("package-release: a notarization answer was given for %s, which is not a macOS target with signed programs", key)
		}
	}
	signable, signed := 0, 0
	for _, target := range targets {
		from := opts.Signed[target.GOOS+"/"+target.GOARCH]
		archive, err := archiveOneTarget(repo, work, out, version, target, epoch, from, opts.Compact, run)
		if err != nil {
			return result, err
		}
		status := recordsSignatureStatus(archive.inspected.Programs)
		if from != "" && status == recordsUnsigned {
			return result, fmt.Errorf("package-release: the programs given as signed for %s/%s in %s carry no signature", target.GOOS, target.GOARCH, from)
		}
		archive.Signed = from != "" && status == recordsSigned
		if target.GOOS == "darwin" || target.GOOS == "windows" {
			signable++
			if archive.Signed {
				signed++
			}
		}
		if archive.pending != nil {
			jobs = append(jobs, archive.pending)
		}
		result.Archives = append(result.Archives, archive)
	}
	archiveWaitCompact(jobs)
	for _, archive := range result.Archives {
		if archive.compact == nil {
			continue
		}
		job := archive.pending
		if job.err != nil {
			return result, fmt.Errorf("package-release: %s: %w", archive.compact.File, job.err)
		}
		compact := *archive.compact
		compact.SHA256, compact.Bytes, compact.Signed = job.sum, job.size, archive.Signed
		result.Compact = append(result.Compact, compact)
	}
	result.Signed = signable > 0 && signed == signable
	if err := archiveWriteRecords(out, result); err != nil {
		return result, err
	}
	if err := recordsWrite(out, repo, result, opts, epoch, run); err != nil {
		return result, err
	}
	result.Status = "complete"
	return result, nil
}

func DefaultReleaseOutput(repoRoot string) (string, error) {
	repo, err := filepath.Abs(repoRoot)
	if err != nil {
		return "", err
	}
	version, err := assembleReleaseVersion(repo)
	if err != nil {
		return "", err
	}
	return filepath.Join(repo, "dist", "release", "legion-"+version), nil
}

func archivePrepareOutput(repo, out string, force bool) error {
	if out == repo || strings.HasPrefix(repo+string(os.PathSeparator), out+string(os.PathSeparator)) {
		return fmt.Errorf("package-release: the output must not hold the repository: %s", out)
	}
	entries, err := os.ReadDir(out)
	if os.IsNotExist(err) {
		return os.MkdirAll(out, 0o755)
	}
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return nil
	}
	if _, err := os.Stat(filepath.Join(out, archiveManifestName)); err != nil {
		return fmt.Errorf("package-release: %s is not empty and holds no %s; it is left alone", out, archiveManifestName)
	}
	if !force {
		return fmt.Errorf("package-release: %s already holds a release; pass --force to replace it", out)
	}
	if err := os.RemoveAll(out); err != nil {
		return err
	}
	return os.MkdirAll(out, 0o755)
}

func archiveOneTarget(repo, work, out, version string, target ReleaseTarget, epoch int64, signed string, compact bool, run CommandRunner) (ReleaseArchive, error) {
	label := target.GOOS + "-" + target.GOARCH
	bin := filepath.Join(work, label, "bin")
	if signed != "" {
		entries, err := os.ReadDir(signed)
		if err != nil || len(entries) == 0 {
			return ReleaseArchive{}, fmt.Errorf("package-release: no signed programs for %s/%s in %s", target.GOOS, target.GOARCH, signed)
		}
		bin = signed
	} else if _, err := BuildBinaries(BuildOptions{RepoRoot: repo, OutDir: bin, GOOS: target.GOOS, GOARCH: target.GOARCH, Static: true}, run); err != nil {
		return ReleaseArchive{}, err
	}
	tree := filepath.Join(work, label, "tree")
	assembled, err := AssembleNativeRelease(AssembleOptions{RepoRoot: repo, BinDir: bin, Out: tree, Platform: target.GOOS, Architecture: target.GOARCH, Provenance: "release-archive://" + label + "/" + version})
	if err != nil {
		return ReleaseArchive{}, err
	}
	base := "legion-" + version + "-" + assembled.Platform + "-" + assembled.Architecture
	name := base + ".tar.gz"
	if target.GOOS == "windows" {
		name = base + ".zip"
	}
	files, err := archiveListTree(tree)
	if err != nil {
		return ReleaseArchive{}, err
	}
	inspected, err := recordsInspectPrograms(filepath.Join(tree, "bin"), target.GOOS)
	if err != nil {
		return ReleaseArchive{}, err
	}
	dest := filepath.Join(out, name)
	stamp := time.Unix(epoch, 0).UTC()
	if target.GOOS == "windows" {
		err = archiveWriteZip(dest, tree, base, files, stamp)
	} else {
		err = archiveWriteTar(dest, tree, base, files, stamp, true)
	}
	if err != nil {
		return ReleaseArchive{}, fmt.Errorf("package-release: %s: %w", name, err)
	}
	sum, size, err := archiveDigest(dest)
	if err != nil {
		return ReleaseArchive{}, err
	}
	if err := os.WriteFile(dest+".sha256", []byte(sum+"  "+name+"\n"), 0o644); err != nil {
		return ReleaseArchive{}, err
	}
	archive := ReleaseArchive{File: name, Platform: assembled.Platform, Architecture: assembled.Architecture, GOOS: target.GOOS, GOARCH: target.GOARCH,
		Bytes: size, SHA256: sum, RuntimeSHA256: assembled.RuntimeSHA256, AssetsSHA256: assembled.AssetsSHA256, Entries: len(files), inspected: inspected}
	if compact {
		small := archive
		small.File = base + ".tar.xz"
		small.inspected = releasePrograms{}
		job := &archiveCompactJob{done: make(chan struct{})}
		go func() {
			defer close(job.done)
			job.sum, job.size, job.err = archiveWriteCompact(filepath.Join(out, small.File), tree, base, files, stamp)
		}()
		archive.compact = &small
		archive.pending = job
	}
	return archive, nil
}

type archiveCompactJob struct {
	done chan struct{}
	sum  string
	size int64
	err  error
}

func archiveWaitCompact(jobs []*archiveCompactJob) {
	for _, job := range jobs {
		<-job.done
	}
}

func archiveWriteCompact(dest, tree, base string, files []archiveEntry, stamp time.Time) (string, int64, error) {
	xz, err := exec.LookPath("xz")
	if err != nil {
		return "", 0, errors.New("the xz program is not installed; the compact archive needs it")
	}
	plain := dest + ".tar"
	defer os.Remove(plain)
	if err := archiveWriteTar(plain, tree, base, files, stamp, false); err != nil {
		return "", 0, err
	}
	output, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", 0, err
	}
	var problem strings.Builder
	cmd := exec.Command(xz, "-9e", "-T1", "--check=crc64", "-c", plain)
	cmd.Stdout, cmd.Stderr = output, &problem
	err = cmd.Run()
	if closeErr := output.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", 0, fmt.Errorf("xz: %v %s", err, strings.TrimSpace(problem.String()))
	}
	sum, size, err := archiveDigest(dest)
	if err != nil {
		return "", 0, err
	}
	if err := os.WriteFile(dest+".sha256", []byte(sum+"  "+filepath.Base(dest)+"\n"), 0o644); err != nil {
		return "", 0, err
	}
	return sum, size, nil
}

type archiveEntry struct {
	rel        string
	executable bool
	size       int64
}

func archiveListTree(tree string) ([]archiveEntry, error) {
	var files []archiveEntry
	err := filepath.WalkDir(tree, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(tree, p)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("package-release: %s is not a regular file; a release holds no links", rel)
		}
		files = append(files, archiveEntry{rel: filepath.ToSlash(rel), executable: info.Mode().Perm()&0o111 != 0, size: info.Size()})
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("package-release: the assembled tree is empty: %s", tree)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].rel < files[j].rel })
	return files, nil
}

func archiveMode(entry archiveEntry) int64 {
	if entry.executable || strings.HasSuffix(entry.rel, ".exe") {
		return 0o755
	}
	return 0o644
}

func archiveWriteTar(dest, tree, base string, files []archiveEntry, stamp time.Time, gzipped bool) (err error) {
	file, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
	}()
	var sink io.Writer = file
	var zipped *gzip.Writer
	if gzipped {
		if zipped, err = gzip.NewWriterLevel(file, gzip.BestCompression); err != nil {
			return err
		}
		zipped.ModTime = stamp
		sink = zipped
	}
	writer := tar.NewWriter(sink)
	for _, entry := range files {
		header := &tar.Header{Typeflag: tar.TypeReg, Name: path.Join(base, entry.rel), Mode: archiveMode(entry), Size: entry.size, ModTime: stamp, Format: tar.FormatPAX}
		if err := writer.WriteHeader(header); err != nil {
			return err
		}
		if err := archiveCopyInto(writer, filepath.Join(tree, filepath.FromSlash(entry.rel)), entry.size); err != nil {
			return err
		}
	}
	if err := writer.Close(); err != nil {
		return err
	}
	if zipped == nil {
		return nil
	}
	return zipped.Close()
}

func archiveWriteZip(dest, tree, base string, files []archiveEntry, stamp time.Time) (err error) {
	file, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
	}()
	writer := zip.NewWriter(file)
	for _, entry := range files {
		header := &zip.FileHeader{Name: path.Join(base, entry.rel), Method: zip.Deflate, Modified: stamp}
		header.SetMode(fs.FileMode(archiveMode(entry)))
		part, err := writer.CreateHeader(header)
		if err != nil {
			return err
		}
		if err := archiveCopyInto(part, filepath.Join(tree, filepath.FromSlash(entry.rel)), entry.size); err != nil {
			return err
		}
	}
	return writer.Close()
}

func archiveCopyInto(writer io.Writer, source string, size int64) error {
	file, err := os.Open(source)
	if err != nil {
		return err
	}
	defer file.Close()
	copied, err := io.Copy(writer, file)
	if err != nil {
		return err
	}
	if copied != size {
		return fmt.Errorf("%s changed while it was packed", source)
	}
	return nil
}

func archiveDigest(file string) (string, int64, error) {
	handle, err := os.Open(file)
	if err != nil {
		return "", 0, err
	}
	defer handle.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, handle)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(hash.Sum(nil)), size, nil
}

func archiveWriteRecords(out string, result ReleaseArchives) error {
	var sums strings.Builder
	for _, archive := range append(append([]ReleaseArchive{}, result.Archives...), result.Compact...) {
		sums.WriteString(archive.SHA256 + "  " + archive.File + "\n")
	}
	if err := os.WriteFile(filepath.Join(out, archiveSumsName), []byte(sums.String()), 0o644); err != nil {
		return err
	}
	record := result
	record.Status = ""
	record.Output = ""
	raw, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(out, archiveManifestName), append(raw, '\n'), 0o644)
}

func VerifyReleaseArchives(out string) (ReleaseArchives, error) {
	var record ReleaseArchives
	raw, err := os.ReadFile(filepath.Join(out, archiveManifestName))
	if err != nil {
		return record, fmt.Errorf("package-release: %w", err)
	}
	if json.Unmarshal(raw, &record) != nil || record.SchemaVersion != 1 || record.Kind != archiveKind || len(record.Archives) == 0 {
		return record, fmt.Errorf("package-release: %s is not a release archive record", filepath.Join(out, archiveManifestName))
	}
	sums, err := os.ReadFile(filepath.Join(out, archiveSumsName))
	if err != nil {
		return record, fmt.Errorf("package-release: %w", err)
	}
	listed := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(sums)), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return record, fmt.Errorf("package-release: %s has a line that is not a checksum and a name", archiveSumsName)
		}
		listed[fields[1]] = fields[0]
	}
	all := append(append([]ReleaseArchive{}, record.Archives...), record.Compact...)
	if len(listed) != len(all) {
		return record, fmt.Errorf("package-release: %s lists %d archives and the record lists %d", archiveSumsName, len(listed), len(all))
	}
	for _, archive := range all {
		if archive.File != filepath.Base(archive.File) || !assembleToken(archive.File) {
			return record, fmt.Errorf("package-release: the record names an archive outside the folder: %q", archive.File)
		}
		sum, size, err := archiveDigest(filepath.Join(out, archive.File))
		if err != nil {
			return record, fmt.Errorf("package-release: %w", err)
		}
		if sum != archive.SHA256 || size != archive.Bytes {
			return record, fmt.Errorf("package-release: %s does not match the record: expected %s (%d bytes), got %s (%d bytes)", archive.File, archive.SHA256, archive.Bytes, sum, size)
		}
		if listed[archive.File] != sum {
			return record, fmt.Errorf("package-release: %s does not match %s", archive.File, archiveSumsName)
		}
		side, err := os.ReadFile(filepath.Join(out, archive.File+".sha256"))
		if err != nil {
			return record, fmt.Errorf("package-release: %w", err)
		}
		if fields := strings.Fields(string(side)); len(fields) == 0 || fields[0] != sum {
			return record, fmt.Errorf("package-release: %s.sha256 does not match the archive", archive.File)
		}
	}
	if err := recordsVerify(out, record.ReleaseVersion); err != nil {
		return record, err
	}
	record.Status = "verified"
	record.Output = out
	return record, nil
}
