"""Shared by both test files: a small HTTP client and record builders."""
import json
import os
import unittest
import urllib.error
import urllib.request
import uuid

BASE_URL = os.environ.get("BASE_URL", "http://127.0.0.1:8080").rstrip("/")
OPENER = urllib.request.build_opener(urllib.request.ProxyHandler({}))


def call(method, path, body=None):
    data = None if body is None else json.dumps(body).encode()
    req = urllib.request.Request(
        BASE_URL + path, data=data, method=method,
        headers={"Content-Type": "application/json"})
    try:
        with OPENER.open(req, timeout=15) as res:
            status, raw = res.status, res.read()
    except urllib.error.HTTPError as err:
        status, raw = err.code, err.read()
    try:
        return status, json.loads(raw)
    except ValueError:
        return status, None


class ServiceTest(unittest.TestCase):
    def ok(self, status, method, path, body=None):
        got, answer = call(method, path, body)
        self.assertEqual(got, status, f"{method} {path}: {answer}")
        self.assertIsInstance(answer, dict, f"{method} {path}")
        return answer

    def apiary(self):
        return self.ok(201, "POST", "/apiaries",
                       {"name": "Yard " + uuid.uuid4().hex})["id"]

    def colony(self, apiary=None, name=None):
        return self.ok(201, "POST", "/colonies", {
            "apiaryId": apiary or self.apiary(),
            "name": name or "Hive " + uuid.uuid4().hex})["id"]

    @staticmethod
    def inspection(date, mites=None, bees=300, **over):
        """A strong, healthy colony with its queen seen and brood of all ages."""
        body = {"date": date, "queenSeen": True, "eggsSeen": True,
                "larvaeSeen": True, "cappedBroodFrames": 6, "framesOfBees": 14,
                "honeySupers": 0, "signs": [], "miteCount": None}
        if mites is not None:
            body["miteCount"] = {"mites": mites, "bees": bees}
        body.update(over)
        return body

    def inspect(self, colony, date, mites=None, bees=300, **over):
        return self.ok(201, "POST", f"/colonies/{colony}/inspections",
                       self.inspection(date, mites, bees, **over))

    def treat(self, colony, product, start, end=None):
        return self.ok(201, "POST", f"/colonies/{colony}/treatments",
                       {"product": product, "startDate": start, "endDate": end})

    def status(self, colony, as_of):
        return self.ok(200, "GET", f"/colonies/{colony}/status?asOf={as_of}")

    def options(self, colony, as_of, high_f):
        answer = self.ok(200, "GET", f"/colonies/{colony}/treatment-options"
                                     f"?asOf={as_of}&highF={high_f}")
        return [o["product"] for o in answer["options"]]

    def attention(self, apiary, as_of):
        answer = self.ok(200, "GET", f"/apiaries/{apiary}/attention?asOf={as_of}")
        return [c["colonyId"] for c in answer["colonies"]]
