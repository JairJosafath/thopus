---
kind: Action
core: action
name: pause-the-round
standing: assumed
trigger: the tab is hidden while a round is running
links:
  - {to: browser-game, as: performed by}
  - {to: round, as: changes, effect: "running > paused"}
  - {to: play-a-round, as: leads to, when: the player chooses to go on}
---
Pause the round.
