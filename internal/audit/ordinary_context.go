package audit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// Context is supplementary evidence, e.g. a published requirement outside a
// changed file. It cannot grant credit or supply a finding's primary anchor.
func reviewContext(files FrozenFiles, requested, isolated []string) ([]unitPath, error) {
	if len(requested) == 0 {
		return nil, nil
	}
	paths := slices.Clone(requested)
	slices.Sort(paths)
	eligible := map[string]string{}
	for _, f := range files.Judged() {
		eligible[f.Path] = f.Digest
	}
	var out []unitPath
	for i, p := range paths {
		if eligible[p] == "" || (i > 0 && paths[i-1] == p) || slices.Contains(isolated, p) {
			return nil, fmt.Errorf("unknown, repeated or isolated context file %q", p)
		}
		out = append(out, unitPath{Path: p, Digest: eligible[p]})
	}
	return out, nil
}

func (p ReviewPlan) packetDigest(id string, paths []string, digests map[string]string) string {
	base := unitDigest(id, paths, digests)
	if len(p.Context) == 0 {
		return base
	}
	return bytesDigest(append([]byte(base+"\ncontext\n"), objectBytes(p.Context)...))
}

func (p ReviewPlan) packet(u ReviewUnit, digests map[string]string) ([]byte, error) {
	doc := unitFile{SchemaVersion: 1, Kind: ordinaryUnitKind, Unit: u.ID, Digest: u.Digest, FilesDigest: p.FilesDigest, Context: p.Context}
	for _, name := range u.Files {
		doc.Files = append(doc.Files, unitPath{Path: name, Digest: digests[name]})
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

// The record must match the packet the host actually reads, not only the
// assignment listed in review.json. Historical plans used a different format.
func (p ReviewPlan) checkPacket(run string, u ReviewUnit, digests map[string]string) error {
	if p.Limits == nil {
		return nil
	}
	expected, err := p.packet(u, digests)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(run)
	if err != nil {
		return err
	}
	defer root.Close()
	dir, err := root.Lstat("units")
	if err != nil || !dir.IsDir() {
		return errors.New("missing or redirected unit directory")
	}
	name := filepath.Join("units", u.ID+".json")
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(expected)) {
		return fmt.Errorf("missing or changed unit %s", u.ID)
	}
	raw, err := root.ReadFile(name)
	if err != nil || !bytes.Equal(raw, expected) {
		return fmt.Errorf("packet %s differs from the assignment", u.ID)
	}
	return nil
}

func (p ReviewPlan) checkContext(root string, byPath map[string]FrozenFile) error {
	if len(p.Context) == 0 {
		return nil
	}
	inputs := make([]FrozenFile, 0, len(p.Context))
	for _, doc := range p.Context {
		inputs = append(inputs, byPath[doc.Path])
	}
	_, err := ReadJudgedSources(root, inputs)
	return err
}
