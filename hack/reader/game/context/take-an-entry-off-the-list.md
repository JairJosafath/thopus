---
kind: Action
core: action
name: take-an-entry-off-the-list
standing: assumed
trigger: "someone asks by the contact address, or the host sees a name that shouldn't be there"
links:
  - {to: online-score-service, as: performed by}
  - {to: score-entry, as: changes, effect: "shown > erased"}
  - {to: high-score-list, as: changes, effect: sets order}
  - {to: nobody-stays-on-the-list-against-their-will, as: serves}
  - {to: anyone-who-opens-the-list, as: tells, when: that person asked for it}
---
Take an entry off the list.
