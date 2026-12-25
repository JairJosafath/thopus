---
kind: Action
core: action
name: show-the-high-score-list
standing: assumed
trigger: the player opens the list
links:
  - {to: browser-game, as: performed by}
  - {to: see-how-you-rank-against-others, as: serves}
  - {to: high-score-list, as: reads}
  - {to: player, as: tells}
  - {to: score-entry, as: reads}
  - {to: take-an-entry-off-the-list, as: leads to, when: someone sees an entry that should go and asks}
---
Show the high-score list.
