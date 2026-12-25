# What each agent wrote down

Word for word, in the order they ran. The ids are those of the ontologies beside this file.

## Round 1

- Wrong: the biggest hole is never reported. Nothing says what the game is; `play` passes with a trigger and a link. q1 came from me, not the check.
- Wrong: `compare` had its gap closed by any text in `measure`. I wrote one (assumed); the check can't tell a real measure from a filler.
- Forced: a measure for `fun`. The idea gives none, and it depends on q1, so it stays open.
- Hard: `closes: true` hides every gap on the box, not just the one asked about, and later ones too. I used it nowhere, so q1 to q4 close no gaps.
- Forced: `list` is only a ranking of `score`, but the check wants something that changes it, so I added "sets order" (l26). There is no way to say "derived from".
- Forced: "running > over" on `round` needed a second and third `changes` link from `play` (l10, l23, l24). FORMAT.md reads as one effect per link ("or"); the code happens to split some combined ones, which it doesn't document.
- Not checked: props. Nothing sets `score`'s player name, `list`'s length or (before l24) `round`'s points, and no gap says so.
- Unclear: `outside` on `player`. I first set it to true, as people aren't ours; the k8s drawing then treats them as an outside system. Set to false. Also easy to mix up with `origin: "outside"`.
- Unclear: "online" has no box of its own. It is stated, but the `service` that carries it is assumed. "Small" fits nowhere.
- Wrong in start.json: `play` and l5 were "stated". The sentence says "game", never "round". The tool can't catch that.
- Wrong: the law drawing still asks how long `score` is kept, though q3 asks exactly that. A question doesn't reach the drawings, only a `keep` value would.
- Not reported: anyone can send a made-up score to `submit`. The main risk of an online list; q4 came from me.

## Round 2, expert on online scores

1. Wrong drawing: k8s gives "Browser game" a database, because it `owns` Round. A round lives in the player's browser; there is no way to say where a part runs.
2. Wrong drawing: k8s sends People only to the game, and the game's Deployment to the service. Really the player's browser calls the service. I could only say so in l18's `carries`; "from another origin" is rule s_r5.
3. ERD: `many` has no "zero or one". Round-Score still draws as exactly 1-1, though unsent and refused rounds give no entry. Rule s_r2 says it; the picture doesn't.
4. "Play a round" is one box, so resuming had to be drawn as Pause leads to Play, which can look like a new round. The states view gets it right.
5. The process view names no end: a refused score just stops at the check, and `tells` (refusal, own rank) isn't drawn there.
6. C4 now shows the player using the service directly, because `tells` counts as contact. The message really arrives through the game.
7. The check missed that round 1 promised everyone their rank but showed only ten scores; it doesn't compare a `measure` with a pin's `assume`. s_r6 settles it.
8. The check never asks what happens when a step fails (offline, refused, sent twice). Those gaps came from field knowledge, not the tools.
9. A pin has one `standing`, but a rule often mixes a sourced fact with our choice: s_r2 and s_r4 stay "assumed" with the fact's page in `source`.
10. Left to the other expert: how long scores are kept (the one item still "can't be drawn").
11. All 6 cited pages opened. s_q1's source is a vendor blog, so weaker. A 7th (GIGAZINE on Open Hexagon) opened but wasn't used.

## Round 2, expert on people's data

- Wrong in round 1: the score went on the public list by itself (Art. 25(2) GDPR forbids that by default). Now it's the player's choice. This is the largest change.
- The law view listed only "Player" under who sees an entry, though the list is public. It works "see" out from who does a step, so I needed a visitor box. No check noticed.
- The law view has no place for: the legal ground, where a rule holds, who is responsible, or children. Those sit in pins and in facts.json's `holds`.
- "keep" is free text and the check only wants it filled. It can't see whether anything erases the entry, or whether keep and states agree. There is no effect for deleting; I used a state "erased", which means the record is gone.
- The data drawing says every round yields exactly one entry (1-1). It should be none or one, and `many` can't say that; the `when` I put on l25 isn't drawn.
- Forced: an erasing step must serve a goal, so I added a fourth box, the goal "Nobody stays on the list against their will". It is a real one, but the check asked for it.
- A pin has one `standing`, while a rule often mixes law and our choice. "Checked" covers the law; the three letters (q2), refusing contact names and the three fields are our choices.
- For the merge: I changed submit's trigger, l17, l25, q2 (up to three letters), and the score's states and keep. Keeping only ten entries means no rank for others, so "compare"'s measure no longer holds for them (p_q_out). I left the measure alone.
- Left open: "fun" has no measure; not my field.
- Wouldn't open: two ico.org.uk pages (usernames, the UK children's code), 403, so nothing here is claimed for the UK. ecfr.gov redirected to a block page; I read the same rule at law.cornell.edu. The FTC's FAQ opened through the fetch tool only, and I read only part of it; no pin rests on it.
- GDPR text was read on gdpr-info.eu, an unofficial copy. Not checked: the private-hobby exemption's reach, parents' consent if the game is made for children, and whether any law demands WCAG here.

## Round 3

- "The player types, the page sends, the service stores" had been one box, and the check never saw that. Moving the ends of nine links fixed it without a new box.
- The check said 0 gaps before and after. All 21 findings were invisible to it: it looks at whether links exist, not at whether two texts agree.
- States can't say "erased, except the round id for one day". It sits in `keep` and two rules, so three texts must stay in step by hand.
- There is no place for a setting (the most points) or for a condition's else-branch; both became rule text or `when` prose.
- The data register is drawn from boxes only, so mail asking for removal, held by the host, isn't in it.
- Rules grew from 12 to 19 because settled questions and unhappy paths have nowhere else to go; boxes stayed at 17. A rule must have a wrong example, which helped: it exposed vague rules.
- A pin has one standing, but a rule with a source is often half source, half our choice. Four such pins went from checked to assumed, which hides that part of each is backed.
- `set` can't remove a field, so a question can't cleanly become a rule: settled ones were removed and re-added under new ids, and their history is lost.
- My own slip: I first wrote some sources in both `text` and `source`; the check doesn't notice doubles, only reading did.
- One list of 7 forced merging: "who runs it" now carries three things (host, consent, no proof), and one "yes" may not mean yes to all.

## Routes, templates and tasks

- Missing, asked: the public web address and whether the cluster answers from the internet (r4_q_address).
- Missing, decided: how bad losing the whole list is (C11: no backups), which hosting and what it logs (C14), where code and images live and who releases (C17).
- Missing, not settled by any choice: how many players come at once; one copy with SQLite assumes a small game. Also whether the host can use a command line (C12 takes it from p_q_host).
- Missing: what the game is. q1's assumption gives its shape only, so C3 invents one. "Letters" doesn't say which alphabets; the builder should take A-Z.
- r3_down is ambiguous: "the game still plays" for an open page, or also for someone who opens it while the service is down? C1 takes the first; the second needs another deployment.
- The k8s drawing misleads: it gives the page a Deployment and a Database (the round is in browser memory), gives the service a second kind of record for a list that is only an order, and draws page -> service inside the cluster, while the call comes from the browser through the ingress.
- The c4 drawing shows a visitor taking entries off on the service; really they mail the host. The erd says each round yields exactly one entry; it is none or one.
- FORMAT.md has no pin kind "choice" and no "tech" field; the tools accept both, but `ask.js` prints a choice without its why, and no drawing uses tech, where it runs, or the choices, so k8s stays wrong after them.
- A choice can't link to the rules it follows from: `about` is only followed for boxes and links, so those ids are text in the why and nothing checks them.
- Templates: "do we have a template for it" has two answers, "it is scaffolded" and "the game may write it itself"; only what agents may not touch (workflow, Makefile) really needs a template. templates.json has no field for that difference, so it is in `missing`.
- `blocks` is true for steps that wait for a person (image runner, Argo CD, an AWS account), not for a missing template. No agent task can do those; the ontology has no box for them.
- The catalog has no type for "a page with a server": the game is a `static-site` to the factory, and the scaffolded agent guide will keep saying it is only a page.
- Not tried: the whole scaffold with a server, the bundling of Fastify, the image build for two processors (agents see it first at a release tag). Tried on Node 22: erasing in node:sqlite leaves no name in the file.
- v0.33.0 to v0.33.2 fail the checks of TypeScript parts in a shared repository, so C1 takes a repository of its own.
- Slices: ids can't say "only this half of the rule": s_r2, r3_down, r3_mail and p_r_erase are split over page, service and host, and each task gets the whole text. Several tasks need choices more than rules, and `ask.js slice` can't start from a task.
- Rules no task carries: none of the 19. Two promises only a person keeps, though a task writes them down (T14): answering within a month (p_r_erase) and deleting the mail (r3_mail).

## Second fresh agent: across the tasks

1. T6 can't be built as written: name, points and time are emptied and T5 allows no other column, yet the bare id must go a day after erasure. Allow a time of erasure (T5, T6).
2. T7 comes before T8 in the order, but its check needs T8's real GET /scores; until then the list is always empty and the check proves nothing.
3. T4 should also come after T1: both rewrite src/app.tsx.
4. T5 and T6 both write the erase. T1 and T9 both let the page fetch /scores.
5. No task connects the store to the server: opening the file, its path setting, the hourly clearing, and serving the page when the store is down (T11 expects it). Put it in T8 or T6.
6. The JSON between page and server is written nowhere, and with only a rank the page can't surely find its own row later (T8, T10).
7. Settings are spread out: most points and file path (T8), host, mail and log days (T11). T13's ConfigMap names only some. T11's required settings break the server starts in the tests of T1, T2, T7 and T8.
8. T12 gives its script no name; T16 runs test:browser. T12 also lacks the Playwright version and the full command.
9. T15 and T16 change dist/chart/, which thopus's own rules keep for the owner: an agent must stop there.
10. No task turns the new setting on for the game after T16, or sets testEnvironments.browser.ci.size. The game is scaffolded before T15, so it needs a way to change afterwards.
11. No task fills in the real host name, mail, Ingress class and certificate, or makes the first release and looks at it; T14 only describes it. The .thopus.yaml still says static-site.
12. Checks nobody can run in the task: T14 (someone else), T16 (blocks a merge), T13 (volume writable, log off), T2 (image). Say which a person does, and when.
