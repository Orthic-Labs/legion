#!/usr/bin/env python3
import json
import math
import sys

HEXDIGITS = frozenset("0123456789abcdefABCDEF")
USAGE = "usage: contrast <fg> <bg> | oklch <hex> | oklch-to-hex <L> <C> <H> | audit '<json>'"
INF = float("inf")


class ColorCheckError(Exception):
    pass


def _cbrt_fallback(x):
    if x == 0 or x != x or x in (INF, -INF):
        return x
    r = math.copysign(math.pow(abs(x), 1.0 / 3.0), x)
    return r - (r * r * r - x) / (3.0 * r * r)


cbrt = getattr(math, "cbrt", _cbrt_fallback)


def rust_round(x):
    if x != x or x in (INF, -INF):
        return x
    if x < 0:
        return -rust_round(-x)
    f = math.floor(x)
    return float(f + 1) if x - f >= 0.5 else float(f)


def round_to(n, d):
    f = float(10 ** d)
    return rust_round(n * f) / f


def hex_to_rgb(hex_str):
    h = hex_str.strip().lstrip("#")
    s = "".join(c + c for c in h) if len(h) == 3 else h
    if len(s) != 6 or not all(c in HEXDIGITS for c in s):
        raise ColorCheckError("bad hex: " + hex_str)
    return (float(int(s[0:2], 16)), float(int(s[2:4], 16)), float(int(s[4:6], 16)))


def channel_byte(n):
    if n != n:
        return 0
    return int(rust_round(min(max(n, 0.0), 255.0)))


def rgb_to_hex(r, g, b):
    return "#%02x%02x%02x" % (channel_byte(r), channel_byte(g), channel_byte(b))


def srgb_to_linear(c):
    x = c / 255.0
    if x <= 0.04045:
        return x / 12.92
    return math.pow((x + 0.055) / 1.055, 2.4)


def linear_to_srgb(x):
    if x <= 0.0031308:
        c = x * 12.92
    else:
        c = 1.055 * math.pow(x, 1.0 / 2.4) - 0.055
    return c * 255.0


def rel_luminance(rgb):
    r, g, b = (srgb_to_linear(v) for v in rgb)
    return 0.2126 * r + 0.7152 * g + 0.0722 * b


def contrast_ratio(fg_hex, bg_hex):
    l1 = rel_luminance(hex_to_rgb(fg_hex))
    l2 = rel_luminance(hex_to_rgb(bg_hex))
    hi, lo = (l1, l2) if l1 >= l2 else (l2, l1)
    return (hi + 0.05) / (lo + 0.05)


def srgb_to_oklch(hex_str):
    r, g, b = (srgb_to_linear(v) for v in hex_to_rgb(hex_str))
    l = cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b)
    m = cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b)
    s = cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b)
    ll = 0.2104542553 * l + 0.7936177850 * m - 0.0040720468 * s
    a = 1.9779984951 * l - 2.4285922050 * m + 0.4505937099 * s
    bb = 0.0259040371 * l + 0.7827717662 * m - 0.8086757660 * s
    c = math.hypot(a, bb)
    h = math.atan2(bb, a) * 180.0 / math.pi
    if h < 0.0:
        h += 360.0
    return ll, c, h


def cube(x):
    return (x * x) * x


def oklch_to_rgb(l, c, h):
    a = c * math.cos(h * math.pi / 180.0)
    b = c * math.sin(h * math.pi / 180.0)
    l_ = l + 0.3963377774 * a + 0.2158037573 * b
    m_ = l - 0.1055613458 * a - 0.0638541728 * b
    s_ = l - 0.0894841775 * a - 1.2914855480 * b
    l3, m3, s3 = cube(l_), cube(m_), cube(s_)
    r = 4.0767416621 * l3 - 3.3077115913 * m3 + 0.2309699292 * s3
    g = -1.2684380046 * l3 + 2.6097574011 * m3 - 0.3413193965 * s3
    bl = -0.0041960863 * l3 - 0.7034186147 * m3 + 1.7076147010 * s3
    clamped = any(v < -0.001 or v > 1.001 for v in (r, g, bl))
    hex_str = rgb_to_hex(linear_to_srgb(r), linear_to_srgb(g), linear_to_srgb(bl))
    return hex_str, not clamped


def check_contrast(fg, bg):
    ratio = contrast_ratio(fg, bg)
    return {
        "fg": fg,
        "bg": bg,
        "ratio": round_to(ratio, 2),
        "AA_normal": ratio >= 4.5,
        "AA_large_or_ui": ratio >= 3.0,
        "AAA_normal": ratio >= 7.0,
    }


def describe(value):
    if value is None:
        return "null"
    if isinstance(value, bool):
        return "boolean `%s`" % ("true" if value else "false")
    if isinstance(value, int):
        return "integer `%d`" % value
    if isinstance(value, float):
        return "floating point `%s`" % format_float(value)
    if isinstance(value, str):
        return "string " + json.dumps(value, ensure_ascii=False)
    if isinstance(value, list):
        return "sequence"
    return "map"


def audit_pairs(pairs):
    rows = []
    for p in pairs:
        ratio = contrast_ratio(p["fg"], p["bg"])
        low = 4.5 if p["min"] is None else p["min"]
        name = p["name"] if p["name"] is not None else "%s/%s" % (p["fg"], p["bg"])
        rows.append(
            {
                "name": name,
                "fg": p["fg"],
                "bg": p["bg"],
                "ratio": round_to(ratio, 2),
                "min": low,
                "pass": ratio >= low,
            }
        )
    return {"rows": rows, "allPass": all(r["pass"] for r in rows)}


def parse_pairs(raw):
    def reject(token):
        raise ValueError("expected value")

    try:
        data = json.loads(raw, parse_constant=reject)
    except ValueError as e:
        raise ColorCheckError(str(e))
    if not isinstance(data, list):
        raise ColorCheckError("invalid type: %s, expected a sequence" % describe(data))
    pairs = []
    for item in data:
        if not isinstance(item, dict):
            raise ColorCheckError("invalid type: %s, expected struct AuditPair" % describe(item))
        pair = {"name": None, "fg": None, "bg": None, "min": None}
        for key, value in item.items():
            if key in ("name", "fg", "bg") and value is not None and not isinstance(value, str):
                raise ColorCheckError("invalid type: %s, expected a string" % describe(value))
            if key == "min" and value is not None and (isinstance(value, bool) or not isinstance(value, (int, float))):
                raise ColorCheckError("invalid type: %s, expected f64" % describe(value))
            if key in pair:
                pair[key] = float(value) if key == "min" and value is not None else value
        for key in ("fg", "bg"):
            if pair[key] is None:
                raise ColorCheckError("missing field `%s`" % key)
        pairs.append(pair)
    return pairs


def format_float(x):
    if x != x or x in (INF, -INF):
        return "null"
    if x == 0:
        return "-0.0" if math.copysign(1.0, x) < 0 else "0.0"
    sign = "-" if x < 0 else ""
    text = repr(abs(x))
    mant, _, exp = text.partition("e")
    whole, _, frac = mant.partition(".")
    digits = whole + frac
    point = len(whole) + (int(exp) if exp else 0)
    lead = len(digits) - len(digits.lstrip("0"))
    digits = digits[lead:].rstrip("0")
    point -= lead
    length = len(digits)
    if 0 <= point - length and point <= 16:
        body = digits + "0" * (point - length) + ".0"
    elif 0 < point <= 16:
        body = digits[:point] + "." + digits[point:]
    elif -5 < point <= 0:
        body = "0." + "0" * (-point) + digits
    else:
        body = digits[0] + ("." + digits[1:] if length > 1 else "") + "e" + str(point - 1)
    return sign + body


def dump(value, depth=0):
    if isinstance(value, bool):
        return "true" if value else "false"
    if value is None:
        return "null"
    if isinstance(value, float):
        return format_float(value)
    if isinstance(value, str):
        return json.dumps(value, ensure_ascii=False)
    inner = "  " * (depth + 1)
    outer = "  " * depth
    if isinstance(value, dict):
        if not value:
            return "{}"
        body = ",\n".join(
            inner + json.dumps(k, ensure_ascii=False) + ": " + dump(v, depth + 1)
            for k, v in value.items()
        )
        return "{\n" + body + "\n" + outer + "}"
    if not value:
        return "[]"
    body = ",\n".join(inner + dump(v, depth + 1) for v in value)
    return "[\n" + body + "\n" + outer + "]"


def parse_number(text):
    if not text.isascii() or text != text.strip() or "_" in text:
        raise ValueError(text)
    return float(text)


def emit(value):
    sys.stdout.write(dump(value) + "\n")


def fail(message):
    sys.stderr.write("error: " + message + "\n")
    return 2


def run(argv):
    cmd = argv[0] if argv else ""
    rest = argv[1:]
    try:
        if cmd == "contrast":
            if len(rest) < 2:
                return fail("usage: contrast <fg> <bg>")
            emit(check_contrast(rest[0], rest[1]))
            return 0
        if cmd == "oklch":
            if not rest:
                return fail("usage: oklch <hex>")
            ll, c, h = srgb_to_oklch(rest[0])
            emit({"hex": rest[0], "L": round_to(ll, 4), "C": round_to(c, 4), "H": round_to(h, 2)})
            return 0
        if cmd == "oklch-to-hex":
            if len(rest) < 3:
                return fail("usage: oklch-to-hex <L> <C> <H>")
            try:
                l, c, h = (parse_number(t) for t in rest[:3])
            except ValueError:
                return fail("L, C, H must be numbers")
            hex_str, in_gamut = oklch_to_rgb(l, c, h)
            emit({"L": l, "C": c, "H": h, "hex": hex_str, "inGamut": in_gamut})
            return 0
        if cmd == "audit":
            if not rest:
                return fail("usage: audit '<json>'")
            report = audit_pairs(parse_pairs(rest[0]))
            emit(report)
            return 0 if report["allPass"] else 1
    except ColorCheckError as e:
        return fail(str(e))
    sys.stderr.write(USAGE + "\n")
    return 2


def main():
    for stream in (sys.stdout, sys.stderr):
        try:
            stream.reconfigure(encoding="utf-8")
        except (AttributeError, ValueError):
            pass
    return run(sys.argv[1:])


if __name__ == "__main__":
    sys.exit(main())
