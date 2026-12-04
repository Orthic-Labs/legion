import http.client as _http
import ipaddress as _ip
import json as _json
import math as _math
import os as _os
import re as _re
import socket as _socket
import ssl as _ssl
import subprocess as _subprocess
import sys as _sys
import time as _time

_DEFAULT_HOST = "api.scaledown.xyz"
_PATH = "/classify"
_CALL_CAP_S = 3.0
_KEYCHAIN_CAP_S = 0.8
_MAX_RESPONSE = 64 * 1024
_MAX_LABELS = 16
_MAX_TEXT = 200000
_HOST_RE = _re.compile(r"^(?=.{1,253}$)([A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)(\.[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)+$")
_KEY_NAMES = ("SCALEDOWN_API_KEY", "CLAUDE_PLUGIN_OPTION_SCALEDOWN_API_KEY")


class _Refused(Exception):
    pass


def _off():
    raw = _os.environ.get("LEGION_HOOK_OFF", "")
    return "classify" in [part.strip() for part in raw.split(",")]


def _home():
    return _os.environ.get("HOME") or _os.environ.get("USERPROFILE") or _os.path.expanduser("~")


def _clean(raw):
    value = (raw or "").strip()
    return value or None


def _keychain_key():
    if _sys.platform != "darwin":
        return None
    try:
        done = _subprocess.run(
            ["/usr/bin/security", "find-generic-password", "-s", "legion-scaledown", "-w"],
            stdin=_subprocess.DEVNULL,
            stdout=_subprocess.PIPE,
            stderr=_subprocess.DEVNULL,
            timeout=_KEYCHAIN_CAP_S,
        )
    except (OSError, _subprocess.SubprocessError):
        return None
    if done.returncode != 0:
        return None
    return _clean(done.stdout.decode("utf-8", "replace"))


def _file_key():
    path = _os.path.join(_home(), ".legion", "scaledown-api-key")
    try:
        with open(path, encoding="utf-8") as handle:
            return _clean(handle.read(4096))
    except OSError:
        return None


def _api_key():
    for name in _KEY_NAMES:
        found = _clean(_os.environ.get(name))
        if found:
            return found
    return _keychain_key() or _file_key()


def _host(override):
    value = _clean(override) or _clean(_os.environ.get("LEGION_SCALEDOWN_HOST")) or _DEFAULT_HOST
    value = value.lower()
    if not _HOST_RE.match(value):
        raise _Refused("scaledown host is not a plain host name")
    if _re.match(r"^[0-9.]+$", value):
        raise _Refused("scaledown host is not a plain host name")
    return value


def _public_address(host, deadline):
    if _time.monotonic() >= deadline:
        raise _Refused("classify timed out")
    try:
        found = _socket.getaddrinfo(host, 443, type=_socket.SOCK_STREAM)
    except OSError:
        raise _Refused("classify request failed")
    for item in found:
        address = item[4][0]
        try:
            ok = _ip.ip_address(address.split("%", 1)[0]).is_global
        except ValueError:
            ok = False
        if ok:
            return address
    raise _Refused("host has no public address")


class _Pinned(_http.HTTPSConnection):
    def __init__(self, host, address, timeout, context):
        super().__init__(host, 443, timeout=timeout, context=context)
        self._address = address

    def connect(self):
        sock = _socket.create_connection((self._address, 443), timeout=self.timeout)
        self.sock = self._context.wrap_socket(sock, server_hostname=self.host)


def _send(host, key, body, timeout):
    deadline = _time.monotonic() + timeout
    address = _public_address(host, deadline)
    left = deadline - _time.monotonic()
    if left <= 0:
        raise _Refused("classify timed out")
    context = _ssl.create_default_context()
    conn = _Pinned(host, address, left, context)
    try:
        payload = _json.dumps(body).encode("utf-8")
        conn.request("POST", _PATH, body=payload, headers={
            "Content-Type": "application/json",
            "Accept": "application/json",
            "User-Agent": "legion/1.0",
            "x-api-key": key,
        })
        left = deadline - _time.monotonic()
        if left <= 0:
            raise _Refused("classify timed out")
        if conn.sock is not None:
            conn.sock.settimeout(left)
        response = conn.getresponse()
        if response.status != 200:
            raise _Refused("classify request failed")
        data = response.read(_MAX_RESPONSE + 1)
    except _Refused:
        raise
    except (OSError, _http.HTTPException):
        raise _Refused("classify request failed")
    finally:
        conn.close()
    if len(data) > _MAX_RESPONSE:
        raise _Refused("unreadable response")
    try:
        return _json.loads(data.decode("utf-8", "replace"))
    except ValueError:
        raise _Refused("unreadable response")


def _scores(value):
    if not isinstance(value, dict):
        return None
    found = value.get("scores")
    if found is None:
        results = value.get("results")
        if isinstance(results, list) and results and isinstance(results[0], dict):
            found = results[0].get("scores")
    if not isinstance(found, dict):
        return None
    out = {}
    for name, score in found.items():
        if isinstance(score, bool) or not isinstance(score, (int, float)):
            continue
        if not _math.isfinite(score) or score < -1e-6 or score > 1 + 1e-6:
            continue
        out[str(name)] = float(score)
    return out or None


def _pairs(labels):
    if not isinstance(labels, (list, tuple)) or not labels or len(labels) > _MAX_LABELS:
        raise _Refused("label count out of range")
    pairs = []
    for item in labels:
        if isinstance(item, str):
            name, rubric = item, item
        elif isinstance(item, dict):
            name, rubric = item.get("name"), item.get("rubric") or item.get("name")
        elif isinstance(item, (list, tuple)) and len(item) == 2:
            name, rubric = item
        else:
            raise _Refused("label is not a string")
        if not isinstance(name, str) or not name.strip() or not isinstance(rubric, str) or not rubric.strip():
            raise _Refused("label is not a string")
        pairs.append((name, rubric))
    if len(set(name for name, _ in pairs)) != len(pairs):
        raise _Refused("label names repeat")
    return pairs


def classify(labels, text, *, host=None, timeout=None):
    if _off():
        raise _Refused("classify is switched off")
    pairs = _pairs(labels)
    if not isinstance(text, str):
        raise _Refused("text is not a string")
    cap = float(timeout) if isinstance(timeout, (int, float)) and not isinstance(timeout, bool) and timeout > 0 else _CALL_CAP_S
    started = _time.monotonic()
    where = _host(host)
    key = _api_key()
    if not key:
        raise _Refused("no api key")
    left = cap - (_time.monotonic() - started)
    if left <= 0:
        raise _Refused("classify timed out")
    body = {
        "text": text[:_MAX_TEXT],
        "labels": [{"name": name, "rubric": rubric} for name, rubric in pairs],
        "multi_label": True,
        "reasoning": False,
    }
    scores = _scores(_send(where, key, body, left))
    if scores is None:
        raise _Refused("response had no scores")
    out = []
    for name, _ in pairs:
        if name not in scores:
            raise _Refused("response missed a label")
        out.append((name, scores[name]))
    return out
