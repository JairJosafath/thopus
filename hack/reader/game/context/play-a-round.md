---
kind: Action
core: action
name: play-a-round
standing: assumed
trigger: the player starts a round
links:
  - {to: browser-game, as: performed by}
  - {to: have-a-bit-of-fun, as: serves}
  - {to: round, as: changes, effect: makes it}
  - {to: check-a-sent-score, as: leads to, when: the round is over and the player chooses to go on the list}
  - {to: round, as: changes, effect: "running > over"}
  - {to: round, as: changes, effect: sets points}
  - {to: round, as: changes, effect: "paused > running", when: the player chooses to go on}
  - {to: pause-the-round, as: leads to, when: the tab is hidden}
---
Play a round.
