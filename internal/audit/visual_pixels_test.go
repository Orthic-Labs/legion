package audit

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestCompareVisualPixelsValid(t *testing.T) {
	baseline := visualPNG(t, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	match, err := compareVisualPixels(baseline, visualPNG(t, color.RGBA{R: 10, G: 20, B: 30, A: 255}))
	if err != nil || match["status"] != "match" || match["changed_pixels"] != uint64(0) {
		t.Fatalf("match=%v err=%v", match, err)
	}
	different, err := compareVisualPixels(baseline, visualPNG(t, color.RGBA{R: 11, G: 20, B: 30, A: 255}))
	if err != nil || different["status"] != "different" || different["changed_pixels"] != uint64(1) {
		t.Fatalf("different=%v err=%v", different, err)
	}
}

func TestCompareVisualPixelsInvalid(t *testing.T) {
	if _, err := compareVisualPixels([]byte("not png"), []byte("not png")); err == nil {
		t.Fatal("invalid PNG was accepted")
	}
}

func TestCompareVisualPixelsBounds(t *testing.T) {
	tooLarge := make([]byte, maxVisualPNGBytes+1)
	if _, err := compareVisualPixels(tooLarge, tooLarge); err == nil {
		t.Fatal("oversized PNG was accepted")
	}
	var header [24]byte
	copy(header[:8], []byte{137, 80, 78, 71, 13, 10, 26, 10})
	copy(header[12:16], []byte("IHDR"))
	header[19] = 1
	header[23] = 1
	if _, err := compareVisualPixels(header[:], header[:]); err == nil {
		t.Fatal("invalid bounded PNG was accepted")
	}
}

func visualPNG(t *testing.T, fill color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.SetRGBA(0, 0, fill)
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestVisualDiffThresholdAlphaAndMaskUnion(t *testing.T) {
	encode := func(r uint8) []byte {
		im := image.NewNRGBA(image.Rect(0, 0, 3, 1))
		im.SetNRGBA(0, 0, color.NRGBA{R: r})
		im.SetNRGBA(1, 0, color.NRGBA{R: r, A: 128})
		var b bytes.Buffer
		if err := png.Encode(&b, im); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	left, right := encode(0), encode(10)
	mask := map[string]any{"x": 0, "y": 0, "width": 1, "height": 1}
	options := map[string]any{"masks": []any{mask, mask}, "maxChangedRatio": 0.5}
	spec := map[string]any{"diff": options}
	result, err := compareVisualWithPolicy(left, right, spec, nil)
	if err != nil || result["status"] != "match" || result["compared_pixels"] != uint64(2) || result["changed_pixels"] != uint64(1) || result["max_channel_delta"] != uint64(10) {
		t.Fatalf("%v %v", result, err)
	}
	result, err = compareVisualWithPolicy(left, right, spec, map[string]any{"diff": map[string]any{"channelThreshold": 9}})
	if err != nil || result["changed_pixels"] != uint64(2) {
		t.Fatalf("override: %v %v", result, err)
	}
	for _, bad := range []any{nil, []any{map[string]any{"x": 0, "y": 0, "width": 3, "height": 1}}, []any{map[string]any{"x": 3, "y": 0, "width": 1, "height": 1}}} {
		options["masks"] = bad
		if _, err := compareVisualWithPolicy(left, right, spec, nil); err == nil {
			t.Fatal("invalid mask accepted")
		}
	}
}
