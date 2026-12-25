# 6. Developer experience of the ontology engine (humans and agents)

2026-12-25. [read] = page opened and says this; [measured] = I ran it here, code in `engine/dx/`; [snippet] = search result only; [inference] = mine.

## What we should take

1. **People edit files, agents send typed changes.** An agent calls `change([...])` with named operations; it doesn't rewrite text. In BPMN editing, typed JSON operations beat rewriting the XML for most models (GPT-4o 30% to 55%, DeepSeek V3 8% to 50%). The strongest, one Claude model, tied at 85%, so expect cheaper output more than better answers there [read: bpmn].
2. **Every check prints what changed in meaning, and any removal must be confirmed.** This was the biggest win in my test: undetected damage in YAML fell from 13% to 1% [measured, "Broken edits" below].
3. **Format: strict YAML, one file per thing/action/rule, links inside the file of the thing they start from.** Not a new language, not CUE, not TypeScript as the source.
4. **A closed vocabulary.** Unknown field, unknown name, impossible condition are all errors. Never "ignored".
5. **One error object, two views.** Short for people, full JSON for agents: code, exact place, what was found, what is allowed, a fix marked sure or not.
6. **Agent errors name a call the agent can make**, never "run this command" or "wait" (evidence below).
7. **Conditions in CEL.** Small, always ends, not Turing-complete [read: cel-spec]. Kubernetes uses it, and thopus's own rules are already CEL.
8. **Tests are examples plus questions, and the engine adds a free random walk** that plays the actions and reports what can never happen. Ours found a real hole in my own example [measured].
9. **Generated types are optional, small and a subset.** The engine works with none generated. When used: only the things a consumer asks for, thin types, into a visible source folder.
10. **`format: 1`, and the tool upgrades the files.** A renamed thing keeps `was: oldName`.

## What to avoid

- **A new language people must learn.** Dagger dropped its CUE SDK in December 2023: "Learning a brand new language, however powerful, is simply not what they're looking for" [read: dagger].
- **One growing file with new entries at the end.** 49 to 51 of 60 simulated merges conflicted [measured].
- **Silent success.** Prisma warns that pointing at a file instead of its folder still "succeeds" and leaves out all models from the other files [read: prisma-multi]. Print the count: `7 files, 3 things, 4 links`.
- **YAML's traps:** guessed types, anchors, tags, duplicate keys. All switched off.
- **Files for live state.** Definitions go in Git. Edge state, time, flow and strength measured at run time go in a store.
- **Acronyms and theory in the doorway.** This is what RDF is blamed for (below).

## Open questions

1. Are raw YAML edits good enough for the models thopus runs? No study tests *editing* ontology files. Test 30 changes x 3 ways (raw YAML, raw JSON, typed operations) x our models before freezing the format.
2. Where does the truth live: Git, a CRD, or both? "The CRDs are the truth" is a settled rule in thopus. My proposal needs a definition in Git compiled into what the operator reads. The API researcher should settle this.
3. Does a removal need a person's yes, or only the agent repeating the name? I'd say repeating the name; a person decides only when the thing is already built.
4. Links with two possible ends (`uses` a tool or a room): two links, or one with a choice? I'd start with two.

# THE PROPOSAL, one page

**Shape.** A folder that reads like the ontology. Names are letters and digits only, because they become identifiers in conditions and code (`paid-by` would mean `paid` minus `by` in CEL).

```
ontology/  ontology.yaml   thing/member.yaml  thing/tool.yaml  thing/repair.yaml
           action/lend.yaml  action/takeBack.yaml   rule/threeAtOnce.yaml
tests/     lending.yaml
```

**Best format: strict YAML.** 3 things, 4 links, 2 actions, 1 rule: 443 tokens (JSON 701, TOML 504, TypeScript 553) [measured, o200k tokenizer]. All of this loads and passes in my throwaway checker.

```yaml
# thing/member.yaml
thing: member
means: A neighbour who joined the library.
has:
  name: text
  joined: date
links:
  borrows:
    to: tool
    means: The member has the tool at home right now.
    carries:                 # data on the link
      since: date
      due: date
    when: to.status == 'free' && link.due > link.since
  owns:
    to: tool
    means: The member lent this tool to the library and can take it back.
    carries:
      share: percent
---  # thing/tool.yaml
thing: tool
means: Something a member can take home and bring back.
has:
  name: text
  status: [free, out, broken]
---  # thing/repair.yaml
thing: repair
means: The work to make a broken tool usable again.
has:
  opened: date
  cost: money
links:
  fixes:
    to: tool
    means: While this link is open, nobody can borrow the tool.
    carries:
      state: [open, done]
  paidBy:
    to: member
    means: Who pays, and how much of the cost.
    carries:
      part: percent
    when: from.cost > 0
---  # action/lend.yaml
action: lend
means: Hand a tool to a member until a due date.
asks:
  who: member
  what: tool
  due: date
does:
  - link: [$who, borrows, $what]
    with: { since: $today, due: $due }
  - set: { $what.status: out }
---  # action/takeBack.yaml
action: takeBack
means: The tool is back on the shelf.
asks:
  who: member
  what: tool
does:
  - unlink: [$who, borrows, $what]
  - set: { $what.status: free }
---  # rule/threeAtOnce.yaml
rule: threeAtOnce
means: Nobody keeps more than three tools at home, so there is something left to lend.
about: member
holds: self.borrows.size() <= 3
onBreak: refuse
```

**Second best: TypeScript** (in full: `engine/dx/tl/second-best.ts`; I didn't build its library).

```ts
export const borrows = member.link("borrows", tool, {
  means: "The member has the tool at home right now.",
  carries: { since: date, due: date },
  when: ({ to, link }) => to.status.is("free").and(link.due.after(link.since)),
});
export const lend = action("lend", {
  means: "Hand a tool to a member until a due date.",
  asks: { who: member, what: tool, due: date },
  does: ({ who, what, due, today }) => [
    borrows.create(who, what, { since: today, due }), what.set({ status: "out" })],
});
export const threeAtOnce = rule("threeAtOnce", {
  means: "Nobody keeps more than three tools at home, so there is something left to lend.",
  about: member, holds: (m) => m.links(borrows).count().atMost(3), onBreak: "refuse",
});
```

It gives completion and type errors for free, and Palantir chose it for ontology-as-code. It loses here because a Go operator can't read it without running it, running agent-written code is a risk, and a screen can't safely write a change back into free-form code [inference]. Palantir pays that price: a type made in code is locked in its UI, and if unlocked, UI edits are overwritten at the next deploy [read: superrepo-faq]. The owner wants read *and* steer. Offer TypeScript later as a way to *produce* changes.

**Five minutes.** `onto new library` writes one thing, one action, one test, all passing. `onto open` shows the layers. Add `links.owns` in the file and the picture updates on save. Break a word and get error 1. `onto check` prints:

```
ok  7 files: 3 things, 4 links, 2 actions, 1 rule
changed since main:  + member -owns-> tool (share)     - nothing removed
```

**Three errors.** The first two are what my checker finds, with wording and pointer improved by hand. The third is designed; I measured its rule but didn't build its message.

```
-- a condition that can never be true ---------------- thing/member.yaml:13
  13 |     when: to.status == 'fre' && link.due > link.since
                              ^^^
member borrows tool only when tool.status is 'fre', but a tool is
never 'fre'. It can be: free, out, broken.     Did you mean 'free'?
```
```
-- no such link --------------------------------------- action/lend.yaml:8
   8 |   - link: [$who, borows, $what]
                        ^^^^^^
$who is a member, and a member has: borrows, owns.    Did you mean borrows?
```
```
-- this change removes something ---------------------- thing/member.yaml
Gone: member -owns-> tool, and its data (share).
If you renamed it, add  was: owns  to the new link.
If you meant it, send the change again with  removes: [member.owns]
```

The same second error, for an agent:

```json
{"code":"unknown-link","at":{"file":"action/lend.yaml","line":8,"col":18,"len":6},
 "why":"member has no link 'borows'","found":"borows","allowed":["borrows","owns"],
 "fix":{"call":"change","with":[{"op":"replace","path":"action/lend/does/0/link/1","value":"borrows"}],"sure":false},
 "saved":false}
```

`sure` copies Rust, which marks each suggestion from machine-applicable down to maybe-incorrect because not all should be applied by a machine [read: rustc]. `saved:false` tells the agent nothing happened. Report every problem at once, not the first.

**A test.** Passes in my runner; dates and names trimmed here.

```yaml
test: lending
given:
  ann: { is: member }
  bob: { is: member }
  drill: { is: tool, status: free }
  saw: { is: tool, status: broken }
cases:
  - name: a free tool goes out
    do: lend
    with: { who: ann, what: drill, due: 2027-01-10 }
    today: 2027-01-03
    then: [ "drill.status == 'out'" ]
  - name: a broken tool stays
    do: lend
    with: { who: bob, what: saw, due: 2027-01-10 }
    today: 2027-01-03
    refused: member.borrows        # names the link or rule that said no
questions:
  - ask: Which tools does Ann have at home?
    after: a free tool goes out
    get: ann.borrows.map(l, l.to)
    is: [drill]
```

For free, the random walk (200 walks x 20 steps, 0.9 s) said: `tool.status is never 'broken': no action sets it`. True: my example has repairs but no way to report a broken tool. This is what an ontology gives and a diagram doesn't.

**How the format evolves.**
- `format: 1` once, in `ontology.yaml`. The engine reads this version and the one before.
- `onto upgrade --list` shows, `onto upgrade` rewrites the files and keeps comments (the `yaml` package already in thopus's UI does keep them on edit [measured]). Palantir's CLI has the same split (`--list`, `--apply`, `--continue` after hand edits), a stored migration number, and opens upgrade pull requests [read: superrepo-migrations].
- Additions are free. Removing or changing meaning needs a new number. Every new version must round-trip to the old without loss, as Kubernetes requires of its API objects [read: k8s-deprecation].
- `was: oldName` for the user's own renames, as Terraform's `moved` block turns a rename into a rename [read: tf-moved].
- Extra data goes under one open field, `notes:`; everything else stays closed.

# Detail

## Which format do models handle best?

**Reading: it hardly matters.** 9,649 experiments, 11 models: no significant format effect (p=0.484); YAML 75.4%, Markdown 74.9%, JSON 72.3%, TOON 72.3%. Model strength mattered far more (21 points). An unfamiliar compact format was 25% smaller in file size yet used 38% more tokens than YAML, partly from extra searching [read: file-native]. So don't invent a compact notation.

**Writing: JSON is safer than YAML, mostly on small models.**
- 96 generated descriptors: JSON parsed 100%, S-expressions 95.8%, YAML 91.7%. With injected errors, silent corruption was 21% JSON, 50% YAML, 100% Markdown. One author, a preprint, small [read: descriptors].
- Models of 3B to 14B: JSON parsed most often. Phi-4 100/97.8 (JSON/YAML) on targeted prompts; Qwen3-4B 97.2/86.3 [read: clinical].
- StructEval: most models score over 90% generating JSON *and* YAML; TOML is hard for all, and open models averaged 8.58% [read: structeval]. That rules out TOML here.
- Code wrapped in JSON gets worse (one Claude model: 60.5% to 54.1%, 2024) [read: aider]. Keep conditions short.

**New languages.** For two languages with almost no training data, five examples cut syntax errors 15.36%, and documentation retrieval 8.94% [read: no-resource]. If we ever add notation, ship examples, not a manual.

**Broken edits, my own test** [measured]. About 7,000 harmful line and character edits per format on the example above: dropped, doubled, swapped, badly indented and cut-off lines, typos, lost symbols.

| damage nobody notices | YAML | JSON | TOML |
| --- | --- | --- | --- |
| parser only | 56% | 27% | 61% |
| + closed fields, names, conditions | 13% | 4% | 16% |
| + removals must be confirmed | 1.0% | 2.0% | 0.5% |

The first row lands near the paper's 50% and 21%. **Good checks matter more than the format**, and that is what makes YAML affordable. Limits: errors are synthetic, my mix of errors sets the totals, and one small example. YAML's special weakness is a cut-off file: still valid, just shorter.

| | Hand editing | Agent writing | Diff and merge | Comments | Verdict |
| --- | --- | --- | --- | --- | --- |
| Strict YAML | good | good with checks | good | yes | **source** |
| JSON | poor | best | noisy | no | **wire, tool calls** |
| TypeScript | good | good | good | yes | runner-up |
| TOML | flat only | weak | good | yes | no |
| CUE | must learn | unproven | good | yes | no |
| Own language | nicest | needs examples | good | yes | only as a printed view |
| Markdown + front matter | good | corrupts silently | good | yes | no; back to documents |

Verdicts are [inference] from the evidence here. The arrow line `member -borrows(since, due)-> tool  when tool is free` is worth having as *output* only: in pull requests, logs and agent context.

## YAML fatigue, and what "strict" removes

StrictYAML refuses guessed types because Norway's `NO` becomes false [read: strictyaml]. The rules differ by YAML version: `no`, `04:30`, `010` read as false, 270, 8 under 1.1 and as text, text, 10 under 1.2, in the same JavaScript package; PyYAML gives false, text, 8 [measured]. Go's yaml.v3 README opens "THIS PROJECT IS UNMAINTAINED"; its successor still keeps some 1.1 behaviour [read]. So: the *declared type* decides, never the text; no anchors, tags or duplicate keys; one formatter; one shared test set for the Go and TypeScript readers.

In 719 Kubernetes configuration defects, the most frequent category is entity referencing, meaning pointing at something wrongly [read: k8s-defects]. Plain JSON Schema can't see that across files. Name checking is the feature.

## Types: loved and hated

- **Loved:** Palantir's OSDK generates types only for "the subset of the Ontology relevant to you", with names and descriptions in the editor [read: osdk].
- **Hated, size:** OSDK 1.x generated full code for everything, so it scaled with the whole ontology. 2.0 separated client from generated code so fixes don't need regenerating [read: osdk-migration].
- **Hated, magic:** Prisma generated into `node_modules`; editors, monorepos and Docker needed workarounds. v7 requires a visible output folder [read: prisma-output].
- **Ours** [inference]: the vocabulary (thing, link, action, rule) is small and fixed, so ship it hand-written in Go and TypeScript. Generate domain types only for consumers that want `member.borrows`, and fail the check when they are stale.

## Errors

- Elm: show the code as written, line numbers, a hint, colour, short context above and detail below, plus JSON output for editors. Its author found the big gains needed no major algorithm change [read: elm].
- Terraform: short general summary, long specific detail; `validate -json` adds exact range, snippet and the values involved [read: tf-diagnostics, tf-validate].
- **More detail helps agents.** Same type errors at four levels: fix rate 33.5% (tests only), 41.7%, 47.8%, 52.8% (full detail) on a 14B model. one Claude model was near its ceiling: 92.8% to 95.7% [read: type-ablation].
- **Vague remarks harm.** Precise compiler remarks raised success 3.3 times; ambiguous ones triggered wrong changes [read: remarks].
- **Unreachable advice harms more, and strong models most.** On expired credentials, telling tool-only agents to run a terminal command left 45% recovered; naming a tool gave 84%. On rate limits, "Wait before retrying" 6%, naming the call to repeat 88%. September 2026, five OpenAI models [read: mcp-errors].

## Testing

- **Questions are established practice** ("competency questions"). Models judging them matched the average user, and their wrong suggestions made people worse [read: oe-assist]. So run questions as queries with fixed answers; never let a model decide pass or fail.
- Test-first ontology work gave significantly fewer errors than plain Protégé in a user study [read: tdd].
- OpenFGA is the closest shape: a YAML file with model, facts and assertions, including "list everything that..." checks [read: openfga]. Terraform adds *expected failure*, which `refused:` copies [read: tf-tests].
- **Golden file:** store only the printed meaning, one arrow line per link, never pictures or raw dumps [inference].

## Git or a database?

**Merges** [measured], two branches with five edits each, 60 tries:

| layout | 40 things | 200 things |
| --- | --- | --- |
| file per thing | 8 conflicts | 1 |
| one file, sorted | 14 | 2 |
| one file, new at end | 51 | 49 |

Sorting does most of the work. One file per thing wins modestly, and also gives small reviews and simple addresses. Neither catches a *meaning* conflict (one branch deletes a tool, another links to it), so check again after every merge.

**Speed** [measured, 4 cores, best of 3]: 1,000 things and 4,000 links parse in 0.12 s in Go; 10,000 and 40,000 in 1.4 s, plus 0.07 s to read warm files. One JSON file of the same: 0.22 s. The TypeScript parser that keeps positions: 0.8 s and 3.8 s, so cache compiled JSON for the UI. Parsing isn't the limit.

**Review is.** GitHub shows at most 300 files, 20,000 lines or 1 MB per pull request, and advises under 3,000 entries per folder [read: github-limits]. Beyond that people need the meaning diff anyway.

**Counter-evidence.** Beads, an agent issue tracker, now uses Dolt, a versioned SQL database with cell-level merge. Its JSONL file in the repository is only an export [read: beads]. That fits fast-changing records written by many agents, which is our live edge state, not our definitions. Copy its hash ids for live records; names suit definitions.

## Editor support, cheapest first [inference unless marked]

1. JSON Schema **regenerated for each project with its real names as choices**, so `to:` completes `tool`. The YAML language server gives completion, hover and validation from a schema named in a comment line [read: yaml-ls]. The same schema can limit an agent's tool call to names that exist.
2. `onto check --watch`. Later, a small language server around the same checker (go to definition, rename).

## Why people walk away

- **"RDF is too hard for average developers"**, "like programming in assembly language", from a long-time advocate; more education "has not been enough" after 15 years [read: booth].
- A newcomer's list: tedious acronyms, no canonical example, most tools needing a JVM or failing to start. They built their book catalogue in Airtable in two hours [read: harms]. That is the real competitor.
- Protégé and WebProtégé score about 60 on the usability scale, among 38 *ontology researchers* [read: sus]. Even experts are lukewarm.
- Hand-kept catalogue files go stale: tedious, and "a barrier to developer adoption" [read: thoughtworks]. So the engine must be *used* (it refuses, tests, plans, builds), not only filled in.

Lessons for the docs: one example all the way through, ten words of vocabulary, no theory until asked, no Java.

## Sources (all opened)

- bpmn arxiv.org/pdf/2509.24592
- file-native arxiv.org/pdf/2602.05447v2
- descriptors arxiv.org/pdf/2604.13108
- structeval arxiv.org/html/2505.20139v3
- clinical arxiv.org/pdf/2507.01810
- aider aider.chat/2024/08/14/code-in-json.html
- no-resource arxiv.org/pdf/2606.16827
- type-ablation arxiv.org/html/2606.01522v1
- remarks arxiv.org/html/2604.13927v1
- mcp-errors arxiv.org/pdf/2609.35381
- oe-assist arxiv.org/pdf/2507.14552
- tdd arxiv.org/pdf/1812.06015
- k8s-defects arxiv.org/pdf/2512.05062
- sus arxiv.org/pdf/2608.07491
- dagger dagger.io/blog/ending-cue-support
- osdk palantir.com/docs/foundry/ontology-sdk/overview
- osdk-migration palantir.com/docs/foundry/ontology-sdk/typescript-osdk-migration
- superrepo (beta) palantir.com/docs/foundry/superrepo/core-concepts, /faq, /migrations
- prisma-output prisma.io/blog/why-prisma-orm-generates-code-into-node-modules-and-why-it-ll-change
- prisma-multi prisma.io/blog/organize-your-prisma-schema-with-multi-file-support
- cel-spec github.com/google/cel-spec
- strictyaml hitchdev.com/strictyaml/why/implicit-typing-removed
- yaml.v3 github.com/go-yaml/yaml; successor github.com/yaml/go-yaml
- elm: elm-lang.org/news/compiler-errors-for-humans (read as its source file)
- rustc rustc-dev-guide.rust-lang.org/diagnostics.html
- tf-diagnostics developer.hashicorp.com/terraform/plugin/framework/diagnostics
- tf-validate .../terraform/cli/commands/validate; tf-tests .../terraform/language/tests; tf-moved .../terraform/language/block/moved
- k8s-deprecation kubernetes.io/docs/reference/using-api/deprecation-policy
- openfga openfga.dev/docs/modeling/testing
- github-limits docs.github.com/en/repositories/creating-and-managing-repositories/repository-limits
- beads github.com/steveyegge/beads
- yaml-ls github.com/redhat-developer/yaml-language-server
- booth, harms: lists.w3.org/Archives/Public/semantic-web/2018Nov/0036.html, /0236.html
- thoughtworks thoughtworks.com/en-gb/radar/techniques/automatically-generate-backstage-entity-descriptors

Not covered: LinkML, GraphQL codegen and protobuf in depth; I found no solid evidence on what their users love or hate.
