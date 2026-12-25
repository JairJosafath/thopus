---
kind: Action
core: action
name: check-a-sent-score
standing: assumed
trigger: the game sends a score
links:
  - {to: online-score-service, as: performed by}
  - {to: round, as: reads}
  - {to: player, as: tells, when: the score is refused}
  - {to: put-a-score-on-the-list, as: leads to, when: the score is possible}
---
Check a sent score.
