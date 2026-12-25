---
kind: Thing
core: thing
name: round
standing: assumed
states: [running, paused, over]
links:
  - {to: browser-game, as: kept by}
  - {to: score-entry, as: relates, verb: yields, affects: from, when: the player puts it on the list}
---
Round.
Holds: round id, points.
