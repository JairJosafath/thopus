"""HTTP, validation and storage, shared by server.py (the reference) and naive.py. No domain rules."""
import json
import os
import re
import threading
import uuid
from datetime import datetime
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlsplit

ID = re.compile(r"[A-Za-z0-9._-]{1,64}\Z")
VERSION = re.compile(r"\d+(\.\d+)*(-\d+)?\Z")
LEVELS = ("low", "medium", "high")


class Invalid(Exception):
    """The body is refused: 422."""


class NotFound(Exception):
    """404."""


def check(condition, message):
    if not condition:
        raise Invalid(message)


def get(body, field, kind, null=False):
    check(isinstance(body, dict), "expected an object")
    check(field in body, f"{field} is missing")
    value = body[field]
    if value is None and null:
        return None
    if kind is float:
        ok = isinstance(value, (int, float)) and not isinstance(value, bool)
    else:
        ok = isinstance(value, kind)
    check(ok, f"{field} has the wrong type")
    if kind is str:
        check(value, f"{field} is empty")
    return value


def version(body, field, null=False):
    value = get(body, field, str, null)
    check(value is None or VERSION.match(value), f"{field} is not a version")
    return value


def version_key(value):
    release, _, revision = value.partition("-")
    parts = [int(n) for n in release.split(".")]
    while len(parts) > 1 and parts[-1] == 0:
        parts.pop()
    return parts, int(revision or 0)


class Service:
    """The endpoints. Subclasses decide threats() and target_version()."""

    def __init__(self, data_dir):
        os.makedirs(data_dir, exist_ok=True)
        self.path = os.path.join(data_dir, "data.json")
        self.lock = threading.Lock()
        self.data = {"assets": {}, "networks": {}, "vulns": {}, "scans": []}
        if os.path.exists(self.path):
            with open(self.path, encoding="utf-8") as file:
                self.data = json.load(file)

    def save(self):
        with open(self.path + ".new", "w", encoding="utf-8") as file:
            json.dump(self.data, file)
        os.replace(self.path + ".new", self.path)

    def threats(self):
        """Every threat, open ones first and ranked."""
        raise NotImplementedError

    def target_version(self, ecosystem, package, current, vuln_ids):
        raise NotImplementedError

    def handle(self, method, path, query, body):
        parts = [p for p in path.split("/") if p]
        match (method, *parts):
            case ("GET", "healthz"):
                return 200, {"ok": True}
            case ("GET", "assets"):
                return 200, {"items": list(self.data["assets"].values())}
            case ("PUT", "assets", asset_id):
                return 200, self.put_asset(asset_id, body)
            case ("GET", "assets", asset_id):
                return 200, self.find("assets", asset_id)
            case ("PUT", "assets", asset_id, "network"):
                self.find("assets", asset_id)
                inbound = get(body, "inbound", list)
                for source in inbound:
                    check(isinstance(source, str), "inbound holds strings")
                    check(source == "internet" or source in self.data["assets"],
                          f"unknown asset {source}")
                self.data["networks"][asset_id] = {"inbound": inbound}
                self.save()
                return 200, self.data["networks"][asset_id]
            case ("GET", "assets", asset_id, "network"):
                self.find("assets", asset_id)
                return 200, self.find("networks", asset_id)
            case ("GET", "assets", asset_id, "plan"):
                self.find("assets", asset_id)
                return 200, {"items": self.plan(asset_id)}
            case ("PUT", "vulnerabilities", vuln_id):
                return 200, self.put_vuln(vuln_id, body)
            case ("GET", "vulnerabilities", vuln_id):
                return 200, self.find("vulns", vuln_id)
            case ("POST", "scans"):
                return 201, self.post_scan(body)
            case ("GET", "scans", scan_id):
                for scan in self.data["scans"]:
                    if scan["id"] == scan_id:
                        return 200, scan
            case ("GET", "threats"):
                items = self.threats()
                for field in ("assetId", "status"):
                    if field in query:
                        items = [t for t in items if t[field] == query[field][0]]
                return 200, {"items": items}
            case ("GET", "threats", threat_id):
                for threat in self.threats():
                    if threat["id"] == threat_id:
                        return 200, threat
        raise NotFound(path)

    def find(self, kind, key):
        if key not in self.data[kind]:
            raise NotFound(f"no {kind} {key}")
        return self.data[kind][key]

    def put_asset(self, asset_id, body):
        check(ID.match(asset_id), "bad id")
        needs = get(body, "needs", dict)
        asset = {"id": asset_id, "name": get(body, "name", str),
                 "environment": get(body, "environment", str), "needs": {}}
        check(asset["environment"] in ("production", "staging", "development"), "bad environment")
        for need in ("confidentiality", "integrity", "availability"):
            asset["needs"][need] = get(needs, need, str)
            check(asset["needs"][need] in LEVELS, f"bad {need}")
        self.data["assets"][asset_id] = asset
        self.save()
        return asset

    def put_vuln(self, vuln_id, body):
        check(ID.match(vuln_id), "bad id")
        vuln = {"id": vuln_id, "title": get(body, "title", str),
                "cvssScore": get(body, "cvssScore", float, null=True),
                "cvssVector": get(body, "cvssVector", str, null=True),
                "epss": get(body, "epss", float, null=True),
                "exploited": get(body, "exploited", bool), "affected": []}
        check(vuln["cvssScore"] is None or 0 <= vuln["cvssScore"] <= 10, "bad cvssScore")
        check(vuln["epss"] is None or 0 <= vuln["epss"] <= 1, "bad epss")
        for entry in get(body, "affected", list):
            vuln["affected"].append({
                "ecosystem": get(entry, "ecosystem", str), "package": get(entry, "package", str),
                "introduced": version(entry, "introduced"),
                "fixed": version(entry, "fixed", null=True)})
        self.data["vulns"][vuln_id] = vuln
        self.save()
        return vuln

    def post_scan(self, body):
        scan = {"id": uuid.uuid4().hex, "scanner": get(body, "scanner", str),
                "assetId": get(body, "assetId", str), "scannedAt": get(body, "scannedAt", str),
                "authenticated": get(body, "authenticated", bool), "findings": []}
        check(scan["assetId"] in self.data["assets"], "unknown asset")
        try:
            datetime.fromisoformat(scan["scannedAt"].replace("Z", "+00:00"))
        except ValueError:
            raise Invalid("bad scannedAt") from None
        for entry in get(body, "findings", list):
            finding = {f: get(entry, f, str) for f in ("vulnId", "ecosystem", "package")}
            finding["version"] = version(entry, "version")
            check(finding["vulnId"] in self.data["vulns"], "unknown vulnerability")
            scan["findings"].append(finding)
        self.data["scans"].append(scan)
        self.save()
        return scan

    def plan(self, asset_id):
        steps = {}
        for threat in self.threats():
            if threat["assetId"] == asset_id and threat["status"] == "open":
                step = steps.setdefault((threat["ecosystem"], threat["package"]), {
                    "ecosystem": threat["ecosystem"], "package": threat["package"],
                    "currentVersion": threat["version"], "vulnIds": []})
                step["vulnIds"].append(threat["vulnId"])
        for (ecosystem, package), step in steps.items():
            step["targetVersion"] = self.target_version(ecosystem, package,
                                                        step["currentVersion"], step["vulnIds"])
        return list(steps.values())


def run(service_class):
    service = service_class(os.environ["DATA_DIR"])

    class Handler(BaseHTTPRequestHandler):
        protocol_version = "HTTP/1.1"

        def answer(self):
            raw = self.rfile.read(int(self.headers.get("Content-Length") or 0))
            url = urlsplit(self.path)
            try:
                try:
                    body = json.loads(raw) if raw else None
                except ValueError:
                    raise Invalid("not JSON") from None
                with service.lock:
                    status, result = service.handle(self.command, url.path, parse_qs(url.query),
                                                    body)
                    payload = json.dumps(result).encode()
            except Invalid as error:
                status, payload = 422, json.dumps({"error": str(error)}).encode()
            except NotFound as error:
                status, payload = 404, json.dumps({"error": str(error)}).encode()
            self.send_response(status)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(payload)))
            self.end_headers()
            self.wfile.write(payload)

        do_GET = do_PUT = do_POST = answer

        def log_message(self, *args):
            pass

    ThreadingHTTPServer(("127.0.0.1", int(os.environ["PORT"])), Handler).serve_forever()
