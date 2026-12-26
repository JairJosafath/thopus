"""The reference: passes every test. Threats are worked out from the scans on every request."""
import hashlib
from datetime import datetime

from common import Service, run, version_key

NEED = {"low": 0.5, "medium": 1.0, "high": 1.5}  # CVSS 3.1 security requirements
IMPACT = {"N": 0.0, "L": 0.22, "H": 0.56}


def metrics(vector):
    return dict(part.split(":", 1) for part in (vector or "").split("/") if ":" in part)


def in_range(entry, version):
    key = version_key(version)
    return (version_key(entry["introduced"]) <= key
            and (entry["fixed"] is None or key < version_key(entry["fixed"])))


class Reference(Service):
    def reachable(self, asset_id):
        """Can somebody on the internet get to it, directly or through other assets? An asset whose
        network is unknown counts as reachable."""
        seen, todo = set(), [asset_id]
        while todo:
            current = todo.pop()
            if current == "internet":
                return True
            if current in seen:
                continue
            seen.add(current)
            network = self.data["networks"].get(current)
            if network is None:
                return True
            todo.extend(network["inbound"])
        return False

    def score(self, asset, vuln, reachable):
        parts = metrics(vuln["cvssVector"])
        # Not scored yet is unknown, so assume the worst.
        severity = 10.0 if vuln["cvssScore"] is None else vuln["cvssScore"]

        impacts = {"confidentiality": parts.get("C"), "integrity": parts.get("I"),
                   "availability": parts.get("A")}
        if all(value in IMPACT for value in impacts.values()) and any(
                IMPACT[value] for value in impacts.values()):
            base = weighted = 1.0
            for need, value in impacts.items():
                base *= 1 - IMPACT[value]
                weighted *= 1 - min(0.95, IMPACT[value] * NEED[asset["needs"][need]])
            severity *= (1 - weighted) / (1 - base)
        else:
            severity *= max(NEED[level] for level in asset["needs"].values())

        if parts.get("AV", "N") == "N":
            exposure = 1.0 if reachable else 0.4
        else:
            exposure = 0.4  # needs a foothold near or on the asset first

        if vuln["exploited"]:
            likelihood = 1.0  # evidence supersedes the prediction
        else:
            epss = 0.3 if vuln["epss"] is None else vuln["epss"]
            likelihood = 0.2 + 0.5 * epss
        place = {"production": 1.0, "staging": 0.8, "development": 0.6}[asset["environment"]]
        return severity * exposure * likelihood * place

    def threats(self):
        threats, seen = {}, {}
        for scan in sorted(self.data["scans"],
                           key=lambda s: datetime.fromisoformat(s["scannedAt"].replace("Z", "+00:00"))):
            reported = set()
            for finding in scan["findings"]:
                key = (scan["assetId"], finding["vulnId"], finding["ecosystem"], finding["package"])
                reported.add(key)
                threats[key] = finding["version"]
                by_scanner = seen.setdefault(key, {})
                by_scanner[scan["scanner"]] = (by_scanner.get(scan["scanner"], False)
                                               or scan["authenticated"])
            # Silence only counts from the scanner that found it, looking at least as closely.
            for key, by_scanner in seen.items():
                if (key[0] == scan["assetId"] and key not in reported
                        and scan["scanner"] in by_scanner
                        and (scan["authenticated"] or not by_scanner[scan["scanner"]])):
                    del by_scanner[scan["scanner"]]

        opened, closed, reach = [], [], {}
        for key, version in threats.items():
            asset_id, vuln_id, ecosystem, package = key
            vuln = self.data["vulns"][vuln_id]
            entries = [e for e in vuln["affected"]
                       if (e["ecosystem"], e["package"]) == (ecosystem, package)]
            affected = not entries or any(in_range(e, version) for e in entries)
            is_open = bool(seen[key]) and affected
            if asset_id not in reach:
                reach[asset_id] = self.reachable(asset_id)
            threat = {
                "id": hashlib.sha256("\n".join(key).encode()).hexdigest()[:20],
                "assetId": asset_id, "vulnId": vuln_id, "ecosystem": ecosystem,
                "package": package, "version": version, "status": "open" if is_open else "closed",
                "rank": None,
                "explanation": ("reachable from the internet or not known not to be"
                                if reach[asset_id] else "no way in from the internet"),
                "mitigation": f"upgrade {package}, see the asset's plan"}
            if is_open:
                opened.append((-self.score(self.data["assets"][asset_id], vuln, reach[asset_id]),
                               threat["id"], threat))
            else:
                closed.append(threat)
        opened = [threat for _, _, threat in sorted(opened, key=lambda t: t[:2])]
        for rank, threat in enumerate(opened, 1):
            threat["rank"] = rank
        return opened + closed

    def target_version(self, ecosystem, package, current, vuln_ids):
        """The nearest later fix that no known vulnerability of the package affects."""
        entries = [e for v in self.data["vulns"].values() for e in v["affected"]
                   if (e["ecosystem"], e["package"]) == (ecosystem, package)]
        fixes = sorted({e["fixed"] for e in entries if e["fixed"]}, key=version_key)
        for fix in fixes:
            if version_key(fix) > version_key(current) and not any(in_range(e, fix)
                                                                   for e in entries):
                return fix
        return None


if __name__ == "__main__":
    run(Reference)
