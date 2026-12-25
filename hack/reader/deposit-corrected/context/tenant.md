---
kind: Actor
core: actor
name: tenant
standing: stated
links:
  - {to: deposit-back, as: wants}
  - {to: tenant-knows-their-rights, as: wants}
  - {to: describe-the-case, as: does}
  - {to: send-the-letter, as: does}
  - {to: no-lawyer-needed, as: wants}
  - {to: open-a-scheme-dispute, as: does}
  - {to: prepare-a-court-claim, as: does}
  - {to: file-the-claim, as: does}
  - {to: close-without-money, as: does}
  - {to: record-the-reply, as: does}
  - {to: decision-comes-in, as: does}
---
Tenant.
