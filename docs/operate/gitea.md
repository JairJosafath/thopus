# The built-in Gitea

For people who know Kubernetes, at your own risk. After the quickstart, `bash quickstart.sh --open git` opens this Gitea and
prints its sign-in. This page gives it an address, replaces its secrets and adds an image runner. With GitHub, GitLab
or your own Gitea, skip it.

## Open it over a port-forward

Leave this running and open <http://localhost:3000>:

```bash
kubectl -n gitea port-forward svc/gitea 3000
```

## What you need

For an address you need an Ingress controller, a certificate, a host name such as
`git.example.com` that the cluster's pods can reach too, and your settings in a file
([Change a setting](../install/upgrade.md#change-a-setting)).

> [!WARNING]
> The address must be public: CI jobs fetch from it and reach only DNS, Gitea and public HTTPS, so a private load balancer breaks CI.

## Set the address

> [!WARNING]
> The factory's repositories are public to whoever reaches Gitea. Limit who does, or set `gitea.config.GITEA__service__REQUIRE_SIGNIN_VIEW: "true"` (not tested with the factory).

```yaml {filename="values.yaml"}
gitea:
  externalURL: https://git.example.com
  ingress:
    enabled: true
    className: nginx
    tlsSecretName: gitea-tls
    annotations:
      cert-manager.io/cluster-issuer: letsencrypt
      nginx.ingress.kubernetes.io/proxy-body-size: "0"
```

[Apply it](../install/upgrade.md#change-a-setting) and point DNS at your Ingress controller. The
last line lifts the size limit for image pushes. Without an Ingress, set `gitea.service.type` to
`LoadBalancer` or `NodePort`. That serves Gitea on port 3000 **without TLS**, passwords included:
let only your own TLS proxy reach that port, and use the proxy's address as `externalURL`. **Then** clone addresses begin
with your host, and a CI job passes. To undo it, take `externalURL` and `ingress` out, and
`gitea.auth.oidc` too, which needs the address.

### Deploy to this cluster from Gitea's registry

```yaml
argoCD:
  destination: {namespace: webshop-apps}
  imageRegistry: git.example.com
```

On an `argoCD`
[DeployTarget](../../config/crd/bases/factory.thopus.io_deploytargets.yaml#spec-argocd), this
makes thopus copy each release's image there. It signs in with `registryUsername` and
`registryPassword` from the target's Secret. [Deploy with Argo
CD](../advanced/deploys.md#deploy-to-a-cluster-with-argo-cd) has the rest.

## The admin password

This prints it on your screen:

```bash
kubectl -n gitea get secret gitea-admin -o jsonpath='{.data.password}' | base64 -d; echo
```

To replace it:

```bash
kubectl -n gitea delete secret gitea-admin
kubectl -n gitea rollout restart deployment/gitea
```

With `gitea.admin.existingSecret`, change your Secret and restart Gitea.

## An organization has the name already

A project uses only the organization that the install made for it
([`after v0.34.1`](../reference/status.md)). With another one of that name, Job `seed` fails and its log
says why; the other projects are set up.

| You want | Do |
| --- | --- |
| Your own | another name for the project, or rename or delete the organization |
| To use it as it is | look at its owners, webhooks, keys and secrets, which stay. Sign in as the admin and, under *Settings*, *Actions*, *Variables*, add the variable and value from the log, such as `THOPUS_ORG_WEBSHOP` and `12` |

Then [apply your settings](../install/upgrade.md#change-a-setting) again.

## The runners' token

Reset the registration token on the runners page of organization `templates`. `values.yaml` must
hold **all** your settings ([save them](../install/upgrade.md#change-a-setting)), or this resets
the rest, sign-in included:

```bash
INSTALLED=$(helm -n thopus-system list --filter '^thopus$' -o json | jq -r '.[0].chart | ltrimstr("thopus-")')
test -s values.yaml && [ -n "$INSTALLED" ] &&
  kubectl -n gitea delete secret gitea-runner &&
  helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "${INSTALLED:?set it first}" \
    -n thopus-system -f values.yaml --wait --timeout 10m
```

With `install.sh`, run this instead, from a clone at the installed release's tag, with `VERSION`
set to it:

```bash
[ -n "$VERSION" ] && kubectl -n gitea delete secret gitea-runner &&
  deploy/dedicated/install.sh -f customer.yaml --version "${VERSION:?set it first}"
```

When the upgrade has succeeded:

```bash
kubectl -n gitea rollout restart deployment/gitea-runner-base \
  deployment/gitea-runner-go deployment/gitea-runner-image
```

## Build container images

No project runner takes `runs-on: image`, so a release that builds an image waits: parts with
Deployment `k8s-manifests`, type `operator`, or on `aws-fargate-ts`. Its condition
`ImageRunner` says `NoImageRunner`, and `image` in a `ci` block is refused. Instead, use [GitHub or
GitLab](../guides/github.md#compare-the-three), or register a runner, which is not tested.

Register one per project, on a node of its own if you can, and none for code you don't trust.

> [!WARNING]
> The runner's container runs with seccomp and AppArmor off, and runs what the project's Dockerfiles say, which agents write.

Copy the organization's token into `gitea`:

```bash
TOKEN=$(kubectl -n webshop get secret c4-ci-runner-gitea \
  -o jsonpath='{.data.token}' | base64 -d)
[ -n "$TOKEN" ] && kubectl -n gitea create secret generic webshop-image-runner --from-literal=token="$TOKEN"
unset TOKEN
```

Save this with your release's version in place of `VERSION`, and `kubectl apply -f` it. Keep the
label `ci-runner`, which the fence goes by.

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
        app.kubernetes.io/component: ci-runner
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

**Then** the organization's runners page lists it with label `image`. Update the version after
each upgrade. If you reset the token,
run `kubectl -n gitea delete secret webshop-image-runner`, copy it again, then
`kubectl -n gitea rollout restart deployment/webshop-image-runner`. To undo: `kubectl -n gitea delete deployment/webshop-image-runner
secret/webshop-image-runner`.

## When it doesn't work

| What you see | What to do |
| --- | --- |
| CI jobs can't fetch | the address isn't public, or DNS is wrong |
| A push ends with `413` | lift the controller's size limit |
| The runner's pod is refused for `PodSecurity` | namespace `gitea` forbids it: use GitHub or GitLab |
| The build stops at once on Ubuntu 24.04+ | allow [user namespaces](https://github.com/moby/buildkit/blob/master/docs/rootless.md) |

## Next steps

- [Sign in with your own accounts](access.md#sign-in-to-gitea-with-the-same-account).
- [Back up](backup.md): this Gitea holds your only copy of the code.
