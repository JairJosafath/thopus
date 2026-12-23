# thopus

<!-- Made from what the command prints: change it there, then run `go run . commands` in docs/site. -->

Runs outside the cluster: an agent on your own machine takes the Tasks of a Crew with it.
[Agents outside the cluster](../../external-agents.md) is the guide.

`THOPUS_GIT_HOST` and `THOPUS_OPERATOR` must both be set.

```text
thopus answers a Crew's offers for an agent outside the cluster.

Usage:
  thopus next [-C dir] [-f FILE]
  thopus claim|heartbeat|release [-C dir] [-f FILE] -task TASK -session NAME
  thopus done [-C dir] [-f FILE] -task TASK -session NAME [-commit SHA] -summary TEXT
  thopus mcp [-C dir] [-f FILE]

An external Agent fills a Crew's spot from outside the cluster
(docs/external-agents.md). The operator offers it a Task in a comment on
the Task's issue; thopus lists those offers and answers them. It reads the
Crews, Units and GitProviders from FILE (cluster.yaml under -C unless set),
what kubectl get -o yaml printed of the project's namespace, and clones a
claimed Task's branch into work/<task> under -C.

THOPUS_OPERATOR is the operator's login on the Git host, which the
GitProvider's status.operatorLogin carries: an offer counts only from it.
next lists the offers that login posted naming the credential's account,
on issues the operator started, that nothing answered or ended and no live
claim holds; claim, heartbeat, release and done answer them, with the lease
and the grace the offer states. A status/ready issue is the Crew's to start
and is never taken, no branch is made, an implementer's done names the head
of the Task's branch, and the operator merges. thopus mcp serves the same
over stdio as the tools thopus_next, thopus_claim, thopus_heartbeat,
thopus_release and thopus_done.

The credential is THOPUS_GIT_TOKEN, else what git credential fill gives for
its host; thopus never stores or prints it. It is sent only to the host
THOPUS_GIT_HOST names, over https unless THOPUS_GIT_HOST says http://, or
the host is the machine itself. A GitProvider on another host or scheme,
or whose url holds a user, is refused before any request, and a redirect
to another host is not followed.

Install a release with:
  go install github.com/JairJosafath/thopus/cmd/thopus@<tag>
```

A flag takes one dash or two: `-name` and `--name` are the same.

## Flags

Every subcommand takes these. The text of a flag names those that use it.

### `-C`

string, default `.`

the folder a claim clones into, under work/

### `-commit`

string

done: an implementer's pushed commit, the branch's head

### `-f`

string

what kubectl get -o yaml printed of the project's namespace; cluster.yaml under -C unless set

### `-session`

string

claim, heartbeat, release, done: your session's name

### `-summary`

string

done: what you did; a triager ends it with its decision

### `-task`

string

claim, heartbeat, release, done: the Task, as thopus next names it
