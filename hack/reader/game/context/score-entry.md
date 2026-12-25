---
kind: Thing
core: thing
name: score-entry
standing: assumed
states: [shown, erased]
links:
  - {to: online-score-service, as: kept by}
---
Score entry.
Holds: round id, player name, points, date.
About a person.
Kept: while it is among the ten best; erased for good when it drops out or someone asks.
