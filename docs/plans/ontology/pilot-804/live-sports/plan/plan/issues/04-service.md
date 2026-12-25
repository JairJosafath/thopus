---
title: Football knockouts, extra time and the shootout
labels: [kind/feature]
after: [3]
---
A football `knockout` match must end with a winner. Add the periods `extra_time`
and `shootout`, the winner of a football match, and the rule on finishing it, as
the `sport-rules` context note says.

## Acceptance criteria

- [ ] `extra_time` and `shootout` events in a `group` match are a `409`
- [ ] `extra_time` is allowed only when the score is level after the second half, and `shootout` only when it is level after extra time
- [ ] Shootout kicks have no `minute`, alternate between the teams, and don't change `score`
- [ ] The shootout is decided after five kicks each, or earlier once one team can't catch up, then by sudden death; a kick after that is a `409`
- [ ] A finished football match has `winnerId` set to the team with more goals, or the shootout's winner; a level group match has `winnerId` null
- [ ] Finishing a knockout match that has no winner yet is a `409`
- [ ] One more substitution is allowed in extra time
