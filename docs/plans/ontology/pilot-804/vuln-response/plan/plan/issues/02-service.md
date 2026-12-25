---
title: Serve known vulnerabilities and compare versions
labels: [kind/feature]
after: [1]
---
Add `PUT/GET /vulnerabilities/{vulnId}` as the `service-interface` context fixes them, and the
version handling the threats and the upgrade plan rely on.

Versions are whole numbers with dots, optionally ending in `-` and a whole number (`2.10.1`,
`5.1.0-3`), compared number by number from the left (`1.10.0` > `1.9.0`, `5.1.0-3` > `5.1.0-2`,
`5.1.0-1` > `5.1.0`). Write one module that parses and compares them and says whether a version
lies in an `affected` range (`introduced <= v < fixed`, or `introduced <= v` when `fixed` is null).

## Acceptance criteria

- [ ] `PUT /vulnerabilities/{vulnId}` creates or replaces a vulnerability and answers `200` with it, `id` from the path; `GET` returns it, and an unknown id is `404`
- [ ] `cvssScore` outside 0..10, `epss` outside 0..1, a missing field (including a null-able one left out), a wrong type or an empty `title` answers `422` and stores nothing
- [ ] An `affected` entry whose `introduced` or non-null `fixed` is not a valid version answers `422`
- [ ] The same package may appear more than once in `affected`, and is kept as sent
- [ ] Unit tests show `1.10.0` > `1.9.0`, `5.1.0-3` > `5.1.0-2`, `5.1.0-1` > `5.1.0`, and range membership at both bounds and with `fixed` null
