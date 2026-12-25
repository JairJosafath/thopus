---
kind: Action
core: action
name: send-the-letter
standing: assumed
links:
  - {to: deposit-back, as: serves}
  - {to: landlord-replies, as: leads to}
  - {to: letter, as: changes, effect: "draft > sent"}
  - {to: case, as: changes, effect: "open > asked"}
  - {to: letter-writer, as: performed by}
  - {to: no-reply-in-time, as: leads to}
  - {to: contact, as: reads}
---
Send the letter.
