# Set thopus up in the UI, and no Kubernetes for a user

Issues [#924](https://github.com/JairJosafath/thopus/issues/924) (a Settings page and an Account settings page) and
[#926](https://github.com/JairJosafath/thopus/issues/926) (no user touches Kubernetes). Written 2026-12-30 from main
at 52d83b6. The steps' issues are in [Steps](#steps).

## Goal

A person who can write three sentences about an app installs thopus with one command, opens the link it prints, and
does everything else in the UI: the model key, a project and its budget, agents, Git hosts, environments, chat, and
every step that waits for a person later. They type no `kubectl`, YAML or Helm value. Those stay under *Advanced*, at
the reader's own risk.

Two rules bound it. The UI still enforces nothing: the CRDs, the admission policy, RBAC and the operator decide. And
an install that signs people in with OIDC today is protected as well after this plan as before it.

## Where we stand

Read in the code, the chart and the docs. Nothing was clicked through on a cluster.

- **Who the UI writes as.** Without OIDC, whoever reaches the port writes as the UI's ServiceAccount. With actions
  off that is: make an app, add a prompt, pause. So a stranger on the port can already spend the model key. With
  `ui.actions.enabled` it is every action but an approval of a spec and the keys, a production deploy's approval included.
- **Model keys** (`ui/credentials.mjs`) are write-only and work with OIDC only.
- **OIDC** needs a host name, a certificate, a client at a provider, a Secret and chart values.
- **A project** is made by the seed Job from `gitea.projects`: the namespace, the Gitea organization and its token,
  the Git provider, the catalog and the agents. No other path makes one that works.
- **The seed applies the chart's agents by force at each upgrade**, so an agent's model changed in the UI would be
  set back.
- **Real and scripted agents both ship.** The quickstart's planner, implementer and reviewer are there from the start
  and lack only the key, so setting it is enough to go from the demo to a real app.
- **Budgets** are per app (`Problem.spec.dailyBudgetUSD`). A project has none.
- **Settings is a modal** with browser preferences. Nothing in the UI makes a Project, Agent, GitProvider,
  DeployTarget or Chat.
- **`kubectl` in the UI** shows in Advanced, and outside it the person is told to ask someone. Three texts show it to
  everyone: the comparison form, a task's handoffs, and the decision about a fence that couldn't be checked.
- **`kubectl` in the docs**: 20 of the 30 guides, and most pages of *Get started* and *Install*.

## The first key

How does a person set the model key on a fresh install, reached over a port-forward, with no sign-in provider?

### What can go wrong

| # | Threat |
| --- | --- |
| T1 | Someone else reaches the port first, on a shared machine or a port-forward opened to a network, and takes over |
| T2 | A pod in the cluster, such as an app thopus built, calls the UI's Service with `Host: localhost`. No NetworkPolicy covers the UI |
| T3 | A web page the person has open writes through their browser (CSRF, DNS rebinding) |
| T4 | Another program on `localhost`, such as an app an agent built, gets the person's session. Cookies aren't kept apart by port ([RFC 6265, 8.5](https://www.rfc-editor.org/rfc/rfc6265#section-8.5)) |
| T5 | The first secret stays in a terminal's scrollback, a CI log or a recording |
| T6 | Someone guesses the password, or locks the owner out by failing on purpose |
| T7 | Someone reads the key back, directly or by pointing a setting that uses it at a server of theirs |
| T8 | The UI's pod is taken over |
| T9 | The new door opens an install that OIDC protects |

### Designs compared

| Design | Seen at | Why, or why not |
| --- | --- | --- |
| **A. A one-time setup code from the installer, then a built-in account with the person's own password** | Jenkins prints a first password to [unlock it](https://www.jenkins.io/doc/book/installing/linux/) | **Chosen.** Proves the person can reach the cluster, which is what an installer has and a visitor of the port has not |
| B. A built-in first account with a generated password kept in a Secret | [Argo CD](https://argo-cd.readthedocs.io/en/stable/getting_started/); GitLab keeps [a file for 24 hours](https://docs.gitlab.com/install/package/ubuntu/) | Fails T5: the password works until someone changes it, and both products have to ask people to |
| C. The first visitor becomes the owner | [Portainer](https://docs.portainer.io/faqs/installing/your-portainer-instance-has-timed-out-for-security-purposes-error-fix) stops after five minutes to limit it | Fails T1 and T2: a pod can win the race |
| D. A token in the link at each start, no account | [Jupyter](https://jupyter-server.readthedocs.io/en/latest/operators/security.html) | Fails T5, and the person needs the terminal for each new sign-in |
| E. Let the UI's ServiceAccount set the key over a port-forward | | Fails T1, T2: whoever reaches the port replaces the key with their own and reads what the agents send |
| F. Ship a sign-in provider in the chart | | The same first-password problem, one level down, plus a program to run and patch |

### How the chosen design works

1. **The code.** A Job of the install makes Secret `thopus-ui-account` in the release's namespace, empty and `Opaque`, a
   type that can't change. The UI's server fills it while it is empty: a random setup code of 192 bits, when it was made, and a
   random key that signs sessions. The write is tied to the Secret's `resourceVersion`, so of two servers one fills it.
   No log, page, chart render or Helm value holds either. The code works once and for 24 hours.
   - *Why the server doesn't make the Secret:* that takes `create` on Secrets, which RBAC can't narrow by name or type.
     Whoever took over the UI's pod could make a token Secret for the operator's ServiceAccount under a name the pod may
     read, and read the token. So in this mode the server makes no Secret, a model key's neither.
   - *Missing, or of another type:* the account stays closed, and the server says which it is.
2. **The link.** The installer, which has access to the cluster, reads the code and prints
   `http://localhost:8080/#setup=<code>`. What follows `#` is never sent to a server, and the page takes it out of
   the address at once.
3. **The claim.** The page asks for a password of 12 characters or more. The server stores its scrypt hash
   (N=2^15, r=8, p=3, [OWASP's setting](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html)
   for 32 MiB) and deletes the code in one write tied to the Secret's `resourceVersion`, so of two claims one wins and
   the other is told that it lost.
4. **The session.** A signed token that ends after 12 hours. The page keeps it in `sessionStorage` and sends it in a
   header, never a cookie. A new code, the claim, a new password and *Sign out everywhere* each make
   a new signing key, which ends every other session. It holds the Secret's `uid` too, for a Secret that was replaced.
5. **The writes.** The server sends them as the user `thopus:owner`, by impersonation. The chart grants the UI's
   ServiceAccount `impersonate` on that one name. The admission policy sees a person, not a `system:` identity, so
   approvals and outside agents work by the rules they have.
6. **In this mode every write needs the sign-in**, a new app and a pause too. That is stricter than today.
7. **Lost the password, or someone else claimed it?** The installer's `--new-code` empties the Secret, and the
   server fills it again. Whoever has the cluster always wins, and no other setting is lost.

| Threat | What stops it |
| --- | --- |
| T1, T2 | The code, then the password. Without them the port gives reads, as today, and no write |
| T3 | The `Host` and `Origin` checks of today, and a header no other page can send |
| T4 | No cookie. `sessionStorage` belongs to one origin, port included |
| T5 | The code works once and for a day |
| T6 | One check at a time, a pause that grows to 30 seconds after five wrong passwords, and no lockout: a session already open goes on. Who comes over the port-forward and who comes from a pod wait apart. A wrong code brings no pause: 192 bits can't be guessed, and a pause would let a stranger keep the installer out |
| T7 | The write-only path of today: `thopus:owner` may `patch` the named Secrets and never `get` them. [Credentials in a project](#credentials-in-a-project) covers the rest |
| T8 | Not stopped: a pod that is taken over can act as the owner, and can read the named Secrets, as with OIDC today. The grant is narrower than OIDC's, which impersonates anyone |
| T9 | With OIDC on, or with a host name set, the account doesn't exist: no Secret, no route, no RBAC. The server doesn't start when it is told both |

**What stays open.** Reads need no sign-in on a port-forward, as today. The Settings page says so under *Access*.

**Which mode is on.** OIDC, if it is set. Else, on `localhost` alone, the built-in account (`ui.auth.account.enabled`,
on by default). Else what `ui.actions.enabled` says, as today. An upgrade turns the account on for installs without
OIDC: the release notes say that writes now ask for a sign-in, and `ui.auth.account.enabled: false` keeps the old way.

## The two pages

Products that have both keep them apart and reach the personal one from the person's picture at the top right, with a
list of sections on the left: [Vercel](https://vercel.com/docs/accounts),
[GitLab](https://docs.gitlab.com/user/profile/). thopus does the same. The mock-ups are in the pull request that
added this plan.

| | Settings | Account settings |
| --- | --- | --- |
| For | everyone who uses this thopus | the person |
| Reached from every page | *Settings* at the sidebar's bottom, *Search or jump*, `?area=settings` | the person's name in the top bar, *Search or jump*, `?area=account` |
| Not signed in | everything readable, with *Sign in* where a button would be | preferences, and *Sign in* |

**Settings** has eight sections. Each has an address, `tab=`.

| Section | What a person does there |
| --- | --- |
| Set up | sees what is missing, and goes to it |
| Model keys | adds or replaces a key; sees when and by whom, never the key |
| Projects & budgets | makes a project; sets what it may spend a day |
| Agents | changes an agent's model, tool and limits; makes one; sees outside ones |
| Git hosts | connects GitHub, GitLab or another Gitea; replaces a token |
| Environments | says where releases go, and whether a person approves |
| Chat | connects Slack or Matrix, and says who is who |
| Access | sees how people sign in, who may do what, and what it takes to let more people in |

**Account settings** has three: *Profile & sign-in* (who you are here, what you may do, the password, sign out, sign
out everywhere), *Preferences* (role, appearance, density, sidebar, Advanced: today's modal, still in the browser
only), and *Agents acting for you* (outside agents whose `delegateOf` is you; their tokens stay with them, so the page
says where to end one).

### What a fresh install says

*Set up* is the first thing a signed-in person sees until it is done, and a line on each home says how many steps are
left. The list is worked out from the resources, as `ui/src/model/decisions.ts` does; nothing stores it.

| Step | Done when |
| --- | --- |
| Sign in | someone has |
| Project, Git host and agents | one Project has a GitProvider that answers (`status.operatorLogin` is set and `AgentAccess` isn't False: a GitProvider has no `Ready`), a planner, an implementer and a reviewer that use a model |
| Add a model key | a Secret of `ui.credentials` has a key that those agents' tool uses |
| Set a daily budget | the Project has one, or the person said *No limit* (kept in the browser). The row comes with step 14 |
| Enter your first idea | an app exists that doesn't use the scripted agents |

Below it, *When you need it*: GitHub or GitLab, environments, chat, more people. None of them blocks a first app.

## Decisions

1. **Where each change is decided.** A form is one allowlisted request in `ui/server.mjs`, made as the person. RBAC
   says who, CRD schemas and policies say what. Settings are a third grant beside actions and credentials: ClusterRole
   `<ui>-settings`, bound to `thopus:owner`, or with OIDC to the new `ui.auth.oidc.settingsGroups`, empty by default.
   So no one with a sign-in today gains anything until the operator of the install says so.
2. **A project's starter is the seed.** The person's request makes the namespace and a Project with the new optional
   `spec.starter: Default`. The operator then starts the seed for that one project: a Job from a suspended CronJob
   that the chart renders. The condition `Started` says how far it is.
   - *Why not the operator itself:* it would work with Gitea's admin password, which no code of it touches today, and hold
     a second copy of the seed's work.
   - *Without the chart's Gitea* the Job is the catalog's, and *Set up* asks for a Git host next.
   - *An upgrade* serves these projects as it does those of `gitea.projects`.
   - *The guard:* a policy lets someone who can't `update` namespaces make one only with thopus' own labels, and a
     Project only in such a namespace. So the form can't claim `kube-system`.
3. **A project has a budget.** New optional `Project.spec.dailyBudgetUSD`: what all its apps' runs may cost in a UTC
   day. It uses the wait that an app's own budget has; the lower one wins. No budget means no limit, as today.
4. **An agent without an image runs the release's.** `Agent.spec.image` becomes optional, and the operator fills in
   the image it was released with. An agent made in the UI then follows upgrades. The form has the tool, the model,
   the limits and a named upstream. It has no image and no environment variables, and the policy refuses both from
   someone who can't read Secrets: either would let a write-only key out (T7).
5. **An upgrade keeps what a person chose.** The UI writes as field manager `thopus-ui`. The seed leaves out the
   fields that manager holds, and *Agents* offers *Back to the release's choice*.
6. **Chat runs in both one-command installs**, waiting for a Chat to exist. The chart's own default stays off.
   Its ServiceAccount may impersonate people and read Secrets, so this is in [O1](#needs-the-owner).
7. **OIDC isn't set in the UI.** It needs a name, a certificate and rights to act as anyone, and a session could use it
   to let itself keep access. *Access* says what it takes, and `deploy/dedicated/install.sh` asks for it. A first real
   app doesn't need it.
8. **The UI deletes nothing here**, as today. An entry can be changed, and an outside agent stopped by taking it off
   its crews. Deleting stays in Advanced.
9. **The built-in Git host is opened by the installer.** `--open git` prints its address and sign-in. With
   `deploy/dedicated` the person signs in there with the same provider.

### Credentials in a project

A Git host, an environment and a chat each need a token in the project's namespace. The person may only *create*
Secrets there: Opaque, immutable, with the prefix `ui-` and a label, held by a policy. A replacement is a new Secret,
and the resource is pointed at it. The server never returns the body. The operator removes such a Secret once nothing
has named it for a day.

**A stored token never goes to a new address.** A policy refuses a change of `spec.url` on a GitProvider, or of a
target's `url` or `server`, by someone who can't read Secrets, unless the same write names another Secret. Without
that rule a person could read any token back by sending it to a server of their own.

## Every step after setup

What the UI has for each line that is `kubectl` today, once a person is signed in:

| Step | In the UI |
| --- | --- |
| Retry a part, take or keep a standard's files, rerun a release, resume a crew | the action exists; it shows whenever someone may write |
| Approve a version, a spec or a held change | the same, as `thopus:owner` |
| Raise the budget, answer a request, change autopilot, take a schedule | the same |
| Answer about a template (`spec.templateAnswer`) | **new action** |
| Make or change an agent for a comparison | *Settings*, *Agents* |
| Read a run's handoffs from events | words outside Advanced; the command stays in it |
| Give an outside agent its copy of the model | **new download** on *Agents acting for you* |

Where nobody is signed in, the button is *Sign in*. Each `kubectl` line left stands in Advanced under one sentence:
*For people who know Kubernetes, at your own risk.*

## Install, upgrade, uninstall

The two commands that exist grow. There is no third tool.

| | On your own machine: `hack/quickstart.sh` | For a team: `deploy/dedicated/install.sh` |
| --- | --- | --- |
| Install | prints the setup link, and opens it with `--open` | asks for what the values file lacks and writes the file; prints the link when there is no OIDC |
| Open it again | `--open`, `--open git` | the address |
| New code | `--new-code` | `--new-code` |
| Upgrade | `--upgrade` | the same command, as today |
| Uninstall | `--down`, as today | new `uninstall.sh`: says what goes and what stays, and asks |

### A person without a cluster

**What the project can do now**, on one page of the docs, *Where can I run it?*:

1. **Your own machine.** The quickstart makes the cluster. It needs Docker and nothing else.
2. **One that someone else runs.** They install it with OIDC and send you the address. You see no Kubernetes at all.
3. **A rented cluster.** Someone who knows Kubernetes, or your coding agent with the prompt of
   `docs/getting-started/agent-setup.md`, makes one and runs `install.sh`. That person is the advanced user.

**What it can't do.** There is no hosted thopus to sign up for: that needs the owner's accounts, prices and terms
([hosted-dedicated.md](../hosted-dedicated.md)). And thopus doesn't run without a cluster: the owner took that out
([remove-no-cluster.md](remove-no-cluster.md)), and this plan leaves it so. The page says both.

## The docs, and the check

- The guides show the way through the UI. What only Kubernetes does moves to a section *Advanced: Kubernetes*, each
  page of which begins with the sentence above.
- **The check** is in `go run . check` in `docs/site`, which every pull request that touches the docs runs. It fails on `kubectl`,
  `helm` or a manifest in a page outside that section. A list in `docs/site/site.yaml` names today's pages with their
  counts, the lines that have one. A count may only fall, and a page that reaches zero leaves the list. A count that is
  too high is a warning: two pull requests that each take a line out of one page write the same new count, which merges
  without a conflict and is one too high, and that must not fail main.
- **For the UI**, a unit test fails on such a text in `ui/src` outside two lists of texts: those that only Advanced
  shows, and the three that everyone still sees, which steps 4 and 11 take out. Its lists have the texts and no counts,
  so they merge by themselves, and a text that is gone fails until it leaves them.
  `ui/test/words.e2e.mjs` goes on reading the pages.
- `docs/dev/`, `docs/plans/`, `docs/design.md` and the reference made from the CRDs aren't pages for users.

## Steps

Each is one pull request and leaves main usable: a form shows only when the server says that the grant behind it
exists. "Owner" is what of [Needs the owner](#needs-the-owner) the step waits for. Steps that share files are in one chain.

| # | Issue | Step | Needs | Owner |
| --- | --- | --- | --- | --- |
| 1 | #932 | The check for `kubectl` in pages and UI texts (**done**) | – | – |
| 2 | #933 | The two pages, *Set up*, preferences moved (**done**) | – | – |
| 3 | #934 | The built-in account in the UI's server, and its sign-in page (**done**) | 2 | – |
| 4 | #935 | No dead ends: every step has a button (**done**) | 1, 3 | – |
| 5 | #936 | The chart turns the account on (**done**) | 3 | O1, O2 |
| 6 | #937 | The quickstart's link, `--open`, `--new-code`, `--upgrade` (**done**) | 5 | O1, O2 |
| 7 | #938 | `deploy/dedicated`: questions, setup code, uninstall (**done**) | 5 | O1 |
| 8 | #939 | The settings grant and its policies (**done**) | 5 | O1, O2 |
| 9 | #940 | Git hosts, environments and chat in Settings (**done**) | 4, 8 | – |
| 10 | #941 | Agents: the release's image, and choices that survive an upgrade (**done**) | 8 | O2 |
| 11 | #942 | Agents in Settings, and yours in Account settings (**done**) | 9, 10 | – |
| 12 | #943 | A project's daily budget (**done**) | 10 | O2 |
| 13 | #944 | A project's starter (**done**) | 12 | O1, O2 |
| 14 | #945 | Projects and budgets in Settings (**done**) | 11, 13 | – |
| 15 | #946 | Docs: get started, install and *Where can I run it?* (**done**) | 1, 6, 7, 9 | – |
| 16 | #947 | Docs: the guides and *Advanced: Kubernetes* (**done**) | 14, 15 | – |

**Start at once:** 1 and 2. **Chains:** the UI's 2, 3, 4, 9, 11, 14 share `ui/server.mjs` and the pages; the
operator's and chart's 5, 8, 10, 12, 13 share the RBAC, the CRDs and the chart; 1, 15, 16 the docs.

### 1. The check

- **What:** the check and the two lists as above. No page changes yet.
- **Files:** `docs/site/` (a package under `internal/`, `main.go`, `site.yaml`), `ui/src/model/` (a test).
- **Done when:** a `kubectl` line added to a page off the list fails, one more on a listed page fails, one fewer asks
  to lower the count; the same for a UI text. Each is a test case.

### 2. The two pages

- **What:** areas `settings` and `account`; the sidebar's and top bar's links; *Search or jump* finds each section;
  `setup.ts` with the list and the line on each home; preferences moved out of the modal, which goes; *Model keys*
  moved, with its old address leading there. Sections with no form yet show what exists, read-only. `EmptyProjects`
  leads to *Set up*.
- **Built:** one component per section, in `ui/src/components/{settings,account}/`. `signInState` in `ui/src/k8s/session.ts`
  is the one answer to whether somebody is signed in, for step 3 to widen. A step whose form doesn't exist yet has the
  button *What it takes*, which leads to its section and the guide. Where nobody can sign in, that step isn't counted.
- **Files:** `ui/src/components/{Shell,Account,Settings,AccountSettings}.tsx`, `ui/src/model/{areas,setup,search}.ts`,
  `ui/src/App.tsx`, `ui/src/demo/`, `ui/test/{shell,words,a11y}.e2e.mjs`.
- **Done when:** both pages open from every area at 1440 and 390 pixels; a table test covers each row of
  [What a fresh install says](#what-a-fresh-install-says); the words and accessibility tests walk both.

### 3. The built-in account

- **What:** `ui/account.mjs` (the Secret, the claim, sign-in, sessions, the slow-down, a password change), mode
  `account` in the server, the sign-in page, the write header. Off unless the environment sets it (`UI_ACTIONS=account`
  and `UI_ACCOUNT_NAMESPACE`), so nothing changes yet.
- **Files:** `ui/account.mjs`, `ui/server.mjs`, `ui/credentials.mjs`, `ui/src/k8s/session.ts`, `ui/src/components/`,
  `ui/test/account.test.mjs`, `ui/test/fakeApi.mjs`.
- **Done when:** a test for each threat T1 to T7 and T9: no write without a session; one winner of two claims; a used
  or day-old code refused; a wrong `Host` or `Origin` refused; no cookie set; a new Secret ends sessions; no answer
  or log line holds the code, the password or a key; OIDC mode has no account route. Passwords in tests are made at
  run time ([the secrets skill](../../../.claude/skills/secrets/SKILL.md)).

### 4. No dead ends

- **What:** each row of [Every step after setup](#every-step-after-setup) but agents and the download; the
  `templateAnswer` action; the sentence above every line in Advanced.
- **Built:** the action stands in *What you do now*, the box that names the step, no longer in a panel further down.
  `ui/src/components/WhoActs.tsx` has what stands in its place: *Sign in*, or, with actions off or nobody to sign in,
  a link to *Settings*, *Access*. The table said nothing of that last case, and "it shows whenever someone may write"
  left it a dead end. A setup fault leads to *Set up*, and what is done outside the UI to its guide. The comparison's
  form links to *Settings*, *Agents* already, since its text named `kubectl` to everyone; step 11 fills that section.
  `templateAnswer` needs no more rights than the actions have: `patch` on `problems`.
- **Files:** `ui/server.mjs`, `ui/src/model/{decisions,lifecycle,deploys}.ts`, `ui/src/components/{objects,problems}/`.
- **Done when:** a test goes through every decision and next step of the demo and finds for each, outside Advanced, an
  action, a link or *Sign in*.

### 5. The chart turns the account on

- **What:** `ui.auth.account.enabled`; mode `account`; `impersonate` on `thopus:owner` alone; the actions' and
  credentials' roles bound to it; Secret `thopus-ui-account` and those of `ui.credentials`, empty and `Opaque`, made by
  a Job; `get`, `patch` on `thopus-ui-account` and nothing broader; none of it with OIDC or a host name; `config/ui` the
  same; `NOTES.txt`; the release note.
- **Why a Job:** the chart renders no Secret, a rule that `make helm-lint` holds. The Job is a hook after each install and
  upgrade, with a ServiceAccount that may create Secrets, not read them, and that is deleted when the Job is done.
  Before the install, a failed image pull would have stopped all of it; after it, the account just stays closed. It
  works with `helm upgrade --install` and with Argo CD (a PostSync hook). `helm template | kubectl apply` keeps the Job
  and its role: delete the Job before you apply a newer version. `--no-hooks` makes no Secret: the account stays closed.
- **`config/ui`** has the account's Secret as a manifest without `data`: `kubectl apply` makes it, and never touches what
  the server put in. It leaves the model key's Secret to `make claude-secret`, as `make ui-undeploy` deletes what the
  overlay holds.
- **Files:** `dist/chart/values.yaml`, `dist/chart/templates/{ui/,profile/,NOTES.txt}`, `config/ui/`, `test/chart/`.
- **Done when:** chart tests show the four modes' RBAC, that an OIDC render differs from main's by nothing, and
  under envtest that `thopus:owner` can approve and set a key, and can't read it. Account mode renders no `create` on
  Secrets at all, the credentials' keeper role included. An upgrade over filled Secrets leaves what is in them: a
  test runs the Job twice around a claim, and applies `config/ui` twice around one.

### 6. The quickstart

- **What:** its column of [the table](#install-upgrade-uninstall), chat on, and *Set up* named as the next step at the end.
- **Built:** the link is printed on a terminal alone, as other output ends up in files: CI's evidence, or the
  `quickstart.log` of a person's agent. There it says to run `--open` in a terminal. The browser gets the link in a page
  that only the person can read, removed at once, since every user of the machine can read a program's arguments.
  `--open` never installs over a factory that is there: that would set back what was changed with Helm. `--upgrade`
  goes to the script's own release, never back, and keeps the values (`--reset-then-reuse-values`). `--open git` has its
  own port, `THOPUS_GIT_PORT`. With a release that has no account yet, the script says nothing of a sign-in.
- **Files:** `hack/quickstart.sh`, its shell test, `docs/site/quickstart_test.go`, and `docs/site/internal/commands/`,
  whose page of the script's options learns one with a word after it.
- **Done when:** the shell test covers each flag with stubs, and shows that the code is in no argument of a program
  and in no log file. `--new-code` empties the Secret, never deletes it, and waits until the server has filled it.

### 7. The dedicated install

- **What:** its column of the table; chat on in the profile; `settingsGroups` in the example (once step 8 has it).
- **Files:** `deploy/dedicated/{install.sh,uninstall.sh,values.yaml,customer.example.yaml}` and their tests.
- **Done when:** the shell tests cover a missing answer, a file already complete (no question), `--new-code`, and an
  uninstall refused, then confirmed. No Secret's value is written to the file.
- **Built:** the questions are the values that the chart's `requiredValues` refuses as empty, so there is no second list,
  and the chart takes the answers before the file is written. It also asks for the two sign-in clients' secrets, which
  go to `kubectl` on stdin. Questions and the link need a terminal: any other output may be a log. `uninstall.sh` keeps
  the data unless `--delete-data` says otherwise, which wants the cluster's name typed. `settingsGroups` goes in the
  example with step 8.

### 8. The settings grant

- **What:** ClusterRole `<ui>-settings`; the operator binds it in each project, as `ensureUIPodReader`
  does for pods, and only while the policies are enforced; ClusterRole `<ui>-settings-projects` for the namespaces;
  `settingsGroups`; the policies of [Credentials in a project](#credentials-in-a-project) and of
  decisions 2 and 4; the removal of unused Secrets.
- **Stricter than the text above:** a Secret's name says which address it is for, as the rule for a change alone lets a
  person name a stored Secret in a new entry. An `argoCD` target, a GitProvider's `ci` and `packages` and the address of
  one that has them, and the host of a Chat that is there stay with who can read Secrets. The names are in [design.md](../../design.md).
- **Files:** `config/policy/settings_*.yaml`, `config/ui/`, `config/rbac/`, `internal/controller/project_ui_settings.go` and
  `project_ui_secrets.go`, `dist/chart/` (the UI's templates and the generated copies).
- **Done when:** envtest has each refused case (another type of Secret, a changed address with the old Secret, an image, an environment variable, a
  Project in `kube-system`) and that someone who can read Secrets is not held; the RBAC test finds no `get` on Secrets.

### 9. Git hosts, environments and chat

- **What:** three sections with their forms; the server's create-only Secret and the allowlisted fields; each entry
  says in words whether it works, from its conditions.
- **Files:** `ui/server.mjs`, `ui/src/components/settings/`, `ui/src/k8s/`, `ui/src/demo/`, `ui/test/`.
- **Done when:** server tests refuse every other field and path; no answer holds a token; the e2e test connects one of
  each against the fake API.
- **After it:** a new app chooses its Git host in the form of *New idea* (#982); [design.md](../../design.md#settings-and-account-settings)
  says which is chosen first.

### 10. Agents that keep their choices

- **What:** decisions 4 and 5: `image` optional, the operator's `--agent-image`, the seed that leaves out fields of
  `thopus-ui`.
- **Files:** `api/v1beta1/agent_types.go`, `internal/controller/`, `cmd/main.go`, `config/crd/`, `hack/seed/catalog.sh`,
  `dist/chart/`, `test/chart/`.
- **Done when:** envtest runs an agent without an image; the chart's test applies the catalog twice around a UI edit
  and the edit stays; `test/compat` passes.
- **Settled:** `status.image` says what the next run gets. The chart's Agents keep naming their image, so a rollback
  finds it. Each has the release's `spec` in the annotation `factory.thopus.io/release-spec`, and
  [design.md](../../design.md#settings-and-account-settings) says what *Back to the release's choice* sends.

### 11. Agents in the UI

- **What:** *Agents* in Settings; *Agents acting for you* with the form, the download and *Stop its work*;
  a comparison's form links there.
- **Files:** `ui/server.mjs`, `ui/src/components/{settings,account}/`, `ui/src/components/objects/BenchmarkForm.tsx`, `ui/test/`.
- **Done when:** an outside agent's `delegateOf` is always the signed-in person; `thopus` reads the downloaded file in
  a Go test.
- **Settled:** the file is made in the browser and holds no token. *Stop its work* takes the agent out of its crews; a
  Task under way then goes on or ends as [outside-agent-left.md](outside-agent-left.md) says (#985), and the form
  says so first.

### 12. A project's budget

- **What:** decision 3, with a condition and one item in *Decisions* when it is spent.
- **Files:** `api/v1beta1/project_types.go`, `internal/model/daily_budget.go`, `internal/controller/`, `config/crd/`,
  `dist/chart/` (copies).
- **Done when:** table tests cover the app's and the project's budget, each lower than the other and each unset;
  envtest shows a run waiting and going on once the budget is raised.
- **Settled:** a start sees only what ended runs cost, so the day passes the budget by less than what the runs under way
  at the last start cost. A cost nobody knows is free and counted apart. With both budgets spent the wait names the
  project's. [design.md](../../design.md#problems-an-idea-in-plain-words) has the rules; until step 14 the item in
  *Decisions* links to the docs.

### 13. A project's starter

- **What:** decision 2.
- **Files:** `api/v1beta1/project_types.go`, `internal/controller/` (a new file), `config/{crd,rbac}/`,
  `hack/seed/`, `dist/chart/templates/{gitea,catalog}/`, `test/chart/`.
- **Done when:** envtest shows one Job per project, none for a Project without a starter, and a failed Job named in
  `Started`; `make seed-local` makes a second project; the operator's code names no admin Secret.
- **Settled:** a name of over 40 characters, with `--`, or of an organization that is there fails in `Started`, so step
  14's form asks for another. Its namespace needs the labels `made-in=ui` and `shared-secrets=true`. *Try again* sets the
  annotation `factory.thopus.io/retry`. [design.md](../../design.md#settings-and-account-settings) has the rest.

### 14. Projects and budgets in the UI

- **What:** the section and its form; the wait until `Started`; *Set a daily budget*; the project switcher's *New project*.
- **Files:** `ui/server.mjs`, `ui/src/components/settings/`, `ui/src/components/Shell.tsx`, `ui/src/App.tsx`, `ui/test/`.
- **Done when:** the e2e test goes from a fresh install to *New idea* with the fake API and no other write path.
- **Built:** `ui/settings-projects.mjs` makes the namespace, waits for the operator's grant in it, and makes the Project;
  the same name goes on after a try cut short. The form's address is `new=1`, so the switcher and *Set up* open it. The
  causes of a failed setup are recognised by the operator's words, which a unit test holds to `internal/model/starter.go`.
  Once an app is under way without a budget, the row *Set a daily budget* isn't counted: it would call an old install unfinished.

### 15 and 16. The docs

- **15:** the README's start, `docs/getting-started/`, `docs/install/`, `docs/operate/access.md`, and the page *Where can I run it?*.
- **Built (15):** the section *Advanced: Kubernetes* is `docs/site/nav/75-advanced.yaml`, and its slug `advanced` is in
  `kubernetes.sections`: 16 adds its pages there. The by-hand pages that scripts, the chart and tests read by path stayed
  where they are (`docs/getting-started.md`, `docs/install/upgrade.md`, `docs/install/uninstall.md`), so what a message
  names is still the command it means; `docs/install/update.md` and `remove.md` have their old addresses on the site.
- **Built (16):** each guide keeps its path and shows the UI. Its files and commands are a page of the same subject in
  `docs/advanced/`. `docs/operate/gitea.md` and `monitoring.md`, which scripts read by path, moved to that section with
  their addresses. What has no form yet says so where the reader looks for it, and links to the file. The list in
  `site.yaml` holds one page, `docs/reference/commands/quickstart.md`: it is the help of `hack/quickstart.sh`.
- **16:** `docs/guides/`, `docs/help/`, `docs/operate/`, and the section *Advanced: Kubernetes*, addresses kept, with its
  slug in `kubernetes.sections` of `docs/site/site.yaml`.
- **Done when:** the list of step 1 holds only pages of that section or none, and `go run . check` passes.

## Needs the owner

Each has the answer I would give. A yes to O1 and O2 frees every step.

| # | What | My choice, and why |
| --- | --- | --- |
| O1 | **Access** (reserved by [GOVERNANCE.md](../../../GOVERNANCE.md)): a built-in account on by default where there is no OIDC, `thopus:owner`, that may approve, set keys and change settings; a settings grant, given to no OIDC group by default; the operator may start the seed's Job in Gitea's namespace; thopus-chat, which may impersonate people, runs in both one-command installs | **Yes.** It closes a door that is open today, since every write now needs a sign-in, and an OIDC install gains no way in |
| O2 | **Reserved paths.** `dist/chart/`: steps 5, 8, 10, 12, 13, as the values, the UI's RBAC and the copies of CRDs, roles and policies are there. `hack/`: `hack/quickstart.sh` in 6, `hack/seed/` in 10 and 13 | **Yes, for these steps and paths.** Step 5 needs no change of `Makefile`: its Job makes the Secrets, so the chart still renders none. No step needs `.github/`, `.claude/`, `internal/agentrunner/` or the fence |
| O3 | **One try on a real cluster**, once steps 5 and 6 are in: run the quickstart, open the link, set a key, enter an idea | **Yes, as a line in [#361](https://github.com/JairJosafath/thopus/issues/361)**, about 30 minutes. It blocks no step and no release. Agents may not touch a cluster, and it costs a little on the owner's key |

Steps 1 to 4 wait for none of these. The steps that follow a chart step wait only through it.

## Done when

- Each row of #924's table is a section of Settings or of Account settings, and each bullet of #926 a check or a page:

  | Asked | Step |
  | --- | --- |
  | Retry, change a crew | 4, 5 |
  | Approve a spec or a held change | 3, 5 |
  | Set the model key without a provider, never read back | 3, 5 |
  | Make a Project and its budget | 12 to 14 |
  | Make an Agent, an outside one too | 10, 11 |
  | Make a GitProvider, a DeployTarget, a Chat | 8, 9 |
  | A fresh install says what is missing | 2 |
  | From install to a released app with no command | 4 to 6, 9, 14 |
  | A `kubectl` line only in Advanced, with the sentence | 1, 4, 16 |
  | Install, upgrade, uninstall | 6, 7, 15 |
  | A cluster for who has none | 15 |

- The owner's try (O3) is in #361, and what it finds has issues of its own.

## Not in this plan

- **Several people without a provider.** One built-in account; more people is what OIDC is for.
- **Container images on the built-in Git host.** They need an image runner, which weakens the runner's isolation and is
  untested ([gitea.md](../../operate/gitea.md#build-container-images)). *Set up* says so when an app needs one, and
  names GitHub and GitLab, where it works. Until that is solved, such an app on the built-in Git host needs an
  advanced user for its release.
- **Reads behind a sign-in** on a port-forward, and a hosted thopus.
