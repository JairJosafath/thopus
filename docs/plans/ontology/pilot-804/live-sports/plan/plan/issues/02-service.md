---
title: Matches, their status and lineups
labels: [kind/feature]
after: [1]
---
Add matches as the contract describes: `POST /matches`, `GET /matches` with the
optional `tournamentId` and `status` filters, `GET /matches/{id}`,
`POST /matches/{id}/status` for `live` and `finished`, and
`PUT /matches/{id}/lineups/{teamId}`. A match answers with every field of the
contract's match table (`sport`, `status`, `score`, `sets`, `winnerId`, `sentOff`).
Lineup sizes follow the `sport-rules` context note. Forfeits, events and how a
match ends with a winner come in later issues; here a live match can be finished
with no events (a level football group match, winner null).

## Acceptance criteria

- [ ] `POST /matches` answers `201` with the match: status `scheduled`, score 0-0, `sets` `[]`, `winnerId` null, `sentOff` `[]`
- [ ] A match whose teams are the same, or not both in the tournament, or an unknown tournament, is a `400`
- [ ] `GET /matches` lists matches by `startsAt`, earliest first, filtered by `tournamentId` and `status` when given
- [ ] `GET /matches/{id}` of an unknown id is a `404`
- [ ] `scheduled` to `live` to `finished` works; any other step (e.g. `scheduled` to `finished`, `live` to `live`) is a `409`
- [ ] A lineup is accepted only while the match is `scheduled`, a later one replaces the earlier, and it answers `200` with the same fields
- [ ] A lineup for a team not in the match is a `404`; a player not in the team is a `400`; a wrong number of starters, too many on the bench or a player in both lists is a `409`
