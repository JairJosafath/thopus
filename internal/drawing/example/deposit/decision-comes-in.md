---
kind: Step
core: action
links:
  - {to: tenant, as: tells}
  - {to: money-comes-back, as: leads to, when: "yes"}
  - {to: the-case-is-lost, as: leads to, when: "no"}
name: decision-comes-in
---
The scheme or the court decides.

| Detail | Says |
| --- | --- |
| message | decision |
| question | Did the tenant win? |
