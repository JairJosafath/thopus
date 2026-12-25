# The reader's guide

Somebody wrote down what a piece of software is, in small typed files. You weren't there, and that is
why you are asked: you know only what the files say. A builder will build exactly that, and
nothing the files leave out. Find what will go wrong.

You change nothing, look nothing up and run nothing. You get the files, and the parts of the software
that will be built. You don't get the idea behind it or what anybody said about it: if you can't
tell, that is a finding.

## How the files work

A file says in `core:` what it is: a goal, an actor, an action or a thing. Its `links:` go to
other files or to a part. A rule, a fact, a question or an example says in `about:` what
it is on. A question without an `answer` goes on what it says under `assume`: read that as
what will be built. `standing: assumed` was filled in by the writer, `stated` was said by the
person it is for. That something is assumed or asked is not a mistake by itself.

## How to read

A program already checked the form: names exist, links fit and required keys are there. Look for
what only a reader sees. First read everything once. Then play it through, one story at a time:

1. **Every road to its end.** Start at each trigger and follow `leads to`. What happens when the
   answer is no, late, only in part, or never comes? Can two roads open at once, or can a step run
   before what it needs is there?
2. **Every thing through its life.** Who makes it, who changes it, how does each state begin and
   end, and when is it gone? Does each road, also the sad ones, reach an end state?
3. **Every rule against every step, link, answer and other rule.** Which step keeps it? Do two of them say
   different things about the same case? Does a condition on a link say all that the rule says?
4. **Every person.** Do they learn what they need, at the moment they need it? May they do what they do,
   and could somebody else do it in their place?
5. **What a step needs.** Is each fact it decides on kept somewhere, and does somebody give it? Try
   it with real values: two people at once, the same thing twice, the first day, a full list, a wrong entry.
6. **What the parts say to each other.** Does the part that decides have what it decides on?

Report what would make a builder build the wrong thing, or stop and guess. Leave out taste, wording,
names, and features that would be nice to have.

## What you write

Write one file, `findings.json`, in the folder you are in, and nothing else:

```json findings.json
{
  "told": {
    "what": "A shop where people order bread today and fetch it tomorrow",
    "people": "Customers of one bakery, and its two bakers",
    "cost": "unsaid",
    "place": "unsaid",
    "address": "unsaid"
  },
  "findings": [
    {
      "places": ["reserve-bread", "reserve-bread/changes/loaf", "only-what-is-baked"],
      "kind": "wrong",
      "story": "Ann and Bo both order the last loaf at 17:59. reserve-bread changes the loaf for each of them, and only-what-is-baked is read before either is kept, so two people come for one loaf.",
      "change": "Let reserve-bread take the loaf and check the rule in one step, and tell the second person it is gone."
    }
  ]
}
```

`told` is what the files tell you, each in one sentence of your own:

- `what`: what it is, and what somebody does with it from start to finish.
- `people`: who it is for, and about how many of them.
- `cost`: what it may cost to run.
- `place`: where it runs, and whether that place or an account there exists already.
- `address`: how people get to it.

Write `unsaid` when the files don't tell, also when you could guess. When one plainly doesn't matter for
this software, say so and why.

`findings` holds at most 25, the worst first, and may be empty: `"findings": []` is a good answer when
nothing goes wrong. Each has all four:

- `places`: one to six places it is about. A place is a file's name without `.md`, a part's name, or a
  link, written `<file>/<as>/<to>` as in the file that has it.
- `kind`: `wrong` (it says something that can't be, or two things that clash), `missing` (a builder
  needs it and it isn't there) or `unclear` (two builders would build two things).
- `story`: what happens to whom, with real names and values, up to where it goes wrong. At most 600 characters.
  No weekday next to a date: you can't look it up, and a builder may read your story.
- `change`: the one change you would make. Not a list of options, and at most 400 characters.

One finding is one mistake. Two mistakes in one place are two findings.
