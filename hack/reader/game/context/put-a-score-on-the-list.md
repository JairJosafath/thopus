---
kind: Action
core: action
name: put-a-score-on-the-list
standing: assumed
trigger: "after a round, the player types a name and presses to put the score on the list"
links:
  - {to: online-score-service, as: performed by}
  - {to: round, as: reads}
  - {to: score-entry, as: changes, effect: makes it}
  - {to: see-how-you-rank-against-others, as: serves}
  - {to: show-the-high-score-list, as: leads to}
  - {to: high-score-list, as: changes, effect: sets order}
  - {to: player, as: tells}
  - {to: score-entry, as: changes, effect: "shown > erased", when: a better score pushes it out of the ten}
---
Put a score on the list.
