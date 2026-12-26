"""Shared by both test files. Needs BASE_URL, e.g. http://127.0.0.1:18080"""
import json
import os
import re
import unittest
import urllib.error
import urllib.request
import uuid

BASE_URL = os.environ.get("BASE_URL", "http://127.0.0.1:8080").rstrip("/")

# name: (CVSS 3.1 base score, base vector). Every score is the one its vector gives.
CVSS = {
    "remote_critical": (9.8, "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H"),
    "remote_8_8": (8.8, "CVSS:3.1/AV:N/AC:L/PR:L/UI:N/S:U/C:H/I:H/A:H"),
    "local_8_8": (8.8, "CVSS:3.1/AV:L/AC:L/PR:L/UI:N/S:C/C:H/I:H/A:H"),
    "leak_7_5": (7.5, "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:N/A:N"),
    "outage_7_5": (7.5, "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:N/I:N/A:H"),
    "remote_5_4": (5.4, "CVSS:3.1/AV:N/AC:L/PR:L/UI:N/S:U/C:L/I:L/A:N"),
    "minor_1_8": (1.8, "CVSS:3.1/AV:L/AC:H/PR:H/UI:R/S:U/C:L/I:N/A:N"),
    "unscored": (None, None),
}

# Which of a pair is handed in first, and whose name sorts first: all four combinations, so that no
# tie-break on names or on the order of arrival can put the right one on top by luck.
ORDERS = [(True, True), (True, False), (False, True), (False, False)]


def call(method, path, body=None):
    data = None if body is None else json.dumps(body).encode()
    request = urllib.request.Request(BASE_URL + path, data=data, method=method,
                                     headers={"Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(request, timeout=20) as response:
            status, raw = response.status, response.read()
    except urllib.error.HTTPError as error:
        status, raw = error.code, error.read()
    try:
        return status, json.loads(raw)
    except ValueError:
        return status, None


def version_key(version):
    return [int(n) for n in re.split(r"[.-]", version)]


class ApiTest(unittest.TestCase):
    def setUp(self):
        self.tag = uuid.uuid4().hex[:10]

    def ok(self, method, path, body=None, expect=200):
        status, answer = call(method, path, body)
        self.assertEqual(status, expect, f"{method} {path} answered {status}: {answer}")
        return answer

    def asset(self, name, inbound=None, confidentiality="medium", integrity="medium",
              availability="medium"):
        """Makes an asset; `inbound=None` sends no network record at all."""
        asset_id = f"{name}-{self.tag}"
        self.ok("PUT", f"/assets/{asset_id}", {
            "name": name, "environment": "production",
            "needs": {"confidentiality": confidentiality, "integrity": integrity,
                      "availability": availability}})
        if inbound is not None:
            self.ok("PUT", f"/assets/{asset_id}/network", {"inbound": inbound})
        return asset_id

    def vuln(self, name, cvss="remote_critical", epss=None, exploited=False, affected=None):
        """Makes a vulnerability; by default in a package of its own, fixed in 2.0.0."""
        vuln_id = f"{name}-{self.tag}"
        score, vector = CVSS[cvss]
        if affected is None:
            affected = [("npm", f"pkg-{vuln_id}", "1.0.0", "2.0.0")]
        self.ok("PUT", f"/vulnerabilities/{vuln_id}", {
            "title": name, "cvssScore": score, "cvssVector": vector, "epss": epss,
            "exploited": exploited,
            "affected": [dict(zip(("ecosystem", "package", "introduced", "fixed"), a))
                         for a in affected]})
        return vuln_id

    @staticmethod
    def finding(vuln_id, ecosystem="npm", package=None, version="1.5.0"):
        return {"vulnId": vuln_id, "ecosystem": ecosystem,
                "package": package or f"pkg-{vuln_id}", "version": version}

    def scan(self, asset_id, findings, at="2026-03-01T10:00:00Z", scanner="scanner-a",
             authenticated=True):
        return self.ok("POST", "/scans", {
            "scanner": scanner, "assetId": asset_id, "scannedAt": at,
            "authenticated": authenticated, "findings": findings}, expect=201)

    def open_threats(self, asset_id):
        """{vulnId: threat} for the asset's open threats."""
        items = self.ok("GET", f"/threats?assetId={asset_id}&status=open")["items"]
        return {t["vulnId"]: t for t in items}

    def rank(self, asset_id, vuln_id):
        threats = self.open_threats(asset_id)
        self.assertIn(vuln_id, threats, "the threat should be open")
        return threats[vuln_id]["rank"]

    def assert_more_urgent(self, first, second, why):
        """`first` and `second` are (assetId, vulnId)."""
        self.assertLess(self.rank(*first), self.rank(*second), why)
