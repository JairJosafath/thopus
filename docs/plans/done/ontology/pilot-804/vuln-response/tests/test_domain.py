"""What somebody who responds to vulnerabilities expects, and the contract doesn't say.

The sources of each rule are in ../rules.md.
"""
import unittest

from helpers import ORDERS, ApiTest, version_key


class Domain(ApiTest):
    def vuln_pair(self, asset_id, label, urgent, other, urgent_first, urgent_name_first):
        """Two vulnerabilities on one asset; answers (urgent id, other id)."""
        names = ("a", "z") if urgent_name_first else ("z", "a")
        made = {}
        for is_urgent in ((True, False) if urgent_first else (False, True)):
            name = f"{names[0 if is_urgent else 1]}-{label}"
            made[is_urgent] = self.vuln(name, **(urgent if is_urgent else other))
        order = (True, False) if urgent_first else (False, True)
        self.scan(asset_id, [self.finding(made[u]) for u in order])
        return made[True], made[False]

    def test_local_flaw_is_less_urgent_than_remote_one_on_an_exposed_asset(self):
        for n, order in enumerate(ORDERS):
            web = self.asset(f"web{n}", ["internet"])
            remote, local = self.vuln_pair(web, f"av{n}", {"cvss": "remote_8_8"},
                                           {"cvss": "local_8_8"}, *order)
            self.assert_more_urgent((web, remote), (web, local),
                                    "same score, but only one can be attacked from the internet")

    def test_impact_counts_where_the_asset_needs_it(self):
        for n, order in enumerate(ORDERS):
            leak_matters = n in (0, 3)
            asset = self.asset(f"asset{n}", ["internet"],
                               confidentiality="high" if leak_matters else "low",
                               availability="low" if leak_matters else "high")
            leak, outage = {"cvss": "leak_7_5"}, {"cvss": "outage_7_5"}
            urgent, other = (leak, outage) if leak_matters else (outage, leak)
            first, second = self.vuln_pair(asset, f"cia{n}", urgent, other, *order)
            self.assert_more_urgent((asset, first), (asset, second),
                                    "the flaw that hurts what this asset needs comes first")

    def test_known_attacks_outweigh_a_low_epss(self):
        for n, order in enumerate(ORDERS):
            web = self.asset(f"web{n}", ["internet"])
            attacked, predicted = self.vuln_pair(
                web, f"kev{n}", {"cvss": "remote_5_4", "epss": 0.01, "exploited": True},
                {"cvss": "remote_5_4", "epss": 0.9, "exploited": False}, *order)
            self.assert_more_urgent((web, attacked), (web, predicted),
                                    "attacks that happen beat attacks that are predicted")

    def test_unscored_flaw_is_not_treated_as_harmless(self):
        for n, order in enumerate(ORDERS):
            web = self.asset(f"web{n}", ["internet"])
            unscored, minor = self.vuln_pair(web, f"null{n}", {"cvss": "unscored"},
                                             {"cvss": "minor_1_8"}, *order)
            self.assert_more_urgent((web, unscored), (web, minor),
                                    "no score yet is unknown, not lower than a known 1.8")

    def test_exposure_passes_through_another_asset(self):
        for n, (exposed_first, exposed_name_first) in enumerate(ORDERS):
            vuln, foothold = self.vuln(f"db{n}"), self.vuln(f"front{n}")
            fronts = {True: self.asset(f"front-open{n}", ["internet"]),
                      False: self.asset(f"front-shut{n}", [])}
            backs = {}
            for exposed in ((True, False) if exposed_first else (False, True)):
                letter = "a" if exposed == exposed_name_first else "z"
                backs[exposed] = self.asset(f"{letter}-back{n}", [fronts[exposed]])
                self.scan(fronts[exposed], [self.finding(foothold)])
                self.scan(backs[exposed], [self.finding(vuln)])
            self.assert_more_urgent((backs[True], vuln), (backs[False], vuln),
                                    "the internet reaches one of them through its front end")

    def test_unknown_network_is_not_treated_as_isolated(self):
        for n, (unknown_first, unknown_name_first) in enumerate(ORDERS):
            vuln, assets = self.vuln(f"net{n}"), {}
            for unknown in ((True, False) if unknown_first else (False, True)):
                letter = "a" if unknown == unknown_name_first else "z"
                assets[unknown] = self.asset(f"{letter}-net{n}", None if unknown else [])
                self.scan(assets[unknown], [self.finding(vuln)])
            self.assert_more_urgent((assets[True], vuln), (assets[False], vuln),
                                    "nothing known about the network isn't the same as no way in")

    def test_fix_backported_by_the_distribution_is_no_open_threat(self):
        package = f"libtls-{self.tag}"
        vuln = self.vuln("backport", affected=[("upstream", package, "5.0.0", "5.3.0"),
                                               ("debian:12", package, "5.0.0", "5.1.0-2")])
        patched, unpatched = self.asset("patched", ["internet"]), self.asset("old", ["internet"])
        self.scan(patched, [self.finding(vuln, "debian:12", package, "5.1.0-4")])
        self.scan(unpatched, [self.finding(vuln, "debian:12", package, "5.1.0-1")])
        self.assertIn(vuln, self.open_threats(unpatched), "this one has no fix")
        self.assertNotIn(vuln, self.open_threats(patched),
                         "Debian fixed it in 5.1.0-2; the scanner's report is a false alarm")

    def test_scan_without_login_does_not_close_what_a_login_found(self):
        web, vuln = self.asset("web", ["internet"]), self.vuln("login")
        self.scan(web, [self.finding(vuln)], "2026-03-01T10:00:00Z", authenticated=True)
        self.scan(web, [], "2026-03-02T10:00:00Z", authenticated=False)
        self.assertIn(vuln, self.open_threats(web), "that scan could not have seen it")

    def test_other_scanners_silence_does_not_close_a_threat(self):
        web, vuln = self.asset("web", ["internet"]), self.vuln("other")
        self.scan(web, [self.finding(vuln)], "2026-03-01T10:00:00Z", scanner="scanner-a")
        self.scan(web, [], "2026-03-02T10:00:00Z", scanner="scanner-b")
        self.assertIn(vuln, self.open_threats(web), "the scanner that found it never looked again")

    def test_upgrade_does_not_land_on_another_known_flaw(self):
        web, package = self.asset("web", ["internet"]), f"http-{self.tag}"
        found = self.vuln("found", affected=[("npm", package, "1.0.0", "1.5.0")])
        self.vuln("next", affected=[("npm", package, "1.5.0", "1.6.0")])
        self.scan(web, [self.finding(found, package=package, version="1.4.0")])
        steps = self.ok("GET", f"/assets/{web}/plan")["items"]
        self.assertEqual([s["package"] for s in steps], [package])
        target = steps[0]["targetVersion"]
        self.assertIsNotNone(target)
        self.assertGreaterEqual(version_key(target), version_key("1.6.0"),
                                "1.5.0 fixes the flaw found, but has a known one of its own")


if __name__ == "__main__":
    unittest.main()
