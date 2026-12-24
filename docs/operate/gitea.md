# Configure the built-in Gitea

The chart brings a Gitea of its own, and straight after an install only pods in the
cluster know its name, `gitea.gitea.svc.cluster.local:3000`. You reach it over a
port-forward, and the nodes can't pull the images it holds. This page gives it an
address that people, nodes and deploys can use, replaces its admin password and its
runners' token, and adds a runner that builds container images.

If your Git host is GitHub, GitLab or a Gitea of your own, you don't need this page.

| You want to | Go to |
| --- | --- |
| open Gitea once, from your own machine | [Open it over a port-forward](#open-it-over-a-port-forward) |
| give it a host name | [Set the address](#set-the-address) |
| sign in as its admin, or replace the password | [The admin password](#the-admin-password) |
| replace the token of the CI runners | [The runners' token](#the-runners-token) |
| have a release build a container image | [Build container images](#build-container-images) |

## Open it over a port-forward

Leave this running, and open <http://localhost:3000>:

```bash
kubectl -n gitea port-forward svc/gitea 3000
```

## What you need

For an address:

- An Ingress controller, a host name for Gitea such as `git.example.com`, and a
  certificate for it.
- An address that the cluster's pods can reach too, not only people outside. See
  the warning.
- Your settings in a file ([Change a setting](../install/upgrade.md#change-a-setting)).

> [!WARNING]
> **The address has to be public for CI in the cluster to work.** Gitea hands
> it to every CI job, which fetches the repository from it. A CI job may reach
> only DNS, Gitea's own namespace and public addresses on port 443. Behind an
> internal load balancer, with a private address, the jobs can't fetch.

> [!WARNING]
> The repositories that the factory makes in this Gitea are public: whoever
> reaches the address can read them without signing in. Limit who reaches it, or
> set `gitea.config.GITEA__service__REQUIRE_SIGNIN_VIEW` to `"true"`. Nobody has
> tested the factory with that setting on.

## Set the address

1. Add this to your settings file:

   ```yaml {filename="values.yaml"}
   gitea:
     externalURL: https://git.example.com
     ingress:
       enabled: true
       className: nginx                  # empty: the cluster's default class
       tlsSecretName: gitea-tls          # yours or cert-manager's
       annotations:
         cert-manager.io/cluster-issuer: letsencrypt
         nginx.ingress.kubernetes.io/proxy-body-size: "0"   # image layers are large
   ```

   An image is pushed in requests of hundreds of megabytes, so lift your
   controller's limit on the size of a request, as the last line does for nginx.

2. [Apply the file](../install/upgrade.md#change-a-setting).

3. Point the DNS name at your Ingress controller.

**Without an Ingress controller**, set `gitea.service.type` to `LoadBalancer`, or
to `NodePort` with `gitea.service.nodePort`. That serves Gitea on port 3000
without TLS. Put a proxy with TLS of your own in front, and use the proxy's
address as `externalURL`.

## See that it worked

1. `https://git.example.com` opens Gitea, and the clone address on a repository's
   page begins with it.
2. A repository's link in the UI goes there.
3. Run a CI job and see it pass, for example by pushing a commit to a branch
   with a pull request. This shows that the jobs reach the address.

**To undo it,** take `externalURL` and `ingress` out and apply. Take
`gitea.auth.oidc` out too if you set it, because it needs the address. Gitea, the
UI and CI use the address inside the cluster again.

## What else changes

- **Remote CI.** When the address is `https` on port 443, a rented test machine
  can [run CI jobs](../guides/test-environments.md#run-ci-jobs-on-a-leased-machine).
- **The factory itself** keeps using Gitea's name inside the cluster.

### Deploy to this cluster from Gitea's registry

A node pulls an app's image by its public name. Give the `argoCD`
[DeployTarget](../../config/crd/bases/factory.thopus.io_deploytargets.yaml#spec-argocd)
the address's host as `imageRegistry`:

```yaml
argoCD:
  destination: {namespace: webshop-apps}
  imageRegistry: git.example.com
```

The operator then copies each release's image to that name, and Argo CD deploys
it from there. It signs in with `registryUsername` and `registryPassword` from
the target's Secret (`credentialsSecretRef`): a Gitea user that may write the
organization's packages.

An address without TLS needs `imageRegistryInsecure: true`, and each node's
container runtime has to be told to pull from it without TLS. For containerd,
`hack/kind.sh registry-hosts` in the repository shows how.

[Deploy an app](../getting-started/deploys.md) has the rest.

## The admin password

Gitea makes its admin and a random password when it first starts. This prints
the password on your screen:

```bash
kubectl -n gitea get secret gitea-admin -o jsonpath='{.data.password}' | base64 -d; echo
```

To replace it, delete the Secret and restart Gitea, which makes a new one:

```bash
kubectl -n gitea delete secret gitea-admin
kubectl -n gitea rollout restart deployment/gitea
```

When Gitea's pod runs again, the first command prints the new password, and you
can sign in with it.

With a Secret of your own (`gitea.admin.existingSecret`), change the password in
it and restart Gitea in the same way.

## The runners' token

The shared CI runners register with the token in Secret `gitea/gitea-runner`. To
replace it:

1. In Gitea, open the runners page of the organization `templates`, and reset the
   registration token.
2. Delete the old one, and apply your settings again, which stores the new one:

   ```bash
   kubectl -n gitea delete secret gitea-runner
   INSTALLED=$(helm -n thopus-system list --filter '^thopus$' -o json | jq -r '.[0].chart | ltrimstr("thopus-")')
   helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$INSTALLED" \
     -n thopus-system -f values.yaml --wait --timeout 10m
   ```

3. Restart the runners:

   ```bash
   kubectl -n gitea rollout restart deployment/gitea-runner-base \
     deployment/gitea-runner-go deployment/gitea-runner-image
   ```

**See that it worked.** The runners' pods run, and the runners page in Gitea lists
them as idle.

## Build container images

A project's CI runners check pull requests and build release files. None of them
builds a container image, so on this Gitea a release job with `runs-on: image`
waits for a runner until you register one. These have such a job:

- a Unit whose Deployment is `k8s-manifests`, which is any app that Argo CD runs;
- a Unit of type `operator`, and one on `aws-fargate-ts`. The whole release waits
  for its image, files included.

The shared `gitea-runner-image` doesn't take them: it serves only the
organization `templates`.

**Without such a runner,** make the app on [GitHub or GitLab](../guides/git-hosts.md),
whose CI builds the image. For an app with `k8s-manifests` you can also build and apply
it by hand, as `deploy/k8s/README.md` in its repository says.

> **Status:** not tested. The steps repeat what the chart does for its shared
> runner, with your project's token. Nobody has recorded a run of them.
> [What the levels mean](../reference/status.md)

### Know the risk

- The runner's container has seccomp and AppArmor off, because BuildKit needs that
  to build without root. It runs as user 1000 and isn't privileged, but one layer
  between it and the node's kernel is gone.
- It runs what the project's repositories say: their workflows and the `RUN` lines
  of their Dockerfiles, which agents write.
- One pod serves every repository of the organization, one job after another. The
  runners that thopus makes for a project take one job each.

Give it a node of its own if you can, with a `nodeSelector`. Make one runner for
each project, and none for a project whose code you don't trust.

### Register the runner

For the project `webshop`; replace the name if yours is another.

1. **Copy the token.** The operator keeps the organization's registration token in
   the project's namespace. The runner needs it in namespace `gitea`:

   ```bash
   TOKEN=$(kubectl -n webshop get secret c4-ci-runner-gitea \
     -o jsonpath='{.data.token}' | base64 -d)
   kubectl -n gitea create secret generic webshop-image-runner --from-literal=token="$TOKEN"
   unset TOKEN
   ```

2. **Save the runner.** Replace `VERSION` with the version of thopus you run, such as
   the one `helm -n thopus-system list` shows:

   ```yaml {filename="image-runner.yaml"}
   apiVersion: apps/v1
   kind: Deployment
   metadata:
     name: webshop-image-runner
     namespace: gitea
   spec:
     replicas: 1
     strategy: {type: Recreate}
     selector:
       matchLabels: {app.kubernetes.io/name: webshop-image-runner}
     template:
       metadata:
         labels:
           app.kubernetes.io/name: webshop-image-runner
           app.kubernetes.io/component: ci-runner     # the CI fence holds this label
       spec:
         automountServiceAccountToken: false
         initContainers:
           - name: register
             image: ghcr.io/jairjosafath/thopus/gitea-runner-image:VERSION
             command: [c4-runner-register]
             env:
               - {name: GITEA_INSTANCE, value: "http://gitea.gitea.svc.cluster.local:3000"}
               - {name: RUNNER_LABELS, value: "image:host"}
               - name: RUNNER_TOKEN
                 valueFrom: {secretKeyRef: {name: webshop-image-runner, key: token}}
             volumeMounts:
               - {name: data, mountPath: /data}
         containers:
           - name: runner
             image: ghcr.io/jairjosafath/thopus/gitea-runner-image:VERSION
             securityContext:
               runAsUser: 1000
               runAsGroup: 1000
               runAsNonRoot: true
               seccompProfile: {type: Unconfined}
               appArmorProfile: {type: Unconfined}
             resources:
               requests: {cpu: "1", memory: 2Gi}
               limits: {cpu: "4", memory: 8Gi}
             volumeMounts:
               - {name: data, mountPath: /data}
               - {name: work, mountPath: /data/work}
               - {name: tmp, mountPath: /tmp}
         volumes:
           - {name: data, emptyDir: {}}
           - {name: work, emptyDir: {sizeLimit: 20Gi}}
           - {name: tmp, emptyDir: {sizeLimit: 1Gi}}
   ```

   Keep the label `ci-runner`. The chart's NetworkPolicy goes by it, and lets the
   pod reach only DNS, this Gitea and public addresses on port 443.

3. **Start it:**

   ```bash
   kubectl apply -f image-runner.yaml
   kubectl -n gitea rollout status deployment/webshop-image-runner
   ```

**See that it worked.** In Gitea, open the organization `webshop`, then *Settings*,
*Actions*, *Runners*. The new runner is there with the label `image`, as idle or at
work. A job that was waiting starts, and the release gets a file that ends in
`.oci.tar`. The operator pushes the image to the registry from that file.

Set the new `VERSION` after each upgrade of thopus. If you reset the token in Gitea,
delete the Secret and do step 1 again. After each restart the pod registers as a new
runner, so old ones stay in Gitea's list as offline until you delete them.

**To undo it,** delete both:

```bash
kubectl -n gitea delete deployment/webshop-image-runner secret/webshop-image-runner
```

## When it doesn't work

| What you see | Why, and what to do |
| --- | --- |
| CI jobs can't fetch the repository | The address isn't public, or its DNS name doesn't point at your Ingress controller yet. |
| Pushing an image ends with `413` | Your controller limits the size of a request. Lift that, as in [step 1](#set-the-address). |
| An app's pod can't pull its image | The DeployTarget has no `imageRegistry`, or the node doesn't trust the address ([above](#deploy-to-this-cluster-from-giteas-registry)). |
| The old admin password still works after you deleted the Secret | Gitea hasn't restarted yet. The second command does that. |
| The runners' page lists nobody | The runners still have the old token. Restart them, as in [The runners' token](#the-runners-token). |
| A job with `runs-on: image` waits | No runner of the project's organization has that label. [Register one](#build-container-images). |
| The image runner's pod is refused, with `PodSecurity` in the event | Namespace `gitea` enforces Pod Security `baseline` or stricter, which forbids a pod without seccomp. Take [another way](#build-container-images). |
| The image runner's build stops at once, on nodes with Ubuntu 24.04 or later | Ubuntu limits user namespaces, which BuildKit needs. Its [notes on running without root](https://github.com/moby/buildkit/blob/master/docs/rootless.md) say which setting of the node to change. |

## Next steps

- [Sign in to Gitea with your own accounts](access.md#sign-in-to-gitea-with-the-same-account),
  which needs the address.
- [Release to a server or a cluster](../getting-started/deploys.md): what the registry's
  address is for.
- [Back up and restore](backup.md): this Gitea holds your only copy of the code.
