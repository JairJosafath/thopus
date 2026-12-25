---
kind: Step
core: action
trigger: every night
links:
  - {to: daily-jobs, as: performed by}
  - {to: case, as: changes, effect: removes it}
  - {to: forget-in-time, as: serves}
name: delete-old-cases
---
Everything about a case goes, six years after it closed.
