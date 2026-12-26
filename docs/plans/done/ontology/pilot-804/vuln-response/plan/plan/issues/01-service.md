---
title: Serve assets and their network records
labels: [kind/feature]
---
Lay the service's foundation and the first endpoints of its fixed interface (the
`service-interface` context): `GET /healthz`, `PUT/GET /assets/{assetId}`, `GET /assets` and
`PUT/GET /assets/{assetId}/network`.

The service listens on `127.0.0.1:$PORT` and keeps its data in files under `$DATA_DIR` (e.g.
SQLite or JSON written atomically), so it survives a restart. Build the shared pieces the later
endpoints reuse: id validation (`[A-Za-z0-9._-]{1,64}`), `404` for an unknown id in the path, `422`
for a body that is not valid with nothing stored, and error bodies `{"error": "..."}`, including
for FastAPI's own validation errors (which answer a different shape by default).

## Acceptance criteria

- [ ] `GET /healthz` answers `200`; the service listens on `127.0.0.1:$PORT` and stores under `$DATA_DIR`, and the README says how to run it
- [ ] `PUT /assets/{assetId}` creates or replaces an asset and answers `200` with it, `id` taken from the path; `GET /assets/{assetId}` and `GET /assets` (`{"items": [...]}`) return it
- [ ] An asset with an empty `name`, an `environment` or need outside its enum, a missing field or a wrong type answers `422` with `{"error": ...}` and stores nothing
- [ ] An id outside `[A-Za-z0-9._-]{1,64}` or unknown in the path answers `404` on `GET`
- [ ] `PUT /assets/{assetId}/network` stores `{"inbound": [...]}` and answers `200` with it; entries are `internet` or an existing asset id, anything else is `422`; `PUT` on an unknown asset is `404`
- [ ] `GET /assets/{assetId}/network` answers `404` when no record was sent for the asset
- [ ] Data stored is still served after the service restarts with the same `$DATA_DIR`, shown by a test
- [ ] Tests cover each criterion above through HTTP
