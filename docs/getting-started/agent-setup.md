# Instructions for the agent that sets up thopus

You are an AI agent, and a person asked you to set up thopus for them. Read
this whole page before you run anything. It installs one release:

```bash
VERSION=0.33.2
```

This page is `docs/getting-started/agent-setup.md` of
<https://github.com/JairJosafath/thopus>. The docs for people are in `docs/`
there. Commands are for bash. Write variables such as `$VERSION` out if your
shell forgets them between commands.

## 1. Rules

These come before every later step.

1. **Look first.** Until the person says yes to your plan (step 3), run only
   commands that change nothing.
2. **Ask again** before you touch a cluster you did not make, and before you
   delete anything. One yes covers one action.
3. **Keys are not yours.** Never ask for, look for, use, repeat or store a
   token, key or password. Never set `THOPUS_MODEL_KEY`, and never print a
   Secret's value. If the person pastes a key, don't use it: say so, and advise
   them to revoke it, since it is now in this chat.
4. **Leave their setup alone.** Don't change their `~/.kube/config` or current
   context. No `sudo`, no installs and no Docker settings without asking.
5. **Don't improvise.** If a step fails, stop, show the real error and suggest
   one next step. Don't stop programs or remove clusters to make room.
6. **Work in a new, empty folder outside any Git repository**, such as
   `~/thopus-setup`. If your own instructions come from a clone of thopus and
   forbid you to touch a cluster, obey them: ask the person to start you in an
   empty folder.
7. This must be the person's own machine. If you run in a cloud sandbox or a
   remote container, say so and stop.

## 2. Check the machine

If the person named a cluster of their own, go to [step 7](#7-a-cluster-the-person-owns).
Otherwise do the trial: a new cluster in Docker on this machine. Run:

```bash
uname -sm
docker info --format '{{.Name}}: {{.NCPU}} CPUs, {{.MemTotal}} bytes, {{.OperatingSystem}}'
docker context show
docker ps -a --filter label=io.x-k8s.kind.cluster --format '{{.Label "io.x-k8s.kind.cluster"}}: {{.Status}}'
ls -d ~/.thopus
free -h || vm_stat
df -h ~
(exec 3<>/dev/tcp/127.0.0.1/8080) 2>/dev/null && echo "8080 taken" || echo "8080 free"
```

| What you find | What to do |
| --- | --- |
| Not Linux or macOS, or not amd64 or arm64 | Stop. On Windows it runs inside WSL. |
| No `docker`, or `docker info` fails | Stop. Ask the person to install or start Docker. |
| Docker is on another machine (its name or context says so) | Stop and ask. The cluster would run there. |
| Under 4 CPUs, or under 8 GiB of memory free | Say so in the plan. It may be slow or fail; the person decides. |
| Under 15 GB of disk free | Say so in the plan. The images are about 2.5 GB to download, and larger unpacked. |
| Port 8080 taken | Leave its owner alone. Check 8090, 8091 and so on the same way, and use the first free one as `THOPUS_UI_PORT`. |
| A Kind cluster `thopus-quickstart`, or `~/.thopus`, exists | It is an earlier setup of theirs. Ask: keep it and stop here, or make a second one beside it with other names (below). Don't run the script on it: that would change it. |
| Other Kind clusters | Leave them alone. Their memory is not free. |

A second setup needs both names on **every** run of the script, `--status`,
`--key` and `--down` included:
`THOPUS_CLUSTER_NAME=thopus-second THOPUS_HOME=~/.thopus-second`. Check that
neither exists. The same goes for `THOPUS_UI_PORT`. Where a command below says
`~/.thopus` or 8080, use yours.

## 3. Show one plan and wait for a yes

In a few lines, say:

- what you found, and anything from the table;
- what you will make: a Kind cluster `thopus-quickstart` in Docker with thopus,
  Gitea (a Git host) and CI in it, a small example app, and a port-forward for
  the web page;
- what you will download: the release's script, about 2.5 GB of images, and
  `kind`, `kubectl` and `helm` if they are missing;
- where files go: this folder and `~/.thopus`. Their other clusters and their
  `~/.kube/config` stay as they are;
- that it needs no key and spends nothing, takes about 4 minutes to an hour,
  and that `bash quickstart.sh --down` removes it.

Then wait. No answer is not a yes.

## 4. Run the trial

Download the script of this release:

```bash
curl -fsSLO "https://github.com/JairJosafath/thopus/releases/download/v$VERSION/quickstart.sh"
```

If `gh` is installed and signed in, check where it comes from. If this fails
after a sign-in, stop:

```bash
gh attestation verify quickstart.sh --repo JairJosafath/thopus
```

Run it in the background, since it can take longer than one command may.
Taking the key's variables out keeps it on the free stand-in:

```bash
THOPUS_UI_PORT=8080 nohup bash -c 'env -u THOPUS_MODEL_KEY -u GHCR_USER -u GHCR_TOKEN bash quickstart.sh; echo "exit code $?"' >quickstart.log 2>&1 </dev/null &
```

Look every minute or so, and tell the person each new step:

```bash
grep -E '^(==>|quickstart:|exit code)' quickstart.log
```

It waits up to 15 minutes for the install, 20 for the plan and 20 for the first
merge. Quiet is not failure: it has ended when `exit code` appears. Never start
a second one while the first runs.

If the code is not 0, show `tail -n 20 quickstart.log` and the output of
`bash quickstart.sh --status`, and stop. After the cause is fixed, the same
command is safe to run again: it goes on with the cluster it made.

## 5. Prove it

Don't trust the exit code alone. `kubectl` is on the `PATH` or in
`~/.thopus/bin`:

```bash
kubectl --kubeconfig ~/.thopus/kubeconfig -n webshop get tasks -o wide
kubectl --kubeconfig ~/.thopus/kubeconfig -n thopus-system get pods
kubectl --kubeconfig ~/.thopus/kubeconfig -n gitea get pods
curl -fsS http://localhost:8080/healthz
```

It works when a Task of kind `Implement` is `Merged`, every pod is `Running`
and ready or `Completed`, and the last command prints `ok`. If only the last
one fails, see `~/.thopus/ui-forward.log`: the port-forward stopped or the port
was taken. Running the script again starts it.

## 6. Report

Tell the person, in this order:

- **Installed:** thopus `$VERSION`, and where.
- **Proof:** the merged Task's name, the pods, and the address,
  `http://localhost:8080/`.
- **What you did,** and what you left alone.
- **Real agents, if they want them.** They run this in their own terminal, not
  through you; it asks for a Claude token or an Anthropic API key and spends
  from that account. Give it with the folder and any names and port you set:
  `cd FOLDER && THOPUS_WAIT_MINUTES=45 bash quickstart.sh --key`
- **Remove it:** `bash quickstart.sh --down` in that folder. It deletes the
  cluster and every repository in it without asking.
- **Read next:**
  <https://github.com/JairJosafath/thopus/blob/main/docs/getting-started/problems.md>

If they ask you to remove it, say what goes and get a yes. Run `--down`, then
ask separately before you delete `~/.thopus` and this folder.

## 7. A cluster the person owns

One install is one trust domain: whoever may create a Problem in it can have it
run code. **Never use a shared or production cluster.** If it may be one, stop.

List the clusters, ask which one, and name it in every command, here as
`$CONTEXT`:

```bash
kubectl config get-contexts
kubectl --context "$CONTEXT" version
kubectl --context "$CONTEXT" get nodes,storageclass
kubectl --context "$CONTEXT" auth can-i '*' '*' --all-namespaces
kubectl --context "$CONTEXT" get namespaces thopus-system gitea webshop agent-sandbox-system
kubectl --context "$CONTEXT" get crd sandboxes.agents.x-k8s.io
helm version --short
helm --kube-context "$CONTEXT" list --all-namespaces
```

Go on only with Kubernetes 1.30 or later, `helm` 3.8 or later, a default
StorageClass, about 4 CPUs and 8 GiB free, and a `yes` from `can-i`. "Not
found" is what you want for the namespaces and the CRD. If one exists, or thopus
is installed, stop and show it: this page doesn't upgrade or share.

Show the commands below with the context's name in them, and get a yes that
names that cluster. Then run them one by one, the last in the background:

```bash
kubectl --context "$CONTEXT" apply -f https://github.com/kubernetes-sigs/agent-sandbox/releases/download/v1.0.4/sandbox.yaml
kubectl --context "$CONTEXT" -n agent-sandbox-system patch deployment agent-sandbox-controller --type=json -p '[{"op":"replace","path":"/spec/template/spec/containers/0/args/0","value":"--leader-elect=false"}]'
kubectl --context "$CONTEXT" create namespace thopus-system
kubectl --context "$CONTEXT" create namespace gitea
helm --kube-context "$CONTEXT" install thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" -n thopus-system --wait --timeout 10m --set gitea.createNamespace=false --set 'gitea.projects={webshop}'
```

Prove it with the stand-in, which needs no key. Wait up to 20 minutes for the
Problem to be `Planned`, and 20 more for a Task to be `Merged`:

```bash
kubectl --context "$CONTEXT" apply -f "https://raw.githubusercontent.com/JairJosafath/thopus/v$VERSION/config/samples/problem/stand-in.yaml"
kubectl --context "$CONTEXT" -n webshop get problems,tasks
```

Check the pods as in step 5. Report as in step 6, with these differences:

- **Web page:** `kubectl --context "$CONTEXT" -n thopus-system port-forward svc/thopus-ui 8080:8080`
- **Real agents:** the person follows "2. The agents' token" of
  <https://github.com/JairJosafath/thopus/blob/main/docs/getting-started.md>
  in their own terminal, with `--context` in its commands.
- **Remove it,** each after a yes: `delete problems --all` in namespace
  `webshop`, while thopus still runs, then
  `helm --kube-context "$CONTEXT" uninstall thopus -n thopus-system`. This keeps
  the namespaces `webshop` and `gitea` with every repository, the CRDs and
  Agent Sandbox. Ask about each before you delete it.
