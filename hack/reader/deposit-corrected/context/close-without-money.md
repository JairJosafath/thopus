---
kind: Action
core: action
name: close-without-money
standing: assumed
trigger: the tenant stops or loses
links:
  - {to: case, as: changes, effect: "open, asked, disputed, in court > closed"}
  - {to: case-app, as: performed by}
  - {to: no-lawyer-needed, as: serves}
---
Close without money.
