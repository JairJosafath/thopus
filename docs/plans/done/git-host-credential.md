# A Git host says when its token is refused

Issue [#981](https://github.com/JairJosafath/thopus/issues/981).

## Goal

A GitProvider whose token the host refuses says so in its status and in Settings, with what to do, and stops
saying it when the token is good again. A host that is down is not reported as a refused token.

## Decisions

1. **A condition `CredentialsValid`,** as a TestEnvironment's, with its reasons: `Valid`, `SecretMissing`,
   `SecretIncomplete`, `CredentialRefused`. GitHub adds `GitHubAppRefused`: the token works and the agents' App
   doesn't, which another key of the Secret fixes. No `Ready`: a GitProvider has none, and nothing may start to
   wait for this.
2. **The port asks.** `GitHost.CheckCredential` always asks the host. `Login` doesn't: Gitea's gives the Secret's
   username back, so a refused token went unnoticed even in the log.
3. **Only a 401 is a refusal** (for the App a 404 too: no App has that id). Hosts answer 403 for a missing scope, a
   rate limit and a blocked account alike, and a Gitea token without `read:user` works for all else. So a 403
   changes no verdict, like a 5xx, a 429, a timeout or a page that is no answer.
4. **The Secret is read each minute, the host asked every ten,** or at once when the Secret's `resourceVersion`
   changed, as a DeployTarget's. The operator has `get` on Secrets, and still no `list` or `watch`.
5. **No text of the host's in the condition.** It holds thopus's own words. A log line has the error on one line,
   cut, with the token taken out.
6. **No new field.** The CRDs stay as they are.

## Steps

1. The port, the three adapters, the fake and the contract suite. Done.
2. The reconciler, its tests and the docs. Done.
3. The words in Settings' *Git hosts* (`gitHostState`, from
   [#980](https://github.com/JairJosafath/thopus/pull/980)). Done.

## How we know it is done

`TestARefusedTokenShowsAndGoesAgain981` replaces a good token by a refused one and back.
`TestAHostThatIsDownChangesNoVerdict981` holds the verdict while the host is down. Each adapter's
`TestCheckCredentialTellsARefusalFromAFailure981` runs a 401, a 403, a 429, 5xx and no host. `make test-gitea` asks
a real Gitea.
