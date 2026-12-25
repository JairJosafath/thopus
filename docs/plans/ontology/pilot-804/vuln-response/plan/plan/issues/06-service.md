---
title: Walk through the service end to end in the README
labels: [kind/docs, kind/test]
after: [4, 5]
---
Show an engineer the whole flow: two or three assets wired by network records, a few
vulnerabilities, scans, and what comes back. One end-to-end test runs the same story, so the
README's sample stays true.

## Acceptance criteria

- [ ] An end-to-end test starts from an empty `$DATA_DIR`, puts assets, network records and vulnerabilities, posts scans, and checks the threats' order, statuses and an asset's plan
- [ ] The README has the same story as `curl` calls with the service's real answers in code blocks
- [ ] The README explains in plain words how threats are opened, closed and ranked, and how a target version is picked
