# Troubleshooting

What to check when the install or the first app doesn't go as the guide
says. The other pages keep their own tables of reasons next to what they
set up: [Publish releases to GitHub](deploys.md#publish-releases-to-github)
for a Crew's publishing, [Ship each release to its
targets](deploys.md#ship-each-release-to-its-targets) for a deploy, and
[When a node goes away](operations.md#when-a-node-goes-away) for a node.

## When it doesn't work

| What you see | Why, and what to do |
| --- | --- |
| A pod in `ImagePullBackOff` | `kubectl describe pod` says why. From GHCR, the node can't reach `ghcr.io`, or `--version` names a release that isn't published. From a registry of your own, its pull secret is missing in that namespace or not named in `global.imagePullSecrets` and `manager.imagePullSecrets`; in a project namespace such as `webshop`, `kubectl -n webshop get project webshop -o jsonpath='{.status.conditions[?(@.type=="SecretsShared")].message}'` says whether the operator copied it. Fix it, then delete the pod. |
| `helm install` times out | Gitea's image is still pulling, or the seed failed and the runners wait for its Secret `gitea-runner`; `kubectl -n gitea get pods` and `kubectl -n gitea logs -l app.kubernetes.io/name=seed` say which. Then `helm upgrade` with the same settings. |
| GitProvider `gitea`'s `Events` condition stays `Registered`, not `Receiving`, after a Task's first push | Gitea's deliveries don't reach the operator, which keeps polling, so the factory works, only slower to react. With the release's Gitea, `kubectl -n gitea get configmap gitea-env -o jsonpath='{.data.GITEA__webhook__ALLOWED_HOST_LIST}'` must print the host of the manager's `--git-events-url`. A Gitea of your own needs `gitEvents.url`, its own allowed host list and `gitEvents.from` ([the chart's README](../../dist/chart/README.md#git-events)). |
| Container `orders-cli` not `Ready` | `kubectl -n webshop describe container orders-cli`: the condition's message says which template or GitProvider is missing. |
| The issue is labelled `status/needs-human` before any Task | The Crew rejected it and said why in a comment, such as a missing checklist; fix the body and label it `status/ready` again. |
| The Crew stays `Waiting` | `kubectl -n webshop get crew orders-cli -o yaml`: `status.conditions` says what it waits for, such as the Container. |
| A Brief stays `NeedsInput` | `kubectl -n webshop get brief webshop -o jsonpath='{.status.conditions[?(@.type=="NeedsInput")].message}'` (or its card in the UI) says what it waits for in one sentence, such as Secret `claude-credentials` missing ([step 2](../getting-started.md#2-the-agents-token)); it goes on within a minute of the fix. |
| The agent says it isn't logged in | Secret `thopus-system/claude-credentials` (or the project's own `webshop/claude-credentials`) is missing, empty ([step 2](../getting-started.md#2-the-agents-token)'s length check prints `0`), or its key isn't `CLAUDE_CODE_OAUTH_TOKEN`. |
