# thopus

<!-- Made from what the command prints: change it there, then run `go run . commands` in docs/site. -->

Runs outside the cluster: an agent on your own machine takes the Tasks of a Crew with it.
[Agents outside the cluster](../../guides/external-agents.md) is the guide.

`thopus connect` stores an account of yours for the AI. Without it, `THOPUS_GIT_HOST` and
`THOPUS_OPERATOR` must both be set for the commands that take work. `thopus context`, `thopus check`
and `thopus templates` need neither; [Shared templates](../../guides/shared-templates.md) is the
guide of the last.

```text
thopus lets an agent outside the cluster take the work that it is offered.

Usage:
  thopus connect URL ACCOUNT -operator LOGIN [-h]
  thopus disconnect [ACCOUNT]
  thopus next [-C dir] [-f FILE] [-account NAME] [-wait 50s]
  thopus claim|heartbeat|release [-C dir] [-f FILE] [-account NAME] -task TASK -session NAME
  thopus done [-C dir] [-f FILE] [-account NAME] -task TASK -session NAME [-commit SHA] -summary TEXT
  thopus mcp [-C dir] [-f FILE] [-account NAME]
  thopus context [-h]
  thopus check [-C dir] [-task TASK]
  thopus templates [list|add|used] [-h]

An external Agent plans an app or fills a Crew's spot from outside the cluster
(docs/guides/external-agents.md). The operator offers it a Task in a comment on
an issue of the Git host; thopus lists those offers and answers them, and
clones a claimed Task's branch into work/<task> under -C. thopus mcp serves the
same to an AI, over stdio, as the tools thopus_next, thopus_claim,
thopus_heartbeat, thopus_release, thopus_done, thopus_context and thopus_check.

It knows where to look in one of two ways:

  thopus connect stores an account of yours for the AI, once. next then asks
  the Git host which repositories that account may write. -account names one
  when there are several.

  With THOPUS_GIT_HOST or THOPUS_OPERATOR set, or with -f, it reads the Crews,
  Units and GitProviders from FILE (cluster.yaml under -C unless set), which
  Set up its folder in the UI's account settings downloads. THOPUS_OPERATOR is
  the operator's login on the Git host, which the GitProvider's
  status.operatorLogin carries. The credential is THOPUS_GIT_TOKEN, else what
  git credential fill gives for its host; thopus never stores or prints it. It
  is sent only to the host THOPUS_GIT_HOST names, over https unless
  THOPUS_GIT_HOST says http://, or the host is the machine itself. A
  GitProvider on another host or scheme, or whose url holds a user, is refused
  before any request.

An offer counts only from the operator's login. next lists the offers that
login posted naming the account, on issues the operator started, that nothing
answered or ended and no live claim holds; claim, heartbeat, release and done
answer them, with the lease and the grace the offer states. A status/ready
issue is the Crew's to start and is never taken, and no branch is made. An
implementer's done names the head of the Task's branch, and a planner's too, on
a branch that changes files in plan/ alone. The operator merges. A redirect to
another host is not followed.

thopus context asks the context of the app that is planned a question, in the
folder of the clone; it reads nothing outside that folder. thopus check says
what is wrong with the plan there, as far as the files tell, before done.

thopus templates lists the templates people share, installs one after a
person's yes, and says what became of those a project uses
(docs/guides/shared-templates.md). It asks no cluster and no operator.

Install a release with:
  go install github.com/JairJosafath/thopus/cmd/thopus@<tag>
```

A flag takes one dash or two: `-name` and `--name` are the same.

## Flags

The subcommands that take work, `mcp` and `check` take these. The text of a flag names those that use it.

### `-C`

string, default `.`

the folder a claim clones into, under work/

### `-account`

string

the connected account to work as; every one unless set

### `-commit`

string

done: an implementer's pushed commit, the branch's head

### `-f`

string

the project's objects as YAML, which the UI downloads for the agent; cluster.yaml under -C unless set

### `-session`

string

claim, heartbeat, release, done: your session's name

### `-summary`

string

done: what you did; a triager ends it with its decision

### `-task`

string

claim, heartbeat, release, done, check: the Task, as thopus next names it

### `-wait`

duration

next: how long to wait for an offer when there is none, 50s at most

## thopus connect and disconnect

```text
Usage:
  thopus connect URL ACCOUNT -operator LOGIN [-provider github|gitlab] [-token]
  thopus disconnect [ACCOUNT] [-url URL]

connect lets this machine work as ACCOUNT on the Git host at URL. Account
settings, Agents acting for you, shows the line and a one-time code; thopus
asks for the code, without showing it, and makes the account's token with it.
On GitHub, on GitLab and with -token there is no code: it asks for a token of
the account. The connection is one file in your own configuration folder,
which only you can read. An AI that runs as you can read it as well.

disconnect takes the connection off this machine. To end the token itself,
press Stop in Account settings; on GitHub and GitLab, delete it there.
```

### `-operator`

login

the operator's login on the Git host: an offer counts only from it

### `-provider`

string

github or gitlab, for a host of your own; github.com and gitlab.com are known

### `-token`

boolean

ask for a token of the account, not for a one-time code

## thopus templates

```text
Usage:
  thopus templates [list] [-f FILE] [-list LIST]
  thopus templates add [-f FILE] [-list LIST] [-o FILE] NAME[@VERSION]
  thopus templates used [-f FILE] [-list LIST]

Templates people share, each version proven by tests (docs/guides/shared-templates.md).
list shows them with the result and the date of their proof. add shows what
a template tells agents, asks a person for a yes, and prints the catalog
entries to apply. used says what the list says now of the entries a
project has, and exits with 1 when one is withdrawn.

FILE is the project and its catalog as YAML (docs/advanced/templates.md).
thopus itself reaches no cluster.
```

### `-f`

string

the project and its catalog as YAML; add and used read cluster.yaml unless set

### `-list`

string

the list to read, an address or a file, in place of the project's own

### `-o`

string

add: the file to write the catalog entries to, in place of printing them
