---
kind: Step
core: action
links:
  - {to: case-app, as: performed by}
  - {to: contact, as: reads}
  - {to: letter, as: changes, effect: sets the date}
  - {to: case, as: changes, effect: open > asked}
  - {to: landlord, as: tells}
  - {to: get-the-deposit-back, as: serves}
  - {to: landlord-replies, as: leads to}
  - {to: no-reply-in-time, as: leads to, time: the reply-by date}
name: send-the-letter
---
The tenant reads the letter and sends it.

| Detail | Says |
| --- | --- |
| message | letter |
