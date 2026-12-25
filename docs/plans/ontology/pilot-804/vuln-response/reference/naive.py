"""The same service as a competent developer without domain knowledge would write it from the
contract: every field is used, the way its name suggests."""
import uuid

from common import Service, run, version_key

NEED = {"low": 1, "medium": 2, "high": 3}
ENVIRONMENT = {"production": 1.5, "staging": 1.0, "development": 0.7}


class Naive(Service):
    def __init__(self, data_dir):
        super().__init__(data_dir)
        self.data.setdefault("threats", [])

    def post_scan(self, body):
        """The latest scan of an asset is its current state."""
        scan = super().post_scan(body)
        mine = {(t["vulnId"], t["ecosystem"], t["package"]): t
                for t in self.data["threats"] if t["assetId"] == scan["assetId"]}
        reported = set()
        for finding in scan["findings"]:
            key = (finding["vulnId"], finding["ecosystem"], finding["package"])
            reported.add(key)
            if key not in mine:
                mine[key] = {"id": uuid.uuid4().hex, "assetId": scan["assetId"], **finding}
                self.data["threats"].append(mine[key])
            mine[key].update(version=finding["version"], status="open")
        for key, threat in mine.items():
            if key not in reported:
                threat["status"] = "closed"
        self.save()
        return scan

    def score(self, threat):
        asset = self.data["assets"][threat["assetId"]]
        vuln = self.data["vulns"][threat["vulnId"]]
        network = self.data["networks"].get(asset["id"], {"inbound": []})
        score = vuln["cvssScore"] or 0
        score *= ENVIRONMENT[asset["environment"]]
        score *= sum(NEED[level] for level in asset["needs"].values()) / 6
        if "internet" in network["inbound"]:
            score *= 1.5
        score *= 1 + (vuln["epss"] or 0)
        if vuln["exploited"]:
            score *= 1.5
        return score

    def threats(self):
        opened = sorted((t for t in self.data["threats"] if t["status"] == "open"),
                        key=lambda t: (-self.score(t), t["assetId"], t["vulnId"]))
        closed = [t for t in self.data["threats"] if t["status"] == "closed"]
        text = {"explanation": "CVSS score, weighed by the asset", "mitigation": "see the plan"}
        return ([{**t, "rank": n, **text} for n, t in enumerate(opened, 1)]
                + [{**t, "rank": None, **text} for t in closed])

    def target_version(self, ecosystem, package, current, vuln_ids):
        """The highest of the versions that fix the open vulnerabilities."""
        fixes = []
        for vuln_id in vuln_ids:
            mine = [e["fixed"] for e in self.data["vulns"][vuln_id]["affected"]
                    if (e["ecosystem"], e["package"]) == (ecosystem, package)]
            if not mine or None in mine:
                return None
            fixes.extend(mine)
        return max(fixes, key=version_key)


if __name__ == "__main__":
    run(Naive)
