# What ends, ends everywhere

Written and built 2026-12-30.

## Goal

A deleted or moved Unit's agents lose their access on the Git host, and a Chat on another server invites and
connects only what belongs to that server.

## Decisions

1. **A finalizer, `factory.thopus.io/unit-agents`, as for outside accounts and a Problem's bot.** It goes on before the first
   access is given. A Unit that never had a run has none, and goes at once.
2. **A deletion never waits for good:** ten minutes for a host that fails, none without a GitProvider or in a namespace
   that is terminating. Then an Event `AgentAccessLeft` names the account. The times are the ones an outside account has.
3. **No access for a Unit that is leaving.** The operator reads the Unit live before and after it gives the access, and
   takes it back if the Unit was deleted or moved in between, so a run that starts at that moment leaves nothing.
4. **A move ends it in the old repository** before the status names the new one. GitHub and GitLab give a token for one
   repository, so the Secret there says which, and the next run gets another. On Gitea the operator asks the host.
5. **Whose access it is comes first.** A Unit in a folder now claims its account as any other Unit does, so two holders never have
   one between them. An access that a Problem's planner has under the same name stays. On hosts without
   accounts, so does that of a Unit with the same agent name in the same repository.
6. **A deleted Agent ends nothing on the Git host.** The account is the Unit's, and its other Agents work as it. An
   Agent outside the cluster has an account of its own, whose access already ends (#308).
7. **The operator keeps the server of each Chat entry too,** in `status.people`. It can't read thopus-chat's ConfigMap,
   which is thopus-chat's own. Both use one digest and one name of a server, in `internal/model/chat_server.go`.
8. **An entry the operator has no record of** is of the server the Chat was last on. Where the Chat names its `homeserver` it
   is of the present one: the admission policy lets no entry stay through that change.
9. **On Slack the workspace is part of the server,** by the ID that `auth.test` gives. thopus-chat waits while the operator's status
   has another workspace than its token.
10. **A Secret may name its homeserver.** Nothing in a Matrix token says whose it is, and asking a server would send
    it. So the one who writes the Secret can say it, and then a token waits for its address.

## Done when

The specs of `internal/controller/unit_agents_test.go` and the tests in `chat_server_unit_test.go`,
`internal/chatbot/bot_workspace_test.go` and `internal/model/chat_server_test.go` pass.

## Left

- A `gitProviderRef` that changes: the access on the host before it isn't looked for.
- The page *Chat* doesn't write the Secret's `homeserver` yet.
