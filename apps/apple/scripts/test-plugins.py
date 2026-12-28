#!/usr/bin/env python3
"""Run an external plugin scenario against two in-memory HTTP fixtures."""

import argparse
import collections
import http.server
import json
import os
from pathlib import Path
import secrets
import subprocess
import sys
import threading
import urllib.parse


class Fixture(http.server.BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass  # Never log request URLs or headers.

    def do_GET(self):
        path = urllib.parse.urlsplit(self.path).path
        route = self.server.routes.get(self.command + " " + path)
        if not route:
            self.send_error(404)
            return
        body = self.rfile.read(int(self.headers.get("Content-Length", 0)))
        fields = urllib.parse.parse_qs(body.decode())
        if any(fields.get(k) != [v] for k, v in route.get("form", {}).items()) or any(
            self.headers.get(k) != v for k, v in route.get("headers", {}).items()
        ):
            self.send_error(400)
            return
        if "event" in route:
            self.server.events[route["event"]] += 1
        if "data" in route:
            content, mime = route["data"], "application/epub+zip"
        else:
            content, mime = json.dumps(route["json"]).encode(), "application/json"
        self.send_response(route.get("status", 200))
        self.send_header("Content-Type", mime)
        self.send_header("Content-Length", str(len(content)))
        self.end_headers()
        self.wfile.write(content)

    do_POST = do_GET


def start_fixture(routes, events):
    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Fixture)
    server.routes = routes
    server.events = events
    threading.Thread(target=server.serve_forever, daemon=True).start()
    return server


def address(server):
    return "127.0.0.1:" + str(server.server_port)


def run(args, scenario):
    work = Path(__file__).resolve().parent.parent
    os.chdir(work)
    env = dict(os.environ)
    for name in ["DEVELOPER_DIR", "SDKROOT"]:
        if not env.get(name):
            raise SystemExit("Select the Xcode toolchain and macOS SDK before testing.")
    subprocess.run(["go", "build", "-mod=readonly", "-o", ".build/plugin-host", "./Tests/PluginHost"],
                   env=dict(env, CGO_ENABLED="0"), check=True)
    payload = dict(scenario["edition"], action="edition")
    epub = subprocess.check_output([".build/noctua-tools"], input=json.dumps(payload).encode())
    events = collections.Counter()
    cdn = start_fixture({"GET /file": {"data": epub, "event": "cdn",
                                      "headers": {"Authorization": None, "Cookie": None}}}, events)
    provider = start_fixture({}, events)
    host = None
    try:
        spec = json.loads(json.dumps(scenario)
                          .replace("{provider}", "http://" + address(provider))
                          .replace("{file}", "http://" + address(cdn) + "/file"))
        provider.routes = spec["routes"]
        token = secrets.token_hex(32)
        host = subprocess.Popen([".build/plugin-host"], stdout=subprocess.PIPE,
                                env={"NOCTUA_TOKEN": token,
                                     "NOCTUA_TEST_ORIGINS": address(provider) + "," + address(cdn)})
        server = host.stdout.readline().decode().strip()
        if not server.startswith("http://127.0.0.1:"):
            raise SystemExit("The test server did not start on loopback.")
        env.update(NOCTUA_TEST_SERVER=server, NOCTUA_TEST_TOKEN=token,
                   NOCTUA_TEST_REGISTRY=str(args.registry), NOCTUA_TEST_QUERY=spec["query"])
        if args.app:
            env["NOCTUA_REVIEW_STEPS"] = json.dumps(spec["steps"])
            cmd = [str(args.app / "Contents/MacOS/Noctua"), "--capture-dir", str(args.capture_dir)]
            expected = spec.get("reviewEvents", {})
        else:
            env["NOCTUA_TEST_METHOD"] = spec["method"]
            env["NOCTUA_TEST_ARGS"] = json.dumps(spec["args"])
            if spec.get("phrase"):
                env["NOCTUA_TEST_PHRASE"] = spec["phrase"]
            cmd = ["swift", "test"]
            expected = spec.get("testEvents", {})
        subprocess.run(cmd, env=env, check=True, timeout=180)
        print("Fixture events", dict(events))
        if not events["cdn"] or any(events[k] != v for k, v in expected.items()):
            raise SystemExit("Unexpected fixture event count")
    finally:
        if host is not None:
            host.terminate()
            host.wait(timeout=10)
        for server in (provider, cdn):
            server.shutdown()
            server.server_close()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--registry", type=Path, required=True)
    parser.add_argument("--app", type=Path)
    parser.add_argument("--capture-dir", type=Path)
    options = parser.parse_args()
    if bool(options.app) != bool(options.capture_dir):
        parser.error("Supply both --app and --capture-dir for a window review.")
    for key, value in vars(options).items():
        if value is not None:
            setattr(options, key, value.resolve())
    run(options, json.load(sys.stdin))
