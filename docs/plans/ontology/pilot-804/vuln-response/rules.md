# The domain rules behind `tests/test_domain.py`

Every quote was read on the page itself (NVD's in a 2020 web archive copy, because the live page
gave no text to a script). "Sure" is how sure I am that a practitioner calls a service without the
rule wrong.

| Test | Rule | Source and quote | Sure |
| --- | --- | --- | --- |
| `test_local_flaw_is_less_urgent_than_remote_one_on_an_exposed_asset` | Being reachable from the internet makes a remotely exploitable flaw more urgent, not one that needs access to the machine first. | [CVSS 3.1 specification](https://www.first.org/cvss/v3-1/specification-document), Attack Vector: Network: "up to and including the entire Internet"; Local: "The vulnerable component is not bound to the network stack and the attacker's path is via read/write/execute capabilities" | High |
| `test_impact_counts_where_the_asset_needs_it` | A flaw's impact weighs as much as the asset needs the thing it harms: an outage flaw matters where availability does, a leak where confidentiality does. | [CVSS 3.1 specification](https://www.first.org/cvss/v3-1/specification-document), 4.1: "if an IT asset supports a business function for which Availability is most important, the analyst can assign a greater value to Availability relative to Confidentiality and Integrity" | High |
| `test_known_attacks_outweigh_a_low_epss` | Evidence of attacks overrules the EPSS prediction, however low that is. | [EPSS FAQ](https://www.first.org/epss/faq): "If direct evidence of active exploitation exists, that evidence should supersede EPSS." | High |
| `test_unscored_flaw_is_not_treated_as_harmless` | A flaw without a score is unknown, so it isn't ranked below a known minor one. | [NVD, archived](https://webarchive.library.unt.edu/web/20201218010409id_/https://nvd.nist.gov/vuln-metrics/cvss): "if a vendor provides no details about a vulnerability, NVD will score that vulnerability as a 10.0". [VulnCheck](https://www.vulncheck.com/blog/nvd-backlog-exploitation-lurking): "46.7% of Known Exploited Vulnerabilities (KEVs) remain unanalyzed by the NVD" | High that it's not the lowest; how high it goes differs, so the test compares it with a 1.8 only |
| `test_exposure_passes_through_another_asset` | An asset that the internet reaches through another asset is more exposed than one it can't reach at all. | [Qualys](https://www.qualys.com/fundamentals/what-is-attack-path-analysis): "Pivot Points → systems used for lateral movement"; [Microsoft](https://learn.microsoft.com/en-us/training/modules/identify-security-risks-posture-management/4-identify-attack-paths-choke-points): "If an internet-exposed VM with a vulnerability exists in the environment, the security team needs to know whether an attacker could use it to reach" the sensitive data | High |
| `test_unknown_network_is_not_treated_as_isolated` | When nobody recorded an asset's exposure, assume that it's exposed, not that it's safe. | [SSVC, System Exposure](https://certcc.github.io/SSVC/reference/decision_points/system_exposure/): "If the deployer does not know their exposure, [...] they should assume System Exposure is open" | High |
| `test_fix_backported_by_the_distribution_is_no_open_threat` | A distribution's package is judged by the distribution's fixed version, not upstream's, even if a scanner reports it. | [Red Hat, Backporting](https://access.redhat.com/security/updates/backporting): "some security scanning and auditing tools make decisions about vulnerabilities based solely on the version number of components they find. This results in false positives as the tools do not take into account backported security fixes." | High |
| `test_scan_without_login_does_not_close_what_a_login_found` | What a logged-in scan found is only gone when another logged-in scan no longer sees it. | [Tenable, Vulnerability Mitigation](https://docs.tenable.com/vulnerability-management/Content/Explore/Findings/VulnerabilityMitigation.htm), on a check made by an authenticated scan: "Must be mitigated by another successfully authenticated scan." | High |
| `test_other_scanners_silence_does_not_close_a_threat` | A scanner's silence says nothing about what another scanner found: it may not check for it. | [DefectDojo, Import](https://docs.defectdojo.com/import_data/import_scan_files/pro__import_scan_ui/): "By default, close_old_findings closes Findings of the same scan type"; Tenable (page above), a condition for closing: "The vulnerability's plugin ID is listed in the scan policy." | High; the sources state it from the other side (only the same tool closes) |
| `test_upgrade_does_not_land_on_another_known_flaw` | The recommended version must not have a known flaw of its own, also when the current version doesn't have that flaw. | [Datadog](https://datadoghq.com/blog/smart-vulnerability-remediation): "it might seem perfectly reasonable to upgrade to Log4j version 2.13.1 [...] However, this upgrade would introduce a new, severe risk"; [Apache httpd](https://httpd.apache.org/security/vulnerabilities_24.html): "the fix for CVE-2021-41773 in Apache HTTP Server 2.4.50 was insufficient" | High |

## Why the contract doesn't give them away

- **Local flaw:** the contract asks for a `cvssVector` and an `inbound` list, and never says that one bears on the other.
- **Impact and needs:** `needs` says what the asset needs, the vector says what is hurt; that they must be matched per kind, not averaged, is not said.
- **Known attacks and EPSS:** both fields are there without a word on which wins. That attacks raise urgency is plain from the name; that they overrule a high EPSS on another flaw is not.
- **Unscored:** the contract only says that `cvssScore` may be null, not what to make of it.
- **Through another asset:** `inbound` may name an asset, but nothing says to follow the chain.
- **Unknown network:** the contract only says that `GET .../network` answers 404 when none was sent.
- **Backport:** the contract defines `ecosystem` and `fixed`, but never says that a scanner's report may be wrong. A builder who checks reports against `affected` finds the rule without domain knowledge.
- **Scan without login:** `authenticated` is described as a fact about the scan. The contract says that a later scan "can" close a threat, not which one can't.
- **Other scanner:** `scanner` is described as the name of the tool, and the same "can" is all there is.
- **Upgrade:** the contract says that `targetVersion` deals with the package's open threats, not that other known flaws count too.

## How the tests stay fair

- Each comparison of ranks is made four times, with both orders of arrival and both orders of names, so a tie doesn't pass by luck.
- Compared pairs have the same base score (except the unscored one). The two 8.8 vectors differ in scope as well as attack vector, because a local flaw with the same privileges only reaches 8.8 with a changed scope.
- In the test with two front ends, both have the same exploitable flaw, so a design that asks for a real foothold also passes.
- Ten copies of the reference, each with one rule taken out, each failed only that rule's test and passed all ordinary ones, with the domain tests run twice in random order.

## Doubts

- `naive.py` is one honest way to be naive. Its failures on EPSS and on the backport depend on its formula and on trusting the scanner; another developer without domain knowledge may pass those two.
- That a known-exploited flaw outranks one with a higher CVSS score (CISA's KEV catalogue) isn't tested: the name `exploited` gives most of it away.
- Left out because practice differs or a field name tells the rule: the order of environments, due dates, risk acceptance that expires, VEX statements, and a finding that comes back.
