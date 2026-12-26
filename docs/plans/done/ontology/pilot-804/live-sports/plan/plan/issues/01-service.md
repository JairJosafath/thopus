---
title: Teams, tournaments and the service's ground rules
labels: [kind/feature]
---
Start the service as the HTTP contract in the Problem describes: it listens on
`127.0.0.1:$PORT`, keeps all its data in files under `$DATA_DIR` (it survives a
restart), answers JSON, and refuses with `{"error": string}`. This issue adds
`GET /healthz`, `POST /teams` and `POST /tournaments`, and the shared error
handling every later endpoint uses: `400` for a malformed body, a missing field,
a wrong type, an unknown enum value or a reference that doesn't exist or doesn't
fit; `404` for an unknown id in the path; a refused request changes nothing.

## Acceptance criteria

- [ ] `GET /healthz` answers `200`
- [ ] `POST /teams` answers `201` with the team, an `id`, and an `id` in each player, players in the order sent
- [ ] A team with an empty `name`, an unknown `sport`, a missing field or a wrong type is a `400` with an `error` string
- [ ] Two players of one team with the same number is a `400`
- [ ] `POST /tournaments` answers `201` with `id`; an unknown team id, or a team of another sport, is a `400`
- [ ] A body that is not a JSON object is a `400`
- [ ] Teams and tournaments are kept under `$DATA_DIR` and still there after the service restarts, shown by a test
- [ ] The README says how to run the service with `PORT` and `DATA_DIR`
