# Instructions for the agent that sets up thopus

Set up thopus for the person who asked. Read this whole page first. It installs
one release:

```bash
VERSION=0.33.2
```

Commands are for bash. If your shell forgets variables or its folder, write
`$VERSION` out and start each command with `cd FOLDER &&`.

## 1. Rules

1. **Look first.** Until the person says yes to your plan (step 3), run only
   commands that change nothing.
2. **Ask again** before you touch a cluster you did not make, and before you
   delete anything. One yes covers only what you showed.
3. **Keys are not yours.** Never ask for, look for, use, repeat or store a
   token, key or password, or print a Secret's value. If the person pastes one,
   don't use it: advise them to revoke it.
4. **Leave their setup alone.** Don't change their `~/.kube/config` or current
   context. No `sudo`, no installs and no Docker settings without asking.
5. **Don't improvise.** If a step fails, stop, show the error and suggest one
   next step. Don't stop programs or remove clusters to make room.
6. **Work in a new, empty folder outside any Git repository**, such as
   `~/thopus-setup`. If your own instructions forbid you to touch a
   cluster, obey them: ask the person to start you in an empty folder.
7. If this is a cloud sandbox or a remote container, not the person's own
   machine, say so and stop.

## 2. Check the machine

If the person named a cluster of their own, go to [step 7](#7-a-cluster-the-person-owns).
Otherwise do the trial, a new cluster in Docker here. Run:

```bash
uname -sm
docker info --format '{{.Name}}: {{.NCPU}} CPUs, {{.MemTotal}} bytes, {{.OperatingSystem}}'
docker context inspect --format '{{.Endpoints.docker.Host}}'
docker ps -a --filter label=io.x-k8s.kind.cluster --format '{{.Label "io.x-k8s.kind.cluster"}}: {{.Status}}'
ls ~/.thopus
kind version; helm version --short
free -h || vm_stat
df -h ~
bash -c '(exec 3<>/dev/tcp/localhost/8080) 2>/dev/null && echo "8080 taken" || echo "8080 free"'
```

| What you find | What to do |
| --- | --- |
| Not Linux or macOS | Stop. On Windows, ask the person to start you inside WSL. |
| macOS or WSL | Say in the plan that the runs on record are on Linux. |
| `arm64` or `aarch64` | Install 0.34.0 or later: earlier images are for amd64 only. Say in the plan that no run on arm64 is on record. |
| No `docker`, or `docker info` fails | Stop, and say why. |
| Docker's address is `tcp://` or `ssh://` to another machine | Stop. The script can't reach a cluster there. |
| `kind` before 0.24 or `helm` before 3.8 | Stop: the script would use it. None is fine: it downloads its own. |
| Under 4 CPUs or 8 GiB in `docker info`, 8 GiB of free memory or 15 GB of free disk | Say in the plan that it may be slow or fail. |
| Port 8080 taken | Check 8090 and up, and use a free one as `THOPUS_UI_PORT`. |
| A Kind cluster `thopus-quickstart`, or `~/.thopus/kubeconfig`, exists | If `quickstart.log` in your folder shows that you made it, go on at step 4. Else it is theirs: don't run the script on it. Ask: stop here, or make a second one (below). |

A second setup has names of its own, such as `thopus-second` and
`~/.thopus-second`; check that neither exists. Put the names and the port in
front of **every** run of the script, `--status`, `--key` and `--down`
included, and use them wherever this page says `~/.thopus` or 8080.

## 3. Show one plan and wait for a yes

Say briefly:

- what you found;
- what you will make: a Kind cluster `thopus-quickstart` in Docker with thopus,
  Gitea (a Git host), CI and a small example app, and a port-forward for the
  web page;
- what you will download: a script, about 2.5 GB of images, and `kind`,
  `kubectl` and `helm` if missing;
- where files go: this folder and `~/.thopus`;
- that it needs no key and spends nothing, takes about 4 minutes to an hour,
  and that `bash quickstart.sh --down` removes it.

Then wait. No answer is not a yes.

## 4. Run the trial

Download the script of this release:

```bash
curl -fsSLO "https://github.com/JairJosafath/thopus/releases/download/v$VERSION/quickstart.sh"
```

If `gh` has `attestation` and is signed in, check where the script comes from.
If it says that the file doesn't verify, stop:

```bash
gh attestation verify quickstart.sh --repo JairJosafath/thopus
```

Run it in the background. The variables keep it on the free stand-in:

```bash
THOPUS_CLUSTER_NAME=thopus-quickstart THOPUS_HOME=~/.thopus THOPUS_UI_PORT=8080 nohup bash -c 'env -u THOPUS_MODEL_KEY -u GHCR_USER -u GHCR_TOKEN -u THOPUS_VERSION -u THOPUS_PROJECT -u THOPUS_REGISTRY bash quickstart.sh; echo "exit code $?"' >quickstart.log 2>&1 </dev/null &
```

Report each new step:

```bash
grep -E '^(==>|quickstart:|exit code)' quickstart.log
```

It waits up to 15 minutes for the install, 20 for the plan and 20 for the first
merge. It has ended when `exit code` appears. If that is
missing and `pgrep -f 'quickstart[.]sh'` finds nothing, it was killed: ask, run
`--down`, and start again. Never run two at once.

If the code is not 0, show `tail -n 20 quickstart.log` and the output of
`bash quickstart.sh --status`, and stop. Once the cause is fixed, the same
command goes on with the cluster it made.

## 5. Prove it

`kubectl` is on the `PATH` or in `~/.thopus/bin`:

```bash
kubectl --kubeconfig ~/.thopus/kubeconfig -n webshop get tasks -o wide
kubectl --kubeconfig ~/.thopus/kubeconfig -n thopus-system get pods
kubectl --kubeconfig ~/.thopus/kubeconfig -n gitea get pods
curl -fsS http://localhost:8080/healthz
```

It works when a Task of kind `Implement` is `Merged`, every pod is `Running`
and ready or `Completed` (an `Error` beside a `Completed` pod of the same Job is
fine), and the last command prints `ok`. If only that one fails, see
`~/.thopus/ui-forward.log`. Running the script again starts the port-forward.

## 6. Report

Tell the person:

- **Installed:** thopus `$VERSION`, and where.
- **Proof:** the merged Task's name, the pods, and the address,
  `http://localhost:8080/`.
- **Real agents, if they want them.** They run this in their own terminal, not
  through you, with any names and port you set. It asks for a Claude token or an
  Anthropic API key and spends from that account:
  `cd FOLDER && THOPUS_WAIT_MINUTES=45 bash quickstart.sh --key`
  On v0.33.2 or older, step 2 of *Read next* comes first.
- **Remove it:** `bash quickstart.sh --down` in that folder, with any names you
  set in front: without them it deletes `thopus-quickstart`. It deletes the
  cluster and every repository in it without asking.
- **Read next:**
  <https://github.com/JairJosafath/thopus/blob/main/docs/getting-started/problems.md>

If they ask you to remove it, get a yes, run that command, then ask separately
before you delete `~/.thopus` and this folder.

## 7. A cluster the person owns

One install is one trust domain: whoever may create a Problem in it can have it
run code. **Never use a shared or production cluster.** If it may be one, stop.

List the clusters, ask which one, and name it in every command, here as
`$CONTEXT`:

```bash
kubectl config get-contexts
kubectl --context "$CONTEXT" version
kubectl --context "$CONTEXT" get nodes -L kubernetes.io/arch
kubectl --context "$CONTEXT" -n kube-system get pods
kubectl --context "$CONTEXT" get storageclass
kubectl --context "$CONTEXT" describe nodes | grep -EA8 '^Allocat(able|ed)'
kubectl --context "$CONTEXT" auth can-i '*' '*' --all-namespaces
kubectl --context "$CONTEXT" get namespaces thopus-system gitea webshop agent-sandbox-system
kubectl --context "$CONTEXT" get crd sandboxes.agents.x-k8s.io
helm version --short
helm --kube-context "$CONTEXT" list --all-namespaces
```

Go on only with Kubernetes 1.30 or later, `helm` 3.8 or later, a default
StorageClass, amd64 or arm64 nodes, about 4 CPUs and 8 GiB free, a `yes` from `can-i`,
and a network plugin that enforces NetworkPolicies, such as Calico or Cilium. If
you can't tell, ask. Without one the agents have no fence, and thopus doesn't
notice: stop. If one of the namespaces, the CRD or thopus exists, stop and show
it.

Show the commands below with the context's name in them, and get a yes that
names that cluster. Run them one by one, the last with `nohup` and a log. If one
fails, show the error and `get pods -A`, and stop:

```bash
kubectl --context "$CONTEXT" apply -f https://github.com/kubernetes-sigs/agent-sandbox/releases/download/v1.0.4/sandbox.yaml
kubectl --context "$CONTEXT" -n agent-sandbox-system patch deployment agent-sandbox-controller --type=json -p '[{"op":"replace","path":"/spec/template/spec/containers/0/args/0","value":"--leader-elect=false"}]'
kubectl --context "$CONTEXT" create namespace thopus-system
kubectl --context "$CONTEXT" create namespace gitea
helm --kube-context "$CONTEXT" install thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" -n thopus-system --wait --timeout 10m --set gitea.createNamespace=false --set 'gitea.projects={webshop}'
```

Prove it with the stand-in. Wait up to 20 minutes for the Problem to be
`Planned`, 20 more for a Task to be `Merged`:

```bash
kubectl --context "$CONTEXT" apply -f "https://raw.githubusercontent.com/JairJosafath/thopus/v$VERSION/config/samples/problem/stand-in.yaml"
kubectl --context "$CONTEXT" -n webshop get problems,tasks
```

Check the pods as in step 5. Report as in step 6, but:

- **Web page:** `kubectl --context "$CONTEXT" -n thopus-system port-forward svc/thopus-ui 8080:8080`
- **Real agents:** the person follows
  <https://github.com/JairJosafath/thopus/blob/main/docs/getting-started.md#2-the-agents-token>
  in their own terminal, with `--context`.
- **Remove it,** each after a yes, in this order, while thopus still runs:
  `delete problems --all` in namespace `webshop`; then that namespace, if its
  data may go (after the uninstall it can hang); then
  `helm --kube-context "$CONTEXT" uninstall thopus -n thopus-system`. This keeps
  the namespaces `gitea` (every repository) and `thopus-system` (any token), the
  CRDs and Agent Sandbox.
