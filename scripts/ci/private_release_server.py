import http.server
import json
import os
import sys
import threading

ROOT, TOKEN = sys.argv[1], sys.argv[2]
FILES = os.path.join(ROOT, "files")
LEAK = os.path.join(ROOT, "leaked")
IDS = {}


class Storage(http.server.BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_GET(self):
        if self.headers.get("Authorization"):
            with open(LEAK, "w", encoding="ascii") as handle:
                handle.write("the token reached the storage host\n")
            self.send_error(400)
            return
        path = os.path.join(FILES, *self.path.strip("/").split("/"))
        if not os.path.isfile(path):
            self.send_error(404)
            return
        with open(path, "rb") as handle:
            data = handle.read()
        self.send_response(200)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)


class Api(http.server.BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_GET(self):
        here = "http://127.0.0.1:%d" % self.server.server_address[1]
        if self.headers.get("Authorization") != "Bearer " + TOKEN:
            self.send_error(401)
            return
        parts = self.path.strip("/").split("/")
        if parts[0] == "assets" and len(parts) == 2 and parts[1].isdigit() and int(parts[1]) in IDS:
            if self.headers.get("Accept") != "application/octet-stream":
                self.send_error(406)
                return
            self.send_response(302)
            self.send_header("Location", "http://127.0.0.1:%d/%s" % (STORAGE.server_address[1], IDS[int(parts[1])]))
            self.send_header("Content-Length", "0")
            self.end_headers()
            return
        tag = "latest" if parts == ["latest"] else parts[1] if len(parts) == 2 and parts[0] == "tags" else ""
        folder = os.path.join(FILES, tag)
        if not tag or not os.path.isdir(folder):
            self.send_error(404)
            return
        assets = []
        for name in sorted(os.listdir(folder)):
            number = 1000 + len(IDS)
            IDS[number] = tag + "/" + name
            assets.append({"url": "%s/assets/%d" % (here, number), "id": number, "name": name, "uploader": {"url": "https://api.github.com/users/someone"}})
        body = json.dumps({"url": here + "/1", "tag_name": tag, "assets": assets}, indent=2 if os.environ.get("PRETTY") else None).encode()
        self.send_response(200)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


STORAGE = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Storage)
threading.Thread(target=STORAGE.serve_forever, daemon=True).start()
API = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Api)
with open(os.path.join(ROOT, "port"), "w", encoding="ascii") as handle:
    handle.write(str(API.server_address[1]))
API.serve_forever()
