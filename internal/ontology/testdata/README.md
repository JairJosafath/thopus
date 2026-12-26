# Test data of the ontology engine

- `examples/` holds the ontologies the research made: six ideas, and the
  deposit example after round 1, 2 and 3 and with the corrections of a fresh
  reader (`deposit.back`).
- `gaps/` holds what the research's prototype finds missing in each, in its
  order. The six are looked at in `live`, up to moment 4.

Both come from `docs/ontology-research/prototype` at commit `69493c1`. The
examples are its files without `key`, `change` and `story`, which belong to the
research's explorer page and say nothing about the idea. The gaps are the
output of its `engine.js` (`Onto.at(o).holes(...)`), not of the Go engine: a
test that fails against them found a difference, so don't regenerate them from
Go.

The research wrote an idea as one JSON file, with a part as a box. The engine
reads typed Markdown files, and a part is a Unit. `research_test.go` turns the
one into the other: links to the parts are turned round (`performs` becomes
`performed by`, `owns` becomes `kept by`), a `relates` that doesn't say which
end it affects gets the prototype's own answer, and what the engine has no word
for goes in a box's text or is dropped. The five domains of #802 are read the
same way, from `docs/plans/done/ontology/domains`.
