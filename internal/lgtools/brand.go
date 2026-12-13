package lgtools

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/Orthic-Labs/legion/internal/repoctx"
)

const brandUsage = "usage: contrast <fg> <bg> | oklch <hex> | oklch-to-hex <L> <C> <H> | audit '<json>'"

// colorCheckError is a user-facing failure (color_check.ColorCheckError).
type colorCheckError struct{ msg string }

func (e colorCheckError) Error() string { return e.msg }

// roundRust rounds half away from zero the way color_check.rust_round does.
func roundRust(x float64) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return x
	}
	if x < 0 {
		return -roundRust(-x)
	}
	f := math.Floor(x)
	if x-f >= 0.5 {
		return f + 1
	}
	return f
}

// roundTo rounds n to d decimal places (color_check.round_to).
func roundTo(n float64, d int) float64 {
	f := math.Pow10(d)
	return roundRust(n*f) / f
}

func isHexDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

// hexToRGB parses #rgb or #rrggbb (color_check.hex_to_rgb).
func hexToRGB(hexStr string) ([3]float64, error) {
	h := strings.TrimLeft(strings.TrimSpace(hexStr), "#")
	s := h
	if len(h) == 3 {
		s = h[0:1] + h[0:1] + h[1:2] + h[1:2] + h[2:3] + h[2:3]
	}
	if len(s) != 6 || !isHexDigits(s) {
		return [3]float64{}, colorCheckError{"bad hex: " + hexStr}
	}
	var out [3]float64
	for i := 0; i < 3; i++ {
		n, _ := strconv.ParseUint(s[2*i:2*i+2], 16, 8)
		out[i] = float64(n)
	}
	return out, nil
}

// channelByte clamps a channel to 0..255 and rounds it (color_check.channel_byte).
func channelByte(n float64) int {
	if math.IsNaN(n) {
		return 0
	}
	return int(roundRust(math.Min(math.Max(n, 0.0), 255.0)))
}

func rgbToHex(r, g, b float64) string {
	return fmt.Sprintf("#%02x%02x%02x", channelByte(r), channelByte(g), channelByte(b))
}

func srgbToLinear(c float64) float64 {
	x := c / 255.0
	if x <= 0.04045 {
		return x / 12.92
	}
	return math.Pow((x+0.055)/1.055, 2.4)
}

func linearToSRGB(x float64) float64 {
	var c float64
	if x <= 0.0031308 {
		c = x * 12.92
	} else {
		c = 1.055*math.Pow(x, 1.0/2.4) - 0.055
	}
	return c * 255.0
}

func relLuminance(rgb [3]float64) float64 {
	r, g, b := srgbToLinear(rgb[0]), srgbToLinear(rgb[1]), srgbToLinear(rgb[2])
	return 0.2126*r + 0.7152*g + 0.0722*b
}

func contrastRatio(fg, bg string) (float64, error) {
	fgRGB, err := hexToRGB(fg)
	if err != nil {
		return 0, err
	}
	l1 := relLuminance(fgRGB)
	bgRGB, err := hexToRGB(bg)
	if err != nil {
		return 0, err
	}
	l2 := relLuminance(bgRGB)
	hi, lo := l1, l2
	if l1 < l2 {
		hi, lo = l2, l1
	}
	return (hi + 0.05) / (lo + 0.05), nil
}

func srgbToOKLCH(hexStr string) (float64, float64, float64, error) {
	rgb, err := hexToRGB(hexStr)
	if err != nil {
		return 0, 0, 0, err
	}
	r, g, b := srgbToLinear(rgb[0]), srgbToLinear(rgb[1]), srgbToLinear(rgb[2])
	l := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	s := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	ll := 0.2104542553*l + 0.7936177850*m - 0.0040720468*s
	a := 1.9779984951*l - 2.4285922050*m + 0.4505937099*s
	bb := 0.0259040371*l + 0.7827717662*m - 0.8086757660*s
	c := math.Hypot(a, bb)
	h := math.Atan2(bb, a) * 180.0 / math.Pi
	if h < 0.0 {
		h += 360.0
	}
	return ll, c, h, nil
}

func cube(x float64) float64 {
	return (x * x) * x
}

// oklchToRGB converts OKLCH to a hex colour and reports whether it is in gamut.
// An infinite angle is a domain error, as math.cos raises it in Python.
func oklchToRGB(l, c, h float64) (string, bool, error) {
	angle := h * math.Pi / 180.0
	if math.IsInf(angle, 0) {
		return "", false, errors.New("math domain error")
	}
	a := c * math.Cos(angle)
	b := c * math.Sin(angle)
	lp := l + 0.3963377774*a + 0.2158037573*b
	mp := l - 0.1055613458*a - 0.0638541728*b
	sp := l - 0.0894841775*a - 1.2914855480*b
	l3, m3, s3 := cube(lp), cube(mp), cube(sp)
	r := 4.0767416621*l3 - 3.3077115913*m3 + 0.2309699292*s3
	g := -1.2684380046*l3 + 2.6097574011*m3 - 0.3413193965*s3
	bl := -0.0041960863*l3 - 0.7034186147*m3 + 1.7076147010*s3
	clamped := false
	for _, v := range []float64{r, g, bl} {
		if v < -0.001 || v > 1.001 {
			clamped = true
		}
	}
	return rgbToHex(linearToSRGB(r), linearToSRGB(g), linearToSRGB(bl)), !clamped, nil
}

// formatFloat renders a float the way color_check.format_float does: Python's
// shortest repr digits, laid out in the same positional or exponent form.
func formatFloat(x float64) string {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return "null"
	}
	if x == 0 {
		if math.Signbit(x) {
			return "-0.0"
		}
		return "0.0"
	}
	sign := ""
	if x < 0 {
		sign = "-"
	}
	mant, expText, _ := strings.Cut(strconv.FormatFloat(math.Abs(x), 'e', -1, 64), "e")
	exp, _ := strconv.Atoi(expText)
	whole, frac, _ := strings.Cut(mant, ".")
	digits := strings.TrimRight(whole+frac, "0")
	point := len(whole) + exp
	length := len(digits)
	var body string
	switch {
	case point-length >= 0 && point <= 16:
		body = digits + strings.Repeat("0", point-length) + ".0"
	case point > 0 && point <= 16:
		body = digits[:point] + "." + digits[point:]
	case point > -5 && point <= 0:
		body = "0." + strings.Repeat("0", -point) + digits
	default:
		body = digits[:1]
		if length > 1 {
			body += "." + digits[1:]
		}
		body += "e" + strconv.Itoa(point-1)
	}
	return sign + body
}

// pyStringRaw is json.dumps(s, ensure_ascii=False) for a string.
func pyStringRaw(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		default:
			if r < 0x20 {
				fmt.Fprintf(&b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// describeValue is color_check.describe for a decoded JSON value.
func describeValue(value any) string {
	switch v := value.(type) {
	case nil:
		return "null"
	case bool:
		if v {
			return "boolean `true`"
		}
		return "boolean `false`"
	case json.Number:
		text := string(v)
		if strings.ContainsAny(text, ".eE") {
			f, _ := strconv.ParseFloat(text, 64)
			return "floating point `" + formatFloat(f) + "`"
		}
		return "integer `" + text + "`"
	case string:
		return "string " + pyStringRaw(v)
	case []any:
		return "sequence"
	}
	return "map"
}

// dumpValue is color_check.dump: two-space indented JSON with unescaped text.
func dumpValue(value any, depth int) string {
	inner := strings.Repeat("  ", depth+1)
	outer := strings.Repeat("  ", depth)
	switch v := value.(type) {
	case nil:
		return "null"
	case bool:
		if v {
			return "true"
		}
		return "false"
	case float64:
		return formatFloat(v)
	case int:
		return strconv.Itoa(v)
	case string:
		return pyStringRaw(v)
	case repoctx.Object:
		if len(v) == 0 {
			return "{}"
		}
		parts := make([]string, len(v))
		for i, f := range v {
			parts[i] = inner + pyStringRaw(f.Key) + ": " + dumpValue(f.Value, depth+1)
		}
		return "{\n" + strings.Join(parts, ",\n") + "\n" + outer + "}"
	case []any:
		if len(v) == 0 {
			return "[]"
		}
		parts := make([]string, len(v))
		for i, item := range v {
			parts[i] = inner + dumpValue(item, depth+1)
		}
		return "[\n" + strings.Join(parts, ",\n") + "\n" + outer + "]"
	}
	return "null"
}

// auditPair is one entry of the audit JSON list.
type auditPair struct {
	name, fg, bg *string
	min          *float64
}

// parseAuditPairs is color_check.parse_pairs. Object keys are checked in sorted
// order; Python checks them in JSON text order, so only the choice of message
// among several bad fields in one object can differ.
func parseAuditPairs(raw string) ([]auditPair, error) {
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var data any
	if err := dec.Decode(&data); err != nil {
		return nil, colorCheckError{err.Error()}
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, colorCheckError{"Extra data"}
	}
	list, ok := data.([]any)
	if !ok {
		return nil, colorCheckError{"invalid type: " + describeValue(data) + ", expected a sequence"}
	}
	var pairs []auditPair
	for _, item := range list {
		obj, ok := item.(map[string]any)
		if !ok {
			return nil, colorCheckError{"invalid type: " + describeValue(item) + ", expected struct AuditPair"}
		}
		keys := make([]string, 0, len(obj))
		for k := range obj {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var pair auditPair
		for _, key := range keys {
			value := obj[key]
			if key == "name" || key == "fg" || key == "bg" {
				if value == nil {
					continue
				}
				s, isStr := value.(string)
				if !isStr {
					return nil, colorCheckError{"invalid type: " + describeValue(value) + ", expected a string"}
				}
				switch key {
				case "name":
					pair.name = &s
				case "fg":
					pair.fg = &s
				default:
					pair.bg = &s
				}
				continue
			}
			if key == "min" && value != nil {
				num, isNum := value.(json.Number)
				if !isNum {
					return nil, colorCheckError{"invalid type: " + describeValue(value) + ", expected f64"}
				}
				f, _ := strconv.ParseFloat(string(num), 64)
				pair.min = &f
			}
		}
		if pair.fg == nil {
			return nil, colorCheckError{"missing field `fg`"}
		}
		if pair.bg == nil {
			return nil, colorCheckError{"missing field `bg`"}
		}
		pairs = append(pairs, pair)
	}
	return pairs, nil
}

// auditPairs is color_check.audit_pairs: a report with one row per pair.
func auditPairs(pairs []auditPair) (repoctx.Object, bool, error) {
	rows := []any{}
	allPass := true
	for _, p := range pairs {
		ratio, err := contrastRatio(*p.fg, *p.bg)
		if err != nil {
			return nil, false, err
		}
		low := 4.5
		if p.min != nil {
			low = *p.min
		}
		name := *p.fg + "/" + *p.bg
		if p.name != nil {
			name = *p.name
		}
		pass := ratio >= low
		allPass = allPass && pass
		rows = append(rows, repoctx.Object{
			{Key: "name", Value: name},
			{Key: "fg", Value: *p.fg},
			{Key: "bg", Value: *p.bg},
			{Key: "ratio", Value: roundTo(ratio, 2)},
			{Key: "min", Value: low},
			{Key: "pass", Value: pass},
		})
	}
	return repoctx.Object{{Key: "rows", Value: rows}, {Key: "allPass", Value: allPass}}, allPass, nil
}

// checkContrast is color_check.check_contrast.
func checkContrast(fg, bg string) (repoctx.Object, error) {
	ratio, err := contrastRatio(fg, bg)
	if err != nil {
		return nil, err
	}
	return repoctx.Object{
		{Key: "fg", Value: fg},
		{Key: "bg", Value: bg},
		{Key: "ratio", Value: roundTo(ratio, 2)},
		{Key: "AA_normal", Value: ratio >= 4.5},
		{Key: "AA_large_or_ui", Value: ratio >= 3.0},
		{Key: "AAA_normal", Value: ratio >= 7.0},
	}, nil
}

// parseNumber is color_check.parse_number: Python float() on plain ASCII text.
func parseNumber(text string) (float64, error) {
	for i := 0; i < len(text); i++ {
		if text[i] >= 0x80 {
			return 0, errors.New("not a number")
		}
	}
	if text != strings.TrimSpace(text) || strings.ContainsAny(text, "_xX") {
		return 0, errors.New("not a number")
	}
	v, err := strconv.ParseFloat(text, 64)
	if err != nil {
		var numErr *strconv.NumError
		if errors.As(err, &numErr) && errors.Is(numErr.Err, strconv.ErrRange) {
			return v, nil
		}
		return 0, err
	}
	return v, nil
}

// RunBrandIdentity is bin/lg-brand-identity: contrast, oklch, oklch-to-hex and
// audit, printing the same JSON-like report as color_check.py.
func RunBrandIdentity(args []string, stdout, stderr io.Writer) int {
	failMsg := func(message string) int {
		fmt.Fprintf(stderr, "error: %s\n", message)
		return 2
	}
	if len(args) == 0 {
		fmt.Fprintln(stderr, brandUsage)
		return 2
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "contrast":
		if len(rest) < 2 {
			return failMsg("usage: contrast <fg> <bg>")
		}
		obj, err := checkContrast(rest[0], rest[1])
		if err != nil {
			return failMsg(err.Error())
		}
		fmt.Fprintln(stdout, dumpValue(obj, 0))
		return 0
	case "oklch":
		if len(rest) == 0 {
			return failMsg("usage: oklch <hex>")
		}
		l, c, h, err := srgbToOKLCH(rest[0])
		if err != nil {
			return failMsg(err.Error())
		}
		fmt.Fprintln(stdout, dumpValue(repoctx.Object{
			{Key: "hex", Value: rest[0]},
			{Key: "L", Value: roundTo(l, 4)},
			{Key: "C", Value: roundTo(c, 4)},
			{Key: "H", Value: roundTo(h, 2)},
		}, 0))
		return 0
	case "oklch-to-hex":
		if len(rest) < 3 {
			return failMsg("usage: oklch-to-hex <L> <C> <H>")
		}
		var nums [3]float64
		for i := 0; i < 3; i++ {
			v, err := parseNumber(rest[i])
			if err != nil {
				return failMsg("L, C, H must be numbers")
			}
			nums[i] = v
		}
		hexStr, inGamut, err := oklchToRGB(nums[0], nums[1], nums[2])
		if err != nil {
			fmt.Fprintf(stderr, "ValueError: %s\n", err.Error())
			return 1
		}
		fmt.Fprintln(stdout, dumpValue(repoctx.Object{
			{Key: "L", Value: nums[0]},
			{Key: "C", Value: nums[1]},
			{Key: "H", Value: nums[2]},
			{Key: "hex", Value: hexStr},
			{Key: "inGamut", Value: inGamut},
		}, 0))
		return 0
	case "audit":
		if len(rest) == 0 {
			return failMsg("usage: audit '<json>'")
		}
		pairs, err := parseAuditPairs(rest[0])
		if err != nil {
			return failMsg(err.Error())
		}
		report, allPass, err := auditPairs(pairs)
		if err != nil {
			return failMsg(err.Error())
		}
		fmt.Fprintln(stdout, dumpValue(report, 0))
		if allPass {
			return 0
		}
		return 1
	}
	fmt.Fprintln(stderr, brandUsage)
	return 2
}
