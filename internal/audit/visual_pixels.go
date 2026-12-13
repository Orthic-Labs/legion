package audit

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
)

const (
	maxVisualPNGBytes        = 64 * 1024 * 1024
	maxVisualPNGDimension    = 16_384
	maxVisualDecodedPNGBytes = 64 * 1024 * 1024
)

// compareVisualPixels compares decoded RGBA pixels, so PNG encoding metadata
// cannot turn an unchanged rendered image into a mismatch.
func compareVisualPixels(baseline, capture []byte) (map[string]any, error) {
	return compareVisualWithPolicy(baseline, capture, nil, nil)
}

type visualPixelMask struct {
	X      uint64 `json:"x"`
	Y      uint64 `json:"y"`
	Width  uint64 `json:"width"`
	Height uint64 `json:"height"`
}

func visualDiffPolicy(spec, capture map[string]any) (float64, float64, []visualPixelMask, error) {
	raw := capture["diff"]
	if raw == nil {
		raw = spec["diff"]
	}
	masks := []visualPixelMask{}
	if raw == nil {
		return 0, 0, masks, nil
	}
	options, ok := raw.(map[string]any)
	if !ok {
		return 0, 0, nil, fmt.Errorf("diff options must be an object")
	}
	values := [2]float64{}
	for i, key := range []string{"channelThreshold", "maxChangedRatio"} {
		v, present := options[key]
		if !present {
			continue
		}
		switch n := v.(type) {
		case json.Number:
			parsed, err := n.Float64()
			if err != nil {
				return 0, 0, nil, fmt.Errorf("invalid diff.%s", key)
			}
			values[i] = parsed
		case float64:
			values[i] = n
		default:
			integer, ok := numberAny(v)
			if !ok {
				return 0, 0, nil, fmt.Errorf("invalid diff.%s", key)
			}
			values[i] = float64(integer)
		}
		if math.IsNaN(values[i]) || values[i] < 0 || values[i] > [2]float64{255, 1}[i] {
			return 0, 0, nil, fmt.Errorf("diff.%s out of range", key)
		}
	}
	if raw, present := options["masks"]; present {
		rows, ok := raw.([]any)
		if !ok || len(rows) > 256 {
			return 0, 0, nil, fmt.Errorf("invalid diff masks")
		}
		for i, row := range rows {
			item, _ := row.(map[string]any)
			coords := [4]uint64{}
			for j, k := range []string{"x", "y", "width", "height"} {
				n, ok := numberAny(item[k])
				if !ok || n > maxVisualPNGDimension || j >= 2 && n == 0 {
					return 0, 0, nil, fmt.Errorf("invalid diff mask %d.%s", i, k)
				}
				coords[j] = n
			}
			if coords[0]+coords[2] > maxVisualPNGDimension || coords[1]+coords[3] > maxVisualPNGDimension {
				return 0, 0, nil, fmt.Errorf("diff mask outside maximum dimensions")
			}
			masks = append(masks, visualPixelMask{coords[0], coords[1], coords[2], coords[3]})
		}
	}
	return values[0], values[1], masks, nil
}

func compareVisualWithPolicy(baseline, capture []byte, spec, record map[string]any) (map[string]any, error) {
	threshold, allowed, masks, err := visualDiffPolicy(spec, record)
	if err != nil {
		return nil, err
	}
	base, err := decodeVisualPNG(baseline)
	if err != nil {
		return nil, fmt.Errorf("baseline PNG: %w", err)
	}
	actual, err := decodeVisualPNG(capture)
	if err != nil {
		return nil, fmt.Errorf("capture PNG: %w", err)
	}
	if base.Bounds().Dx() != actual.Bounds().Dx() || base.Bounds().Dy() != actual.Bounds().Dy() {
		dimensions := func(img image.Image) map[string]int {
			return map[string]int{"width": img.Bounds().Dx(), "height": img.Bounds().Dy()}
		}
		return map[string]any{"status": "different", "reason": "dimensions-differ", "actual": dimensions(actual), "baseline": dimensions(base)}, nil
	}

	width, height := base.Bounds().Dx(), base.Bounds().Dy()
	var changed, maxDelta, totalDelta uint64
	var compared uint64
	for i, mask := range masks {
		if mask.X+mask.Width > uint64(width) || mask.Y+mask.Height > uint64(height) {
			return nil, fmt.Errorf("mask %d outside image", i)
		}
	}
	edges := make([]int, width+1)
	for y := 0; y < height; y++ {
		clear(edges)
		for _, mask := range masks {
			if uint64(y) >= mask.Y && uint64(y) < mask.Y+mask.Height {
				edges[mask.X]++
				edges[mask.X+mask.Width]--
			}
		}
		active := 0
		for x := 0; x < width; x++ {
			active += edges[x]
			if active > 0 {
				continue
			}
			compared++
			bp := colorRGBA(base.At(x, y))
			ap := colorRGBA(actual.At(x, y))
			pixelChanged := false
			for channel := 0; channel < 4; channel++ {
				delta := absDiff(bp[channel], ap[channel])
				if delta > maxDelta {
					maxDelta = delta
				}
				totalDelta += uint64(delta)
				pixelChanged = pixelChanged || float64(delta) > threshold
			}
			if pixelChanged {
				changed++
			}
		}
	}
	if compared == 0 {
		return nil, fmt.Errorf("PNG has no compared pixels")
	}
	return map[string]any{
		"status":             map[bool]string{true: "different", false: "match"}[float64(changed)/float64(compared) > allowed],
		"width":              width,
		"height":             height,
		"changed_ratio":      float64(changed) / float64(compared),
		"changed_pixels":     changed,
		"compared_pixels":    compared,
		"max_channel_delta":  maxDelta,
		"mean_channel_delta": float64(totalDelta) / float64(compared*4),
		"channel_threshold":  threshold,
		"max_changed_ratio":  allowed,
		"masks":              masks,
	}, nil
}

func decodeVisualPNG(data []byte) (image.Image, error) {
	if len(data) > maxVisualPNGBytes {
		return nil, fmt.Errorf("encoded PNG has %d bytes (maximum %d)", len(data), maxVisualPNGBytes)
	}
	if len(data) < 33 || !bytes.Equal(data[:8], []byte{137, 80, 78, 71, 13, 10, 26, 10}) || string(data[12:16]) != "IHDR" {
		return nil, fmt.Errorf("invalid PNG signature or IHDR")
	}
	width, height := binary.BigEndian.Uint32(data[16:20]), binary.BigEndian.Uint32(data[20:24])
	decodedBytes := uint64(width) * uint64(height) * 4
	if width == 0 || height == 0 || width > maxVisualPNGDimension || height > maxVisualPNGDimension || decodedBytes > maxVisualDecodedPNGBytes {
		return nil, fmt.Errorf("decoded PNG dimensions %dx%d exceed configured bounds", width, height)
	}
	if data[24] == 16 && (data[25] == 2 || data[25] == 4 || data[25] == 6) && decodedBytes*2 > maxVisualDecodedPNGBytes {
		return nil, fmt.Errorf("16-bit PNG exceeds decode allocation limit")
	}
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("PNG decode failed: %w", err)
	}
	return decoded, nil
}

// PNG stores straight alpha. Color.RGBA premultiplies away hidden RGB.
func colorRGBA(c color.Color) [4]uint8 {
	if n, ok := c.(color.NRGBA); ok {
		return [4]uint8{n.R, n.G, n.B, n.A}
	}
	n := color.NRGBA64Model.Convert(c).(color.NRGBA64)
	scale := func(v uint16) uint8 { return uint8((uint32(v) + 128) / 257) }
	return [4]uint8{scale(n.R), scale(n.G), scale(n.B), scale(n.A)}
}

func absDiff(a, b uint8) uint64 {
	if a > b {
		return uint64(a - b)
	}
	return uint64(b - a)
}
