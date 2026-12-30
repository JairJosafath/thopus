# thopus on Amazon EKS

`eks.sh` makes an EKS cluster in `eu-west-1`, installs thopus and Argo CD on it, and takes it all away
again. **It has never been run**: the files were checked offline only. The plan, the costs and the risks are in
[docs/plans/eks-first-run.md](../../docs/plans/eks-first-run.md).

| File | What |
| --- | --- |
| `eks.sh`, `eks_test.sh` | every step, and its test on faked tools |
| `cluster.yaml`, `storageclass.yaml` | the cluster for eksctl, and its disks |
| `values.yaml` | thopus's chart |
| `ecr-login.yaml`, `image-runner.yaml`, `deploy-target.yaml` | from a release to an image in ECR to Argo CD |
| `chat.yaml`, `load-balancer.yaml` | Slack, and the app's address |
| `hello.yaml`, `factcheck.yaml` | the small app that tries the image route, and the fact checker |
| `iam-read-only.json`, `iam-setup.json` | the AWS rights `check` needs, and those of the whole setup |

No file holds a secret, an account number or an email address. The script reads the account number from AWS
when it runs.

Wait for the fixes of [#914](https://github.com/JairJosafath/thopus/issues/914) and
[#904](https://github.com/JairJosafath/thopus/issues/904), then give their release as `VERSION`. Without the first,
agents very likely never start; without the second, the browser extension is released without its files.

## Before you start

- Sign in to AWS as an IAM user or role, **not as the root user**. Whoever runs `up` administers the cluster.
- Use [CloudShell](https://eu-west-1.console.aws.amazon.com/cloudshell), or your own computer with `aws`,
  `kubectl` and bash 4 or later. CloudShell closes after 20 to 30 minutes without a key press, and `up` takes
  about that long: press Enter now and then.
- The UI and Gitea have no public address. To open them you need `kubectl` on your own computer.

```bash
git clone --branch claude/pensive-fermi-ws9icg https://github.com/JairJosafath/thopus && cd thopus
deploy/eks/eks.sh tools
```

`tools` is for Linux on amd64, as in CloudShell. On a Mac: `brew install bash eksctl helm`.

## Run it

| Step | You then see |
| --- | --- |
| `eks.sh check` | your identity, each limit above what this adds, and what the account already has. Changes nothing |
| `eks.sh budget` | two alerts by email: $20 a day and $150 a month, for the whole account |
| `eks.sh up` | two nodes `Ready` in `eu-west-1a`. **From here it costs money** |
| `eks.sh install` | no pod that isn't running; `ecr-push` with a `registryPassword` of some length |
| [the Claude Secret](#the-claude-credential) | `CLAUDE_CODE_OAUTH_TOKEN` and its length |
| [Slack](#slack), then `SLACK_ID=U… eks.sh chat` | the Chat `Ready`, six channels |
| `eks.sh status` | `FenceEnforced=True` |

For another cluster, set `CLUSTER` on each command. The live one:

```bash
export CLUSTER=thopus-live TIER=production MONTHLY_USD=600
```

If `up` fails halfway, `eks.sh down` removes what is there.

## The Claude credential

On your own computer, `claude setup-token` prints a token. In CloudShell, once `install` is done:

```bash
aws eks update-kubeconfig --region eu-west-1 --name thopus-trial
printf 'Claude token: '; read -rs CLAUDE_TOKEN; echo
[ -n "$CLAUDE_TOKEN" ] && printf '%s' "$CLAUDE_TOKEN" | kubectl -n thopus-system create secret generic claude-credentials \
  --from-file=CLAUDE_CODE_OAUTH_TOKEN=/dev/stdin
unset CLAUDE_TOKEN
```

The prompt hides what you paste, and the token is on no command line and in no history. For an API key,
write `ANTHROPIC_API_KEY` in place of `CLAUDE_CODE_OAUTH_TOKEN`.

## Slack

1. Make a workspace at [slack.com/get-started](https://slack.com/get-started#/createnew), for this alone.
2. At [api.slack.com/apps](https://api.slack.com/apps): *Create New App*, *From a manifest*, your workspace, and paste:

   ```yaml
   display_information:
     name: thopus
   features:
     bot_user:
       display_name: thopus
   oauth_config:
     scopes:
       bot: [groups:write, groups:read, groups:history, chat:write, reactions:write]
   settings:
     event_subscriptions:
       bot_events: [message.groups]
     socket_mode_enabled: true
     token_rotation_enabled: false
   ```

3. *Basic Information*, *App-Level Tokens*: make one with the scope `connections:write`. It starts with `xapp-`.
4. *Install App*: install it. The *Bot User OAuth Token* starts with `xoxb-`.
5. In Slack, open your profile, *⋮*, *Copy member ID*. It is no secret.

Store both tokens, then make the channels:

```bash
printf 'Bot token: '; read -rs BOT_TOKEN; echo
printf 'App token: '; read -rs APP_TOKEN; echo
[ -n "$BOT_TOKEN" ] && [ -n "$APP_TOKEN" ] && printf 'botToken=%s\nappToken=%s\n' "$BOT_TOKEN" "$APP_TOKEN" |
  kubectl -n factcheck create secret generic slack-bot --from-env-file=/dev/stdin
unset BOT_TOKEN APP_TOKEN
SLACK_ID=U0123ABCD deploy/eks/eks.sh chat
```

The channels start with `factcheck-`, and that can't change later. [Slack and Matrix](../../docs/guides/matrix.md)
says what you can type in each.

## Check that the Secrets exist

`eks.sh status` shows each key and the length of its value, never the value. It says `missing` for a Secret
that isn't there.

## Try the image route, then build the app

```bash
kubectl apply -f <(sed 's/${PROJECT}/factcheck/' deploy/eks/hello.yaml)
kubectl -n factcheck get units --watch
kubectl -n factcheck patch unit hello-page --type merge -p '{"spec":{"deploy":[{"target":"eks"}]}}'
```

Take the name from the second command if the planner chose another one. After the first release, make its ECR
repository. thopus tries the copy again by itself:

```bash
deploy/eks/eks.sh repositories
kubectl -n factcheck-apps get pods
kubectl -n factcheck-apps get pods -o jsonpath='{.items[*].spec.containers[*].image}'
```

The image's name starts with your ECR registry. Then pause `hello` and apply the fact checker the same way:

```bash
kubectl -n factcheck patch problem hello --type merge -p '{"spec":{"paused":true}}'
kubectl apply -f <(sed 's/${PROJECT}/factcheck/' deploy/eks/factcheck.yaml)
```

Each deployed part needs the `patch unit` once, and `eks.sh repositories` after its first release. The API
needs two things more, with `factcheck-api` as its name here:

- **Its database password**, made in the cluster and shown to nobody:

  ```bash
  head -c 24 /dev/urandom | base64 | tr -d '\n' | kubectl -n factcheck-apps create secret generic \
    factcheck-api-postgres --from-file=password=/dev/stdin
  ```

- **Who may call it.** Until `OIDC_ISSUER` and `OIDC_AUDIENCE` are real, every route but the health checks
  answers 503. They are in the repository, in `deploy/k8s/auth.yaml`, so ask for the change: "Accept tokens of
  issuer … for audience …".

## Open the UI, Gitea and the app

On your own computer, after `aws eks update-kubeconfig`:

```bash
kubectl -n thopus-system port-forward svc/thopus-ui 8080
kubectl -n gitea port-forward svc/gitea 3000:3000
```

The app gets the only load balancer, open to one address while it is on trial:

```bash
ALLOW_FROM="$(curl -s https://checkip.amazonaws.com)/32" deploy/eks/eks.sh expose factcheck-api
```

Run that on the computer that will use the app: CloudShell has an address of its own. It is plain HTTP. HTTPS
needs a domain of yours and a certificate in AWS Certificate Manager; add both annotations to
`load-balancer.yaml` with port 443:
`service.beta.kubernetes.io/aws-load-balancer-ssl-cert` and `…-ssl-ports`.

## Take it away

> [!CAUTION]
> `down` deletes every repository, issue, image and database in the cluster. [Back up](../../docs/operate/backup.md) what you want to keep first.

```bash
deploy/eks/eks.sh down
deploy/eks/eks.sh leftovers
```

A cluster delete alone leaves these, and they go on costing money, so `down` takes them first or after:

| Left behind | What `down` does |
| --- | --- |
| Disks of Gitea, PostgreSQL and the agents | deletes their namespaces first, and stops if a disk stays |
| Load balancers | deletes their Services first, and stops if one stays |
| ECR repositories and images | deletes those below the cluster's name |
| Log groups `/aws/eks/…` | nothing: control-plane logs are off, so there should be none. `leftovers` lists them |
| The two cost alerts | nothing: keep them until a bill without the cluster came in |

`leftovers` changes nothing. Run it again the next day. Outside AWS, revoke the Claude token and delete the Slack app.
