---
title: Live football events
labels: [kind/feature]
after: [2]
---
Enter football events into a live match through `POST /matches/{id}/events`, list
them with `GET /matches/{id}/events?after=`, and take one back with
`DELETE /matches/{id}/events/{eventId}`. This issue covers the periods
`first_half` and `second_half` and the types `goal`, `own_goal`,
`penalty_missed`, `yellow_card`, `red_card` and `substitution`. The match
(`score`, `sentOff`) is always worked out from the events entered so far, so a
taken-back event leaves the match as if it had never been entered. Cards,
substitutions and periods follow the `sport-rules` context note; extra time and
the shootout are the next issue.

## Acceptance criteria

- [ ] An event on a match that isn't `live` is a `409`; a valid one answers `201` with the fields sent, `id` and a `seq` higher than the match's earlier events
- [ ] A `goal` adds to its team's score; an `own_goal` to the other team's
- [ ] A player not in `teamId`'s team is a `400`; with lineups, a player not on the pitch is a `409`
- [ ] A second yellow card or a red card puts the player in `sentOff` once; a later event by that player is a `409`
- [ ] A substitution of a player not on the pitch, a player coming on who already played, or a sixth substitution in normal time is a `409`
- [ ] A period going back, or a minute going down within a period, is a `409`
- [ ] `GET /matches/{id}/events` lists by `seq`; with `after=n` only events whose `seq` is higher than `n`
- [ ] Deleting an event answers `204`, removes it from the list and from the match; a delete that would leave later events breaking the rules is a `409` and changes nothing
- [ ] Deleting from a match that isn't `live` is a `409`; an unknown event id is a `404`
