---
kind: Rule
core: rule
name: rule-s-r5
standing: checked
about: [browser-game, online-score-service]
ok: "The game and /scores share one address, or the service's replies name the game's address as allowed"
no: "The service sits on another address and sends no CORS headers, so the browser blocks the list"
---
The game in the browser can read the score service only if the service shares the game's web address (origin) or allows that address (CORS).
Source: https://developer.mozilla.org/en-US/docs/Web/HTTP/Guides/CORS (read 2026-12-25).
