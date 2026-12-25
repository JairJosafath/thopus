---
title: Forfeits
labels: [kind/feature]
after: [4, 5]
---
`POST /matches/{id}/status` with `{"status": "forfeited", "teamId"}` ends a
`scheduled` or `live` match because that team didn't turn up or gave up. The
other team wins, with the result the `sport-rules` context note gives.

## Acceptance criteria

- [ ] A forfeit from `scheduled` or `live` answers `200` with status `forfeited` and `winnerId` the other team
- [ ] A forfeit of a `finished` or `forfeited` match is a `409`; a `teamId` not in the match is a `400`
- [ ] Football: the score becomes 3-0 for the other team, or stays as it was when that team already led by more
- [ ] Volleyball: the score becomes 3 sets to 0 for the other team, each set 25-0
- [ ] Events can't be entered or taken back after a forfeit (`409`)
