package audit

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
)

const visualSpecOutput = "checks/visual-spec.json"

// RunOrdinaryVisual freezes only the images explicitly named beside a local
// spec. Compare private copies, then retain those exact bytes for verification.
// This input cannot modify a signed plan or turn an ordinary run into a release.
func RunOrdinaryVisual(ctx context.Context, p *NativePlan, path string) (map[string]any, map[string][]byte, error) {
	if p == nil || p.providerInputs == nil || len(p.Sealed.Raw) != 0 {
		return nil, nil, errors.New("visual input requires an ordinary scope")
	}
	envelope, err := decodeVerifyDocument(p.providerInputs)
	if err != nil {
		return nil, nil, err
	}
	body, _ := nestedMap(envelope, "nativePlan", "plan")
	var runner map[string]any
	for _, item := range anySlice(body["providers"]) {
		slot, _ := item.(map[string]any)
		if slot["id"] == visualProviderID {
			runner, _ = nestedMap(slot, "configuration", "runner")
		}
	}
	if runner == nil {
		return nil, nil, errors.New("no visual scope in this repository")
	}
	full, err := filepath.Abs(path)
	if err != nil {
		return nil, nil, err
	}
	root := filepath.Dir(full)
	raw, err := readConfined(root, full, 1<<20)
	if err != nil {
		return nil, nil, fmt.Errorf("visual spec unavailable: %w", err)
	}
	spec, err := decodeVerifyDocument(raw)
	if err != nil {
		return nil, nil, err
	}
	if err = validateVisualSpec(spec); err != nil {
		return nil, nil, err
	}
	expected, _ := nestedMap(spec, "expected")
	cases := anySlice(expected["cases"])
	captures := anySlice(spec["captures"])
	if len(expected) != 1 || len(cases) == 0 || len(cases) > 256 || len(captures) > 256 {
		return nil, nil, errors.New("declare 1 to 256 expected.cases and at most 256 captures")
	}
	wanted := map[string]bool{}
	for _, item := range cases {
		c, _ := item.(map[string]any)
		key := visualKey(c)
		if !ordinaryCase(c, false) || wanted[key] {
			return nil, nil, errors.New("invalid or duplicate expected visual case")
		}
		wanted[key] = true
	}
	tmp, err := os.MkdirTemp("", "legion-visual-")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(tmp)
	// The system's temporary folder is behind a link on macOS; the reader below
	// refuses a file whose real path is outside its root.
	if tmp, err = filepath.EvalSymlinks(tmp); err != nil {
		return nil, nil, err
	}
	ids := map[string]bool{}
	outputs := map[string][]byte{}
	total := 0
	var actuals, baselines []os.FileInfo
	for i, item := range captures {
		c, _ := item.(map[string]any)
		key, id := visualKey(c), strings.TrimSpace(stringValue(c["id"]))
		if id == "" || ids[id] || !wanted[key] || !ordinaryCase(c, true) {
			return nil, nil, errors.New("invalid, duplicate or unexpected visual capture")
		}
		ids[id] = true
		delete(wanted, key)
		for _, role := range []string{"path", "baseline"} {
			if err := ctx.Err(); err != nil {
				return nil, nil, err
			}
			name, ok := c[role].(string)
			if !ok {
				continue
			}
			if strings.ContainsAny(name, ":\\") || !strings.EqualFold(filepath.Ext(name), ".png") || !visualRelative(name) {
				return nil, nil, errors.New("visual artifacts must be relative PNG paths")
			}
			local := fmt.Sprintf("visual-%03d-%s.png", i+1, role)
			c[role] = local
			data, e := visualRead(root, name)
			if e != nil {
				continue
			} // The comparator reports a missing input as a gap.
			total += len(data)
			if total > 128<<20 {
				return nil, nil, errors.New("visual input exceeds 128 MiB")
			}
			info, e := os.Lstat(filepath.Join(root, filepath.FromSlash(name)))
			if e != nil || !info.Mode().IsRegular() {
				continue
			}
			if role == "path" {
				for _, prev := range actuals {
					if os.SameFile(info, prev) {
						return nil, nil, errors.New("capture reused across visual cases")
					}
				}
				actuals = append(actuals, info)
			} else {
				baselines = append(baselines, info)
			}
			img, e := decodeVisualPNG(data)
			if e != nil || uniformVisual(img) {
				continue
			}
			if e = os.WriteFile(filepath.Join(tmp, local), data, 0600); e != nil {
				return nil, nil, e
			}
			outputs["checks/"+local] = data
		}
	}
	for _, actual := range actuals {
		for _, baseline := range baselines {
			if os.SameFile(actual, baseline) {
				return nil, nil, errors.New("a capture cannot serve as its own baseline")
			}
		}
	}
	normalized := objectBytes(spec)
	outputs[visualSpecOutput] = normalized
	runner["visual"] = map[string]any{"spec": spec, "specDigest": visualDigest(normalized)}
	observed, err := RunArtifactProvider(tmp, visualProviderID, marshalRuntimeJSON(envelope), p.Inventory, p.InventoryDigest)
	if err != nil {
		return nil, nil, err
	}
	return observed, outputs, nil
}

func ordinaryCase(c map[string]any, capture bool) bool {
	for k, v := range c {
		switch k {
		case "route", "state", "viewport", "theme", "locale", "platform":
			if strings.TrimSpace(stringValue(v)) == "" {
				return false
			}
		case "id", "path", "baseline", "diff":
			if !capture {
				return false
			}
		default:
			return false
		}
	}
	return strings.TrimSpace(stringValue(c["route"])) != ""
}

// A blank frame cannot establish visual coverage, even if both files match.
func uniformVisual(img image.Image) bool {
	b := img.Bounds()
	r, g, blue, a := img.At(b.Min.X, b.Min.Y).RGBA()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			cr, cg, cb, ca := img.At(x, y).RGBA()
			if cr != r || cg != g || cb != blue || ca != a {
				return false
			}
		}
	}
	return true
}
