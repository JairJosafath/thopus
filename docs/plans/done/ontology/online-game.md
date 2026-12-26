# A game with online scores, through the whole chain

One idea went from a sentence to small tasks, with agents doing every round (#805, part of
#799). It is a trial on paper: nothing here is built, and nobody was asked anything.

> A small browser game with an online high-score list.

**In short:** the check said 0 gaps while the ontology held 21 problems. The game needs no game
template. What it lacks is a page with a server, a public address, and browser tests that can stop
a merge. Of the 16 tasks, 11 can start on assumptions, 5 can't, and none can start without any.

## Who did what

Eight agents, each in a folder of its own, saw only what [#809](https://github.com/JairJosafath/thopus/issues/809) gives its round.

| Agent | It got | It gave |
| --- | --- | --- |
| Round 1 | the sentence, the file format, the prototype engine | a first ontology, then the gaps closed |
| Round 2, two experts | round 1's ontology | 12 rules with sources, 7 questions, 6 boxes |
| Round 2, source check | the 13 quotes and links | does each page back the claim? |
| Round 2, fresh reader | the ontology, without its title | [21 findings](online-game/reader.json) |
| Round 3 | round 2's ontology, the findings, the source check | fixes, and one list of 7 questions |
| Routes and tasks | round 3's ontology; the catalog only afterwards | [18 choices](online-game/choices.json), [templates](online-game/templates.json), [16 tasks](online-game/tasks.json) |
| Second fresh agent | each task with its slice, and the scaffolded repository | which tasks could start |

## The gaps after each round

| | Boxes | Links | Gaps | Can't be drawn | Questions | Found by reading |
| --- | --- | --- | --- | --- | --- | --- |
| [Start](online-game/0-start.json) | 11 | 18 | 7 | 7 | 0 | |
| [Round 1](online-game/1-round.json) | 11 | 27 | 1 | 1 | 4 | |
| [Round 2](online-game/2-round.json) | 17 | 49 | **0** | **0** | 11 | **21** |
| [Round 3](online-game/3-round.json) | 17 | 54 | 0 | 0 | 7 | at least 1 new one |
| [With the choices](online-game/4-choices.json) | 17 | 54 | 0 | 0 | 8 | |

Of the 21 findings, 7 were wrong, 10 missing and 4 unclear. Round 3 fixed 18 and turned 3 into questions.

To count again, use the prototype on the branch `claude/practical-mendel-fvfm2i`:
`node ask.js <file> gaps`, and `node ask.js <file> view c4` (or `erd`, `process`, `states`, `law`, `k8s`).

## The one list of questions

The [full list](online-game/questions.md) says what changes if we guessed wrong. We went on with the assumptions.

| Question | We assume |
| --- | --- |
| What is the game, what earns points, what ends a round? | One player, short rounds; one mistake or the clock ends it |
| Is it for children, and in which countries? | Not made for children; everywhere |
| Who runs it and reads the mail? | The person who asked, with one address on the page |
| Is one list with the ten best enough? | Yes, and lower scores aren't kept |
| How does a player get a name on the list? | One to three letters after a round, no account |
| How bad is cheating? | Not very; impossible scores are refused |
| On a phone too? | Yes, with one control |
| *Too late, raised by the routes:* at which address, and does the cluster answer from the internet? | Yes, on a name the person already owns |

## Where each part runs

| Part | Route | Because of | Would change if |
| --- | --- | --- | --- |
| The game | Runs in the browser; its files come from the score service on **Kubernetes** | One address needs no CORS (`s_r5`); the game's rules set the most points the service accepts, so both ship together (`r3_limit`) | New players must get in while the service is down: its own Deployment |
| The score service | **Kubernetes**, one Node process, always on | Players can change the game, so a server must check (`s_r1`); an AWS account is nowhere in the ontology | No cluster: **AWS** Lambda and DynamoDB, the files on S3 behind CloudFront |
| The scores | **Kubernetes**, a SQLite file on a volume | Ten entries (`q3`), never two of one round (`s_r2`), erased for good (`p_r_erase`) | A million players: PostgreSQL and several copies |
| Taking an entry off | A command in the container, no web address | Only the host may do it (`r3_host`) | Several people moderate: a page with sign-in |

A mix, with the game on S3 and the scores in the cluster, was weighed and dropped: it needs CORS and
an account. All of it rests on the eighth question. The other facts in the last column were written
down, not run.

## Templates: what exists and what is missing

The agent chose first and saw the catalog after. The lines it cites were opened by hand in `templates/`,
`dist/chart/values.yaml` and `hack/`, and five holes were added. Each row's evidence is in
[templates.json](online-game/templates.json): 29 needs, of which 6 fit, 12 fit partly and 11 don't.

| | Fits | Missing on the chosen route |
| --- | --- | --- |
| **Build** | `react-vite` for the page | A Framework for **a page with a server**: a TypeScript service exists only on AWS. A Domain for games. The host's command. |
| **Test** | `ts-standard`, Node 24 in CI, the lent `browser` | Review rules for a Node server. **Browser tests that stop a merge**: agents may not touch the workflow, and `ci.size` is 0. |
| **Deploy** | `small`; partly `k8s-manifests` | **A public address**: no template writes an Ingress. A volume, and stopping the old copy first. A Node image instead of nginx. A limit per sender. |
| **Release** | Partly `k8s-manifests` and the Argo CD target | A person first registers an image runner (on Gitea), installs Argo CD and gives a registry. A look at the running game. |

| On another route | Missing |
| --- | --- |
| Two parts: `react-vite`, `python-fastapi`, `postgres` | Every route wants a sign-in token unless all are opened; no address that joins the two; the limit written twice |
| AWS: `aws-lambda-ts` or `aws-fargate-ts`, with `aws-static-site-ts` | **No AWS template has an API that a player without an account may call**; `/scores` on the site's own address; an account |
| A game with an engine | **No game Framework or Standard** (#815). The engine and its export files in CI. A Dockerfile, which is left out silently today (#806), so a release attaches nothing |

**The choice:** keep the route, start from `react-vite`, `ts-standard`, `small` and `k8s-manifests`, and let
the first tasks add the server by hand. One small game is no reason for a new template. A second one with a
server is, and then the template to make is *a page with a server*, not *a game*.

## The tasks

A task with its slice and choices is 3,100 characters on average, against 36,400 for the whole ontology.
"Can start" is the second agent's answer.

| | Task | After | Can start |
| --- | --- | --- | --- |
| T1 | Add a server beside the page | | on assumptions |
| T2 | Build page and server into one image | T1 | on assumptions |
| T3 | Write the game's rules as a pure module | | on assumptions |
| T4 | Draw the round and take the one control | T3 | on assumptions |
| T5 | Keep the ten best in SQLite | T1 | on assumptions |
| T6 | Erase entries for good | T5 | **no**: the id goes after a day, but no field may hold when it was erased |
| T7 | Give the host a command to take an entry off | T2, T6 | **no**: its check needs T8 |
| T8 | Check and store a sent score | T3, T6 | on assumptions |
| T9 | Show the high-score list | T4, T8 | on assumptions |
| T10 | Send a score after a round | T9 | on assumptions |
| T11 | Say who runs the game, by the name box | T10 | on assumptions |
| T12 | Try the whole game in a real browser | T11 | on assumptions |
| T13 | Finish the manifests: volume, address, settings | T2, T8, T11 | on assumptions |
| T14 | Write the host's page | T7, T13 | **no**: how to approve and go back in thopus isn't in the packet |
| T15 | thopus: let a Unit ask for browser tests in CI | | **no**: writes to `dist/chart/`, the owner's |
| T16 | thopus: run browser tests before a merge | T15 | **no**: the same, and too big |

The tasks stand as they were cut; the faults are left in on purpose. Every rule is in at least one task.

## What broke

1. **0 gaps, and two rules that contradict each other.** One expert promised a player the rank "87th". The other
   erased everything below tenth place. The engine saw nothing; the fresh reader put it first.
2. **Round 3 made a new contradiction, and nobody reads after round 3.** An entry holds only four fields, yet its id
   must go one day after erasure. Round 3 reread its own work and missed it. It came out in T6.
3. **Two experts can't work side by side.** Both set the trigger of one step. The engine refuses the second plan as
   outdated. Planned again it passes, and whoever comes last wins, without a word.
4. **The biggest hole was never a gap:** nothing says what the game is. The agents asked it; the check didn't.
5. **The ontology held nothing a route needs:** how many players, what it may cost, whether there is a cluster, an
   account or an address. So a question came after the one time we may ask, and every route rests on it.
6. **Choices go back in, but don't arrive.** The Kubernetes drawing is the same before and after them. It still gives the
   browser a database, and shows two Deployments where one was chosen.
7. **"Checked" was too generous.** All 13 quotes were on their page, but only 6 claims were fully backed. The rest mixed
   a source with our own choice, and a rule has one standing for both.
8. **Tasks lacked what lies between them.** What the page and the server send each other is written nowhere, and the
   ontology has no place for it. Two tasks were also in the wrong order.
9. **An agent can't make what thopus lacks.** A new field on a Unit or a new catalog version changes `dist/chart/`,
   which is the owner's.
10. **The format gives the idea away.** The title was nearly the idea, so it had to be taken out for the fresh reader.

The agents' own [notes](online-game/notes.md) hold the smaller ones, such as "none or one", which `many` can't say.

## What this means for the next issues

The run used the prototype. Meanwhile [the design](../../../design.md#the-ontology-engine) and
[the five domains](five-domains.md) settled two of its troubles: a fact and a rule are now two files, so what a
source says stands apart from our choice (7), and `computed from` fits a list that is only an order.

| Issue | Still open: our proposal |
| --- | --- |
| #807 | A way to write a message between two parts, a setting, and "none or one" |
| #808 | When two plans made side by side set the same field, name both values instead of letting the last one win |
| #809 | Ask the facts a route needs (address, account, load, cost) in the third pass. After it, one more read of only what it changed |
| #810 | The second look at the sources earns its place: it lowered 4 rules |
| #811 | Draw from the choices, or don't draw the Kubernetes view before there are any |
| #812 | Let the agent choose before it sees the catalog. Here 7 of 18 choices then changed how, and none changed a rule |
| #813 | Let a fresh agent try the tasks before they become issues. It found the wrong order and the missing messages |
| #814 | Ask "may the app write this itself?" first. Only what agents may not touch really needs a template. `dist/chart/` is the owner's, so a draft can't become a chart entry without a person |
| #815 | This idea doesn't need it. It does when the answer to question 1 asks for an engine |

## Read this with care

- All agents run on models of one maker, so a fresh reader is fresh, not independent.
- Each agent was also shown this repository's `AGENTS.md` by its harness, and told to ignore it. Round 1 read the
  engine's code before it closed its gaps.
- Three things aren't in #809 and were decided here: the source check ran in round 2, the reader's findings were
  worked in by round 3, and the experts' edits were applied one after the other, scores first.
- The rules on personal data were read on the pages named in [facts.json](online-game/facts.json). No lawyer saw them.
- Nothing was deployed. Of the build, only the untouched scaffold ran: it renders and passes `make check`.
