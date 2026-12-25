---
kind: Decision
name: service-interface
links:
  - {to: service, as: contract-of}
units: [service]
---
The service's HTTP interface is fixed exactly as below: paths, field names, shapes and status
codes are a contract that outside tests check word for word. Change none of them; add nothing a
client has to send. How `rank`, `status` and `targetVersion` are decided is ours to get right
(see the `threat-status`, `threat-ranking` and `upgrade-plan` context).

## Vulnerability response service: the interface

The service takes in assets, how they are connected, known vulnerabilities and scan results. It
answers with the threats engineers face, the most urgent first, and a plan to deal with them.

### General

- Listens on `127.0.0.1:$PORT`, keeps its data under `$DATA_DIR`. No login, no network access.
- JSON in and out, UTF-8, `Content-Type: application/json`. Field names are exactly as written here.
- Every field shown is required in a request unless it says "optional"; "or null" means that the
  field is sent and may be `null`.
- Ids you send (`assetId`, `vulnId`) match `[A-Za-z0-9._-]{1,64}` and are case-sensitive.
- Times are RFC 3339 in UTC, like `2026-03-01T10:00:00Z`. The service never needs the clock.
- Versions are strings of whole numbers with dots, optionally ending in `-` and a whole number
  (`2.10.1`, `5.1.0-3`). They compare number by number from the left: `1.10.0` is newer than `1.9.0`,
  and `5.1.0-3` is newer than `5.1.0-2`.
- Unknown id in the path: `404`. A body that is not valid (a field missing, a wrong type, a value
  outside its enum or range, a reference to something that doesn't exist): `422`, and nothing is
  stored. Error bodies are `{"error": "<free text>"}`.

This file fixes names and shapes only. How `rank`, `status` and `targetVersion` are decided is
yours to get right: make them what an engineer who responds to vulnerabilities would expect.

### Endpoints

#### `GET /healthz`
`200` with any body when the service is ready.

#### `PUT /assets/{assetId}`, `GET /assets/{assetId}`, `GET /assets`
Creates or replaces an asset. `PUT` and `GET` answer `200` with the asset, `id` included.
`GET /assets` answers `{"items": [asset, ...]}`.

```json
{"id": "shop-web", "name": "Shop front end", "environment": "production",
 "needs": {"confidentiality": "high", "integrity": "medium", "availability": "low"}}
```
- `id`: optional in the request; the path decides.
- `name`: string, not empty.
- `environment`: `production`, `staging` or `development`.
- `needs`: how much the business needs each of the three for this asset: `low`, `medium` or `high`.

#### `PUT /assets/{assetId}/network`, `GET /assets/{assetId}/network`
Records, or replaces, what can open connections to the asset. Both answer `200` with the record.
`GET` answers `404` for an asset that no network record was sent for.

```json
{"inbound": ["internet", "office-proxy"]}
```
- `inbound`: list, may be empty. Each entry is the word `internet` or the id of an existing asset.

#### `PUT /vulnerabilities/{vulnId}`, `GET /vulnerabilities/{vulnId}`
Creates or replaces a known vulnerability. Both answer `200` with the vulnerability, `id` included.

```json
{"id": "CVE-2026-1111", "title": "Remote code execution in acme-http",
 "cvssScore": 9.8, "cvssVector": "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H",
 "epss": 0.12, "exploited": false,
 "affected": [{"ecosystem": "maven", "package": "acme-http",
               "introduced": "2.0.0", "fixed": "2.4.1"}]}
```
- `id`: optional in the request; the path decides.
- `title`: string, not empty.
- `cvssScore`: CVSS 3.1 base score, number from 0 to 10, or null.
- `cvssVector`: CVSS 3.1 base vector, string, or null.
- `epss`: EPSS probability, number from 0 to 1, or null.
- `exploited`: boolean, attacks that use it are known.
- `affected`: list, may be empty. `ecosystem` is where the package comes from (`maven`, `npm`,
  `debian:12`, `upstream`, ...), any string. `introduced` is the first affected version. `fixed`
  is the first later version that is no longer affected, or null when there is none.
  The same package can appear more than once.

#### `POST /scans`
Hands in one scanner's result for one asset. Answers `201` with the scan as sent plus `id`, a
string you make.

```json
{"scanner": "nightly-scan", "assetId": "shop-web", "scannedAt": "2026-03-01T10:00:00Z",
 "authenticated": true,
 "findings": [{"vulnId": "CVE-2026-1111", "ecosystem": "maven",
               "package": "acme-http", "version": "2.3.0"}]}
```
- `scanner`: string, not empty: the name of the tool that made the result.
- `assetId`: an existing asset. `vulnId`: an existing vulnerability.
- `authenticated`: boolean, whether the scanner was logged in to the asset.
- `findings`: list, may be empty: what the scanner reported. `version` is the installed version.

#### `GET /scans/{scanId}`
`200` with the scan, as `POST /scans` answered it.

#### `GET /threats`
`{"items": [threat, ...]}`: open threats first, by `rank`, then the closed ones. Optional query
parameters `assetId` and `status` keep only the threats that match; they don't change any `rank`.

```json
{"id": "t-17", "assetId": "shop-web", "vulnId": "CVE-2026-1111", "ecosystem": "maven",
 "package": "acme-http", "version": "2.3.0", "status": "open", "rank": 1,
 "explanation": "free text: why it stands where it stands",
 "mitigation": "free text: what to do about it"}
```
- There is one threat per asset, vulnerability, ecosystem and package, however often it's reported.
- `id`: a string you make, safe in a URL path, that stays the same for the same threat.
- `version`: the version that was reported last.
- `status`: `open` when somebody still has to deal with it, `closed` when nobody has to. A later
  scan that no longer reports a threat can close it.
- `rank`: integer; 1 is the most urgent of all open threats in the service, 2 the next, and so on
  without gaps or shared ranks. `null` for closed threats.
- Threats always reflect the latest assets, network records and vulnerabilities.

#### `GET /threats/{threatId}`
`200` with one threat, in the same shape.

#### `GET /assets/{assetId}/plan`
What to upgrade on this asset: `{"items": [step, ...]}`, one step for each ecosystem and package
that has an open threat on the asset, in any order. Empty when there is no open threat.

```json
{"ecosystem": "maven", "package": "acme-http", "currentVersion": "2.3.0",
 "targetVersion": "2.4.1", "vulnIds": ["CVE-2026-1111"]}
```
- `vulnIds`: the vulnerabilities of the package's open threats on this asset, in any order.
- `targetVersion`: the version to move to, which deals with all of `vulnIds`; null when there is none.
