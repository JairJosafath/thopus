---
kind: Step
core: action
trigger: a deadline comes near
links:
  - {to: daily-jobs, as: performed by}
  - {to: deadline, as: reads}
  - {to: contact, as: reads}
  - {to: tenant, as: tells}
  - {to: know-your-rights, as: serves}
name: warn-before-a-deadline
---
An e-mail, a week before the last day.
