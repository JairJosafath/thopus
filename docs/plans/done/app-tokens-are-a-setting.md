# Where an app's stored tokens go is a setting

**Goal:** Which stored token is used, and for which repository, team, project or account, is said by who may change the
project's settings, for every field that names a Secret. The behaviour is in [design.md](../../design.md), the bullet
"Where a stored token goes is a setting too". It follows [checks-are-a-setting.md](checks-are-a-setting.md).

## Decisions

Every field of the API that names a Secret was asked who writes it, and what the token is used for.

| Kind | Held together | Free |
| --- | --- | --- |
| Problem `spec.releases[]` | the part, the repository, the token | requests, `latest`, `tagPrefix`, `source` |
| Problem `spec.requestSources[]` | the name, the Secret, Linear's team, or Jira's site, cloud and project | `mode`, label, `close`, answers |
| Crew `spec.publishReleases` | the repository, the token | `latest`, `tagPrefix`, `source` |
| AlertSource | the Secret | the rest |
| TestEnvironment `aws`, `deviceFarm` | the Secret, the region and subnet or the project, the account | image, instance, pool, limits |

Git hosts, environments and chats have had this in `stored-tokens-keep-their-address`, and Agents in their own policy.

- **A policy of its own,** `tokens-go-where-settings-say`. The one on addresses compares one address of one object, and
  lets ServiceAccounts through for the seed; the one on approval rules is long already. This one compares lists: every
  entry the object gets must be one it had.
- **An entry is held whole.** A kept token beside another repository is as new as another token. The part or name is of
  it too, so an entry doesn't move to another part.
- **Nobody is excepted by name.** The operator has `use` on settings, which it needs to copy a Problem's entry to its
  Crew. Nothing that the chart or the seed installs writes these fields.
- **It is the sixth probe** of the settings grant, on a TestEnvironment, the one kind of the four that no other policy
  holds: the API server's refusal names one policy.
- **The page of a crew** shows the repository and the token read only to who may only act, with who may change them, and
  offers the rest. The server asks both rights before it writes a new place, so that a refusal is in words. Where nobody
  signs in, both are read only.
- **The next field.** `TestEverySecretAFieldNamesIsHeld` walks the API's types and fails on a field that names a Secret
  and isn't in its list, which says what holds each.

## Done when

- The envtest container "Where a stored token goes, by who may change settings" passes, with `TestEverySecretAFieldNamesIsHeld`.
- The chart's copy of the policy equals `config/policy/` (`test/chart`).
- The UI's tests pass, `ui/test/crew.e2e.mjs` among them.

Evidence: [app-tokens-are-a-setting.txt](../../screenshots/app-tokens-are-a-setting.txt).
