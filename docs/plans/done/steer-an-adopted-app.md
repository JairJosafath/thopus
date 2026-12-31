# Steer an app from a repository, and paste a release's token

**Goal:** what [everyday settings in the UI](everyday-settings-in-the-ui.md) left (#1046). An app made from a repository
you have is paused and gets its limits on its own page. An app's releases go to GitHub with a token pasted there.

## What was so

| Part | Found |
| --- | --- |
| Pause, budget per day, limit per attempt, parallel work of an app from a repository | The operator carried all four to its crew, also later. Only the page hid them |
| The token of *Releases published to GitHub* | A person had to make a Secret first, and type its name |
| *Stop publishing* | Took the entry from the app, and its crew went on publishing |

## What I chose, and why

- **The page shows only what holds.** No autopilot and no releases on GitHub for an app without a planner: the operator
  does nothing with either. Nothing at all while the app has no part.
- **The token takes the way of Linear's and Jira's key:** the same store, the same two rights, the same tests. What both
  share is in `ui/settings-app.mjs`.
- **The operator looks at the address too.** A token stored for one address is sent to no other, whoever wrote the entry.
- **To stop is to stop.** The server takes the target from the crew first. The operator's rule, that a crew keeps its
  target when an entry goes, stays: a person who edits files may rely on it.
- **Whose issues are requests** stays with who may act on the apps, as before.

## Steps

1. An envtest spec for the four settings; the rule on the address with its table and two specs.
2. The page of an app from a repository.
3. `ui/settings-releases.mjs` and the panel *Releases on GitHub*.
4. The design and the guides.

## Done when

- Nothing starts while the app is paused, and nothing new once its day's budget is spent: a spec shows both.
- The token is in no answer, log, address or storage: `ui/test/settings-releases.test.mjs` and
  `ui/test/releases.e2e.mjs`.
- No guide sends anybody elsewhere for these.

**Evidence:** [1046-steer-an-adopted-app.txt](../../screenshots/1046-steer-an-adopted-app.txt).

## Left

- The crew's own page still asks for a Secret's name in its older form for publishing.
- Releases on GitHub for an app from a repository. An environment does that today.
