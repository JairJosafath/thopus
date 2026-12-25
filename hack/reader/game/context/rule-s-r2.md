---
kind: Rule
core: rule
name: rule-s-r2
standing: assumed
about: [round, score-entry, put-a-score-on-the-list]
ok: "The reply is lost, the game sends again, and the list still holds one entry"
no: A double click on Send puts the same round on the list twice
---
A round gives no entry or one entry, never two: a score sent again with the same round id adds nothing.
Source: Our choice; plain adding requests repeat their effect: https://developer.mozilla.org/en-US/docs/Glossary/Idempotent (read 2026-12-25).
