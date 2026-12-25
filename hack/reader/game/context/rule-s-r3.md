---
kind: Rule
core: rule
name: rule-s-r3
standing: checked
about: [play-a-round]
ok: A round moves equally fast on a 60 Hz and a 144 Hz screen
no: "The game moves one step per frame, so it runs faster on a 144 Hz screen"
---
Game speed follows elapsed time, not the number of screen frames, so scores from different screens compare.
Source: https://developer.mozilla.org/en-US/docs/Web/API/Window/requestAnimationFrame (read 2026-12-25).
