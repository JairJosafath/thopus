# Configure the built-in Gitea

The chart brings a Gitea of its own, and straight after an install only pods in the
cluster know its name, `gitea.gitea.svc.cluster.local:3000`. You reach it over a
port-forward, and the nodes can't pull the images it holds. This page gives it an
address that people, nodes and deploys can use, and replaces its admin password and
its runners' token.

If your Git host is GitHub, GitLab or a Gitea of your own, you don't need this page.

| You want to | Go to |
| --- | --- |
| open Gitea once, from your own machine | [Open it over a port-forward](#open-it-over-a-port-forward) |
| give it a host name | [Set the address](#set-the-address) |
| sign in as its admin, or replace the password | [The admin password](#the-admin-password) |
| replace the token of the CI runners | [The runners' token](#the-runners-token) |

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
2. A repository's link in the UI goes there, and the note about the port-forward
   is gone.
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
   kubectl -n gitea rollout restart deployment/gitea-runner-base deployment/gitea-runner-go deployment/gitea-runner-image
   ```

**See that it worked.** The runners' pods run, and the runners page in Gitea lists
them as idle.

## When it doesn't work

| What you see | Why, and what to do |
| --- | --- |
| CI jobs can't fetch the repository | The address isn't public, or its DNS name doesn't point at your Ingress controller yet. |
| Pushing an image ends with `413` | Your controller limits the size of a request. Lift that, as in [step 1](#set-the-address). |
| An app's pod can't pull its image | The DeployTarget has no `imageRegistry`, or the node doesn't trust the address ([above](#deploy-to-this-cluster-from-giteas-registry)). |
| The old admin password still works after you deleted the Secret | Gitea hasn't restarted yet. The second command does that. |
| The runners' page lists nobody | The runners still have the old token. Restart them, as in step 3 above. |

## Next steps

- [Sign in to Gitea with your own accounts](access.md#sign-in-to-gitea-with-the-same-account),
  which needs the address.
- [Release to a server or a cluster](../getting-started/deploys.md): what the registry's
  address is for.
- [Back up and restore](backup.md): this Gitea holds your only copy of the code.
