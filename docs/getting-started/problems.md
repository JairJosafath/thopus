# Build your first app from a Problem in plain words

You describe an app for planning a family's dinners in three sentences. Agents
plan it, build it and review it. Then you clone it from your factory's Git host,
Gitea, run it, and ask for one more thing. At the end you have an app of your
own in a repository of its own, and you have changed it once by asking.

Your description is a **Problem**: what an app is for and who uses it. A
**planner** agent turns it into [**Units**](../concepts/model.md#a-unit), one
for each app or service it needs. Each Unit gets a repository or a folder, a
[**Crew**](../concepts/crews.md) of agents, and its first issues.

## What you need

- **A factory with a model key.** Either the one from the
  [Quickstart](quickstart.md) with [a key](quickstart.md#with-a-model-key), or
  [one on a cluster you own](../getting-started.md) with the agents' token.
- **Git, and the tools of the app.** For a page that is Node 24 with `npm`, for a
  command-line program Go or [uv](https://docs.astral.sh/uv/).
- **Time:** a few minutes of yours, 10 to 30 for the plan, and after that the
  time that the agents need to build.
- **Money:** real models work on this, so it spends from your Claude or
  Anthropic account. We have no figure for what an app costs, and there is **no
  limit in money** until you [set one](#set-a-limit-in-money). What does bound it
  by default: each Crew works on three issues at once, a Task gets three rounds
  and an issue three Tasks, and one run ends after 90 minutes.

## 1. Point your terminal at the factory

After the Quickstart, use the cluster it made:

```bash
export KUBECONFIG=~/.thopus/kubeconfig
export PATH="$PATH:$HOME/.thopus/bin"
```

On a cluster of your own, `kubectl` must already point at it. Check that the
project is there:

```bash
kubectl -n webshop get project,agents
```

You see the project `webshop` and the Agents that came with the release,
`planner`, `implementer` and `reviewer` among them.

For the web page, open <http://localhost:8080/>. The Quickstart keeps it open
for you. On a cluster of your own, leave this running in a second terminal
first:

```bash
kubectl -n thopus-system port-forward svc/thopus-ui 8080
```

It asks what you come for. Choose *Idea owner*: the names below are the ones
that role sees. You can switch at the top of the sidebar.

## 2. Say how you like things built

### On v0.33.2 or older

**Don't skip this one.** By default the Units of a Problem are folders of one
repository. On v0.33.0 to v0.33.2, every Unit in TypeScript, Python or on AWS
then fails its own first check. Give each Unit a repository of its own before
the first plan, since changing the setting later moves no Unit that exists:

```bash
kubectl -n webshop patch project webshop --type merge -p '{"spec":{"layout":"multirepo"}}'
```

A factory older than v0.33.0 can't be upgraded across that release. [Cross an API
break](../install/upgrade.md#cross-an-api-break) says how to bring its
repositories to a new one.

### Your preferences

Skip this if you have none. It holds for every Problem in the project that
states no preferences of its own:

```bash
kubectl -n webshop patch project webshop --type merge \
  -p '{"spec":{"preferences":["TypeScript for anything with a UI","Keep dependencies few"]}}'
```

## 3. Describe the app

Say what it is for, who uses it and what they must be able to do. Leave the
parts and the technology to the planner, unless they matter to you.

In *My apps*, press *New idea*. Paste this idea, set *Name* to `meal-planner`
and press *Create app*:

```text
My family plans the week's dinners on paper and forgets half the shopping. We
want a page where we pick the dinners for each day and get one shopping list
from them, on our phones too. Keep the plan in the browser: no accounts and no
server.
```

![The form that describes an app](../guides/images/new-app.webp "The idea is the only field you must fill in. How it will run says what happens next. Demo data.")

On v0.33.2 the form has no field *Repositories*: what you set in step 2 holds.

The terminal does the same as the form:

```bash
kubectl apply -f - <<'EOF'
apiVersion: factory.thopus.io/v1beta1
kind: Problem
metadata:
  name: meal-planner
  namespace: webshop
spec:
  idea: >-
    My family plans the week's dinners on paper and forgets half the
    shopping. We want a page where we pick the dinners for each day and get
    one shopping list from them, on our phones too. Keep the plan in the
    browser: no accounts and no server.
EOF
```

[Every field of a Problem](../../config/crd/bases/factory.thopus.io_problems.yaml)
is in the reference.

## 4. Read the plan

The planner takes 10 to 30 minutes. The app's page says when it is done, and so
does this, which then prints what it chose and why:

```bash
kubectl -n webshop wait problem/meal-planner --for=jsonpath='{.status.phase}'=Planned --timeout=45m
kubectl -n webshop get problem meal-planner -o jsonpath='{range .status.choices[*]}- {@}{"\n"}{end}'
```

Not what you meant? Say so now, as in [step 7](#7-ask-for-a-change).

When the planner can't go on without you, its phase is `NeedsInput` and the page
asks. Type your answer, press *Answer*, and it plans again:

![An app's page with a question of the planner](../guides/images/app-asks.webp "The question, and the box that answers it. Demo data.")

In the terminal, this prints the question:

```bash
kubectl -n webshop get problem meal-planner \
  -o jsonpath='{.status.conditions[?(@.type=="NeedsInput")].message}{"\n"}'
```

### Set a limit in money

The Crews start as soon as the plan is there. This sets what one Task may cost, in
US dollars, on each of them; the 10 is an example, not advice:

```bash
for crew in $(kubectl -n webshop get crews -l factory.thopus.io/problem=meal-planner -o name); do
  kubectl -n webshop patch "$crew" --type merge -p '{"spec":{"taskBudgetUSD":10}}'
done
```

A Task that has cost this much starts no further run. The planner's own runs don't
count, and a Unit that a later round adds gets a Crew without the limit, so run it
again then. For fewer issues at once, set `parallel` on the Problem, not on the
Crews, which take it from there. The app's page counts what was spent, and
[Control cost](../operate/cost.md) has the rest.

**To stop spending,** press *Pause* on the app's page. No new work starts, and what
runs already is finished.

## 5. Watch it build

Each piece of work is a **Task**: an agent writes the change, CI checks it,
another agent reviews it, and thopus merges it. No person has to approve, unless
you [ask for that](approvals.md).

```bash
kubectl -n webshop get units,crews,tasks
```

The app is worth a look once its Tasks are `Merged`. A Task that says `Failed`
waits for you: [Troubleshooting](troubleshooting.md) says what the reasons mean.

To read the code, the issues and the reviews, leave this running in another
terminal, pointed at the factory as in step 1. Then go to
<http://localhost:3000/webshop>. You don't need to sign in to read:

```bash
kubectl -n gitea port-forward service/gitea 3000:3000
```

## 6. Run the app

The planner chose the Unit's name. List the Units with their repositories:

```bash
kubectl -n webshop get units -o wide
```

`REPOSITORY` shows an address that only the cluster knows. From your machine,
with the port-forward of step 5 still running, put `http://localhost:3000` in
front of its path. With a repository for each Unit, that is:

```bash
UNIT=...   # the Unit's name
git clone "http://localhost:3000/webshop/$UNIT" && cd "$UNIT"
```

Every repository says in its `README.md` how to run it. A Unit that shares a
repository is a folder of it, with a `README.md` of its own. The command depends
on the template that the planner picked:

| What the planner picked | Run | You get |
| --- | --- | --- |
| A page in the browser (`react-vite`) | `npm ci`, then `npm run dev` | the page on <http://localhost:5173> |
| A command-line program in Go (`go-cli`) | `go run . --help` | its commands |
| A command-line program in Python (`python-cli`) | `uv sync`, then `uv run` and the Unit's name | its commands |

For this idea a page is the likely choice. Plan a dinner and read the shopping
list: this is where you find out what your description forgot.

## 7. Ask for a change

On the app's page, under *Ask for a change*, write one wish and press *Ask*:

![The page of an app: its story, and the box to ask for a change](../guides/images/ui-app.webp "Ask for a change here. What waits on you stands above it, what is live and what happened below. Demo data.")

The first wish in the terminal:

```bash
kubectl -n webshop patch problem meal-planner --type merge \
  -p '{"spec":{"prompts":["Let us mark a dinner as cooked."]}}'
```

If you already asked or answered something, this is refused, since a prompt can
only be added: [add yours at the end](steer.md#ask-for-a-change).

The planner plans one more round and files an issue in the repository you have.
Once its Task is `Merged`, run `git pull` in your clone and look again. [Change a
running app](steer.md) has the rest: a second wish, the reviewer's suggestions
and issues that failed.

## Clean up

Deleting the Problem removes its Units, its Crews and their Tasks from the
cluster. The repositories stay in Gitea:

```bash
kubectl -n webshop delete problem meal-planner
```

To remove a factory that the Quickstart made, with every repository in it, run
`bash quickstart.sh --down` in the folder of the script.

## Next steps

- [Release an app](releases.md): a planned app releases once a day by default.
  Choose another rhythm, or publish to GitHub.
- [Take requests from your users](requests.md), so that the people who use
  the app can ask for changes too. [Linear](../requests-linear.md) and
  [Jira](../requests-jira.md) work as well.
- [Require your approval](approvals.md), before agents work on something
  that matters.
- [Build the webshop](webshop.md): a larger example, with four Units.
