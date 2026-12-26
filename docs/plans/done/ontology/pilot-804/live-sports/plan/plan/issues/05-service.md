---
title: Live volleyball points and sets
labels: [kind/feature]
after: [3]
---
A volleyball match is entered one rally at a time: `{"type": "point", "teamId"}`.
The service works out the sets from the points (best of five, sets to 25, the
fifth to 15, won by two) as the `sport-rules` context note says. Events are
listed and taken back the same way as football's.

## Acceptance criteria

- [ ] Each point appears in `sets`: the current set last, a new set showing up with its first point
- [ ] `score` counts the sets won; a set is won at 25 (15 in the fifth) with a lead of two, so 25-24 goes on
- [ ] Once a team has won three sets, `winnerId` is that team and a further point is a `409`
- [ ] Finishing a match before a team has won three sets is a `409`
- [ ] A point for a team not in the match is a `400`; football fields or types on a volleyball match are a `400`
- [ ] Taking back a point recomputes `sets`, `score` and `winnerId`
