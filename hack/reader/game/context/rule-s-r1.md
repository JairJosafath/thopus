---
kind: Rule
core: rule
name: rule-s-r1
standing: checked
about: [check-a-sent-score, browser-game, online-score-service]
ok: "A score sent by a script, above the most a round can give, is refused by the service"
no: The game hides the send button for impossible scores and the service stores whatever arrives
---
The service checks every score itself, whatever the game in the browser already checked, because players can change that game.
Source: https://cwe.mitre.org/data/definitions/602.html (read 2026-12-25).
