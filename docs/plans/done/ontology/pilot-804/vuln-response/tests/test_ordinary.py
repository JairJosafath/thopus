"""Behaviour that a reader of the contract can work out."""
import unittest

from helpers import ApiTest, call


class Ordinary(ApiTest):
    def test_asset_is_stored_and_listed(self):
        self.assertEqual(call("GET", "/healthz")[0], 200)
        body = {"name": "Shop", "environment": "staging",
                "needs": {"confidentiality": "high", "integrity": "medium", "availability": "low"}}
        asset_id = f"shop-{self.tag}"
        self.ok("PUT", f"/assets/{asset_id}", body)
        body["name"] = "Shop, renamed"
        answer = self.ok("PUT", f"/assets/{asset_id}", body)
        stored = self.ok("GET", f"/assets/{asset_id}")
        for got in (answer, stored):
            self.assertEqual(got["id"], asset_id)
            for field, value in body.items():
                self.assertEqual(got[field], value)
        ids = [a["id"] for a in self.ok("GET", "/assets")["items"]]
        self.assertEqual(ids.count(asset_id), 1)

    def test_invalid_bodies_are_refused(self):
        asset_id = f"bad-{self.tag}"
        good = {"name": "x", "environment": "production",
                "needs": {"confidentiality": "low", "integrity": "low", "availability": "low"}}
        without_needs = {k: v for k, v in good.items() if k != "needs"}
        for bad in (without_needs, {**good, "environment": "moon"}, {**good, "name": 7}):
            self.assertEqual(call("PUT", f"/assets/{asset_id}", bad)[0], 422, bad)
        self.assertEqual(call("GET", f"/assets/{asset_id}")[0], 404, "nothing may be stored")
        vuln = {"title": "x", "cvssScore": 11, "cvssVector": None, "epss": None,
                "exploited": False, "affected": []}
        self.assertEqual(call("PUT", f"/vulnerabilities/{asset_id}", vuln)[0], 422)
        real = self.asset("real")
        scan = {"scanner": "s", "assetId": real, "scannedAt": "2026-03-01T10:00:00Z",
                "authenticated": True, "findings": [self.finding(f"nope-{self.tag}")]}
        self.assertEqual(call("POST", "/scans", scan)[0], 422, "unknown vulnerability")
        self.assertEqual(call("POST", "/scans", {**scan, "assetId": asset_id,
                                                 "findings": []})[0], 422, "unknown asset")

    def test_unknown_ids_are_not_found(self):
        nope = f"nope-{self.tag}"
        for path in (f"/assets/{nope}", f"/assets/{nope}/network", f"/assets/{nope}/plan",
                     f"/vulnerabilities/{nope}", f"/scans/{nope}", f"/threats/{nope}"):
            self.assertEqual(call("GET", path)[0], 404, path)
        self.assertEqual(call("PUT", f"/assets/{nope}/network", {"inbound": []})[0], 404)

    def test_vulnerability_and_network_are_stored(self):
        vuln_id = f"CVE-{self.tag}"
        body = {"title": "Something bad", "cvssScore": 9.8,
                "cvssVector": "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H", "epss": 0.12,
                "exploited": True,
                "affected": [{"ecosystem": "maven", "package": "acme", "introduced": "2.0.0",
                              "fixed": None}]}
        self.ok("PUT", f"/vulnerabilities/{vuln_id}", body)
        stored = self.ok("GET", f"/vulnerabilities/{vuln_id}")
        self.assertEqual(stored["id"], vuln_id)
        for field, value in body.items():
            self.assertEqual(stored[field], value)
        proxy, web = self.asset("proxy"), self.asset("web")
        self.assertEqual(call("GET", f"/assets/{web}/network")[0], 404)
        self.ok("PUT", f"/assets/{web}/network", {"inbound": ["internet", proxy]})
        network = self.ok("GET", f"/assets/{web}/network")
        self.assertCountEqual(network["inbound"], ["internet", proxy])
        self.assertEqual(call("PUT", f"/assets/{web}/network",
                              {"inbound": [f"nope-{self.tag}"]})[0], 422)

    def test_scan_findings_become_threats(self):
        web, other = self.asset("web", ["internet"]), self.asset("other", ["internet"])
        one, two = self.vuln("one"), self.vuln("two")
        scan = self.scan(web, [self.finding(one), self.finding(two)])
        self.scan(other, [self.finding(one)])
        stored = self.ok("GET", f"/scans/{scan['id']}")
        self.assertEqual((stored["assetId"], stored["scanner"], len(stored["findings"])),
                         (web, "scanner-a", 2))
        threats = self.ok("GET", f"/threats?assetId={web}")["items"]
        self.assertCountEqual([t["vulnId"] for t in threats], [one, two])
        for threat in threats:
            self.assertEqual((threat["assetId"], threat["ecosystem"], threat["package"],
                              threat["version"], threat["status"]),
                             (web, "npm", f"pkg-{threat['vulnId']}", "1.5.0", "open"))
            self.assertEqual(self.ok("GET", f"/threats/{threat['id']}")["vulnId"],
                             threat["vulnId"])

    def test_same_finding_stays_one_threat_until_it_is_gone(self):
        web, vuln = self.asset("web", ["internet"]), self.vuln("again")
        self.scan(web, [self.finding(vuln)], "2026-03-01T10:00:00Z")
        first = self.open_threats(web)[vuln]
        self.scan(web, [self.finding(vuln, version="1.6.0")], "2026-03-02T10:00:00Z")
        threats = self.ok("GET", f"/threats?assetId={web}")["items"]
        self.assertEqual([(t["id"], t["version"]) for t in threats], [(first["id"], "1.6.0")])
        # The same scanner, logged in as before, no longer reports it.
        self.scan(web, [], "2026-03-03T10:00:00Z")
        self.assertEqual(self.open_threats(web), {})
        closed = self.ok("GET", f"/threats?assetId={web}&status=closed")["items"]
        self.assertEqual([(t["id"], t["rank"]) for t in closed], [(first["id"], None)])

    def test_ranks_follow_severity_when_all_else_is_equal(self):
        web = self.asset("web", ["internet"])
        low, high = self.vuln("a-low", "minor_1_8"), self.vuln("z-high", "remote_critical")
        self.scan(web, [self.finding(low), self.finding(high)])
        self.assert_more_urgent((web, high), (web, low), "9.8 is more urgent than 1.8")
        ranks = [t["rank"] for t in self.ok("GET", "/threats?status=open")["items"]]
        self.assertEqual(ranks, list(range(1, len(ranks) + 1)))

    def test_plan_has_one_step_per_package(self):
        web = self.asset("web", ["internet"])
        self.assertEqual(self.ok("GET", f"/assets/{web}/plan")["items"], [])
        lib, tool = f"lib-{self.tag}", f"tool-{self.tag}"
        one = self.vuln("one", affected=[("npm", lib, "1.0.0", "1.9.0")])
        two = self.vuln("two", affected=[("npm", lib, "1.0.0", "1.10.0")])
        three = self.vuln("three", affected=[("npm", tool, "1.0.0", None)])
        self.scan(web, [self.finding(one, package=lib), self.finding(two, package=lib),
                        self.finding(three, package=tool)])
        steps = {s["package"]: s for s in self.ok("GET", f"/assets/{web}/plan")["items"]}
        self.assertEqual(set(steps), {lib, tool})
        self.assertCountEqual(steps[lib]["vulnIds"], [one, two])
        self.assertEqual((steps[lib]["currentVersion"], steps[lib]["targetVersion"]),
                         ("1.5.0", "1.10.0"))
        self.assertIsNone(steps[tool]["targetVersion"])


if __name__ == "__main__":
    unittest.main()
