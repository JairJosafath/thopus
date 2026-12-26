---
kind: Decision
name: sport-rules
links:
  - {to: service, as: followed-by}
units: [service]
---
How the service reads the sports' rules where the HTTP contract leaves it open.
All tournaments are official senior competitions. The service never uses the
clock or randomness for a decision: the same events always give the same match.

Football (IFAB Laws of the Game, FIFA regulations)
- Lineup: exactly 11 different starters and at most 15 on the bench, all players
  of that team, nobody in both lists.
- A team makes at most 5 substitutions in normal time and one more in extra
  time. The player going off is on the pitch; the player coming on is on the
  bench (when a lineup was given) and has not played yet. A player who went off
  never comes back.
- A second yellow card in a match sends the player off, as does a red card. A
  player sent off appears once in `sentOff` and can take no further event
  (no goal, card, substitution or kick); a team with fewer than 7 on the pitch is
  not handled specially.
- Periods only move forward: first_half, second_half, extra_time, shootout.
  `extra_time` and `shootout` only in a `knockout` match, and only when the score
  is level at the end of the period before. Minutes do not go down within a
  period; second-half minutes are at least 45, extra-time minutes at least 90.
- `own_goal` counts for the other team. Shootout kicks are not goals of the
  match score: `score` stays the score after extra time.
- Shootout: kicks alternate, five each, ending early once one team can no longer
  catch up, then sudden death in pairs. A kick after it is decided is a 409.
- A group match may end level (winnerId null). A knockout match can only be
  finished once it has a winner (in play, extra time or the shootout).
- Forfeit: the team that forfeits loses 3-0; if the other team was already
  further ahead in a live match, that score stands.
- Group table: win 3 points, draw 1, loss 0. Ties broken by goal difference,
  goals scored, then the same three among the tied teams only (head-to-head),
  then fewer cards (yellow 1, red or second yellow 3), then team id, so ranks
  never tie.

Volleyball (FIVB rules)
- Lineup: exactly 6 starters and at most 8 on the bench (14 players at most).
- Best of five sets. Sets 1-4 go to 25, set 5 to 15, and a set is won only with
  a lead of 2. The match is decided once a team has won 3 sets; a point after
  that, or finishing before it, is a 409.
- Forfeit: the team that forfeits loses 0-3, each set counted 0-25.
- Group table: 3-0 or 3-1 win gives 3 points, 3-2 win 2, 2-3 loss 1, 0-3 or 1-3
  loss 0, a forfeit loss 0. Ranked by matches won, then points, then set ratio,
  then point ratio (won divided by lost; any wins over none lost is highest),
  then team id. Volleyball has no draws.

Taking back an event replays the remaining events from the start; when they no
longer follow the rules (a goal by a player whose substitution was taken back),
the delete is a 409 and changes nothing.
