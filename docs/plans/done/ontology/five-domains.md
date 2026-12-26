# Five unlike domains, and what the format couldn't say

GitHub issue #802, a step of #799. Written 2026-12-25. Research: no product
code. For #801 (the design) and #807 (the reading side of the engine).

## The decisions, to take over

1. **Four link kinds are added.**

   | Kind | From, to | Means | A change travels |
   | --- | --- | --- | --- |
   | `agrees to` | who, happens | It doesn't happen without the yes of everybody in that role, for each such link. Silence is no | to the action |
   | `must not see` | who, exists | It never reaches them, by any way | to the person |
   | `acts for` | who, who | What the first does counts as done by the second | to the second |
   | `computed from` | exists or who, exists or who | The first is worked out from the second | to the first |

2. **`relates` also goes from a person** to a person or a thing ("is a parent
   of", "answers for"). It always has a `verb`, and `affects: from` or `to`:
   the end that is touched when the other one changes. There is no default.
3. **A thing or a role can be `origin: computed`.** It says `how` in one
   sentence and has at least one `computed from`. Nothing changes it and no
   part keeps it, so neither is a gap. A computed thing may feed itself (a
   recipe in a recipe); a circle through other things is an error.
4. **A thing can be `origin: world`:** pots, a court order, a printed pack. Things
   happen to it and its states are checked, but no part keeps it. What we keep
   is a second box, the record, with a `relates` to it.
5. **Two fields on links:** `time` on `leads to` ("6 weeks", "not before 2
   weeks") and `must: true` on `does`. Without `must` it is allowed, not a duty.
6. **Something seen that nobody planned is a fact with `seen: unplanned`.** It
   needs `say` (a sentence) and `near` (the boxes or links it is about). It stays on
   the list until somebody plans it, forbids it with a rule, or marks it outside.
7. **All else is a rule, an action or a state.** A kind is added only when the
   engine answers something differently because of it.
8. **A rule can hold up a goal.** "A hidden address stays safe" is served by a
   rule, not by an action, so that is no gap.
9. **A sentence nothing can hold is written down with its reason,** as `left`.
   It is never bent into a link.

Decisions 1 to 6 only add. The six examples of the prototype stay valid,
except that each `relates` still has to say what it `affects`.

## The five

Each file starts with the sentences a person from that field would say. Each sentence names the boxes, links and rules that
hold it, and what it `needed` that the prototype doesn't have.

| File | Picked for | Source |
| --- | --- | --- |
| [custody-calendar](domains/custody-calendar.json) | consent, secrets, an outside authority. It already failed | GOV.UK, Children Act 1989 s.8 (England) |
| [bridge-evening](domains/bridge-evening.json) | a game: turns, hidden cards, partners, a referee | Laws of Duplicate Bridge 2017 |
| [dutch-objection](domains/dutch-objection.json) | a legal procedure: dates, duties, exceptions, mandates | Awb, official text in Dutch |
| [shared-kiln](domains/shared-kiln.json) | a physical process: heat does the work | Orton, Digitalfire |
| [food-label](domains/food-label.json) | computed facts, one from the other | Regulation (EU) No 1169/2011 |

The source stands at each rule. **No lawyer checked the law** in the custody,
objection and food files, and no expert checked the other two. A rule without a
source, the examples at the rules and what was "seen" are ours, made up.

## Missing link kinds

| Wished for | The sentence that needed it | Decision | Why |
| --- | --- | --- | --- |
| `agrees to` | "Both parents must agree before a swap counts." Also a longer delay in the objection, and playing on after a bridge claim | **Add** | Two `does` links mean either one. The engine can now ask who must say yes, and what happens on silence |
| `must not see` | "He must never see where I live now." Also other hands in bridge, and documents kept back | **Add** | The engine can look for a way it leaks: an action that reads the thing and tells that person |
| `acts for` | "Dummy plays the cards declarer names. It is declarer's play." Also a mandate and a lawyer | **Add** | It decides whose act it is, whose yes counts and who may be told |
| `computed from` | "Who has the children today?" and "If there is wheat in the flour there is wheat in the cake." In all five | **Add** | A computed thing was reported as never made. Now a change of the schedule reaches it |
| person to person | "These are our children; Gran is not a parent." Also partners in bridge | **Widen `relates`** | The verb differs per domain, and the engine does the same for each |
| person to thing | "That pot is mine." "My name is on it, so I answer for it." | **Widen `relates`** | The same. `owns` stays for the part that keeps the data |
| issued by | "The order was issued by the court." | Leave out | The court, an outside actor, *does* "Make an order", which *changes* the order. That also has a date and a cause |
| beats | "The order beats our own schedule." | Rule | Which one wins has conditions: parents may agree on something else than the order, but can't enforce it |
| binds, limits | "We may still agree on something else than the order says." | Rule | `reads` already carries the change; what is allowed is a sentence |
| must not do | "Dummy must not take part in the play." "Whoever prepared the decision should not hear you." | Rule | Only who has a `does` link does it. The second is about one person in two roles, which boxes for roles can't show |
| comes first | "First the bisque firing, then you glaze." "First object, then go to court." | State | `changes: bisque > glazed` says it: a pot that isn't bisque can't be glazed |
| within, not before | "You have six weeks." "Two weeks after that you can go to court." | Field `time` | A date is data on `leads to`. A date people talk about ("the last day") is a computed thing |
| has to, may | "They must decide; you may object." | Field `must` | The same act, with another weight |
| does not stop | "Objecting does not stop the decision." | Rule | A link that isn't there says nothing. People expect the opposite, so it has to be said |
| takes the place of | "The new decision takes the place of the old one." | `relates` | The verb is enough |
| makes more of | "The cone does not measure heat but heat and time together." | Action by nature | "The kiln heats the pots" changes the heat-work. Nobody has to do it |
| not together | "Never earthenware in a stoneware firing." | Rule | It is about two pots in one load, and that needs an example |
| except when | "Too late is too late, unless you really could not help it." | Same rule | An exception apart from its rule gets lost |
| one of the two | "You may take it from the lab or work it out." | `when` on the link | The links that apply are the ones whose condition holds |

Six sentences are held by nothing, on purpose: fair to both, a hesitation that
tells something, good company, a reasonable decision, a glaze with depth, a
home-made look. They are feelings, taste or an open norm.

## Computed things

```json
{"id": "today", "plane": "exists", "name": "Who has the children on a day", "origin": "computed",
 "how": "Take the schedule in force on that day, or the days of the order where there is one; an agreed swap for that day goes on top."}
{"from": "today", "kind": "computed from", "to": "schedule"}
{"from": "today", "kind": "computed from", "to": "swap", "when": "it is agreed"}
```

- `how` is a sentence. The exact answer is tested by the example at a rule: 10 g
  fat, 50 g carbohydrate, 8 g protein and 3 g fibre are 1380 kJ.
- A **role** can be computed: nobody knows who declarer is until the bidding ends.
- A person can overrule a computed value: their decision is a thing it is also
  computed from (the ruling in bridge), never an edit of the result.
- A copy that must not move, such as a printed label, is a made thing with a
  `relates` from the computed one.

## Seen, but never planned

```json
{"at": 1, "where": "live", "seen": "unplanned", "say": "The temperature rises 40 °C while no firing is running",
 "near": ["temperature", "reading", "firing"], "value": "twice in a week, at night", "because": "..."}
```

`unexpected` stays for a planned link that behaves differently. `unplanned` has
no link to hang on: a stranger may have no box, so it takes a sentence and what is near.
Each file has one or two, all made up. The engine lists them; it adds nothing by itself.

## What the engine said

`node docs/plans/done/ontology/domains/check.js <engine.js>` runs the prototype
engine of commit `69493c1` as it is, and again with the decisions above. Its first lines
say how to get the engine.

| File | Boxes, links | Sentences | Prototype as it is: links refused | gaps, of them untrue | With the decisions: links refused | gaps | Questions | Unplanned |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| bridge-evening.json | 36, 113 | 14 | 28 | 14, 14 | 0 | 0 | 2 | 1 |
| custody-calendar.json | 28, 82 | 14 | 9 | 6, 5 | 0 | 0 | 2 | 1 |
| dutch-objection.json | 36, 100 | 15 | 13 | 9, 9 | 0 | 0 | 3 | 1 |
| food-label.json | 37, 98 | 12 | 22 | 17, 15 | 0 | 2 | 2 | 1 |
| shared-kiln.json | 38, 102 | 14 | 7 | 11, 11 | 0 | 0 | 2 | 2 |

- **Refused** is a link kind it doesn't know, or `relates` from a person. For the
  "as it is" gaps those links were left out first.
- **Untrue** gaps are "nothing ever makes this" and "no part keeps this" about a
  computed thing or a thing in the world. With the decisions there are none.
- **The checks found real things.** The objection file had no goal for keeping a
  document back; now it has one. Nobody had asked whether a decision may rest on a
  document you can't read; now that is Q3. Two gaps stay in the food file: nobody
  said that the maker wants to sell.
- **Few gaps is not proof.** One author wrote the sentences, the files and the
  added checks, and the checks see shape only.

For #807:

- **What breaks reaches too far.** A changed swap reaches all 27 other boxes of the
  custody file in seven steps, past step 3 through people who are only told. Show the
  first two or three steps, or stop at such a person.
- `must not see` is checked one action deep. A computed thing can leak what it was
  computed from, and nothing looks at that yet.
- A condition such as "it is the other parent's" is about one person and one
  thing. The files describe kinds, not cases, so the engine can only say "maybe".
