---
title: Tournament standings
labels: [kind/feature]
after: [6]
---
`GET /tournaments/{id}/standings` gives the table over the tournament's `group`
matches that are `finished` or `forfeited`, one row per team of the tournament,
best first, with points and tie-breaks as the `sport-rules` context note says.

## Acceptance criteria

- [ ] An unknown tournament is a `404`; a team with no ended match has a row of zeros
- [ ] `knockout`, `scheduled` and `live` matches don't count
- [ ] Football: a win gives 3 points, a draw 1; `scored` and `conceded` count goals
- [ ] Volleyball: a 3-0 or 3-1 win gives 3 points, 3-2 gives 2, a 2-3 loss gives 1; `scored` and `conceded` count sets
- [ ] Rows are ordered by the sport's tie-breaks and every row has its own `rank`, from 1
- [ ] Tests cover a tie decided by goal difference and one decided head-to-head in football, and a tie decided by set ratio in volleyball
