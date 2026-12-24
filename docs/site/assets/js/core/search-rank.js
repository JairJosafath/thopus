// Puts the page a reader most likely wants first. The theme ranks by how often
// a page has the words, and a reference has them all, many times. Here a page
// whose title is the query comes first, then the pages with every word of it
// in the title, in a heading, and in one passage; of two such pages the one
// whose title has more of the query's words, and fewer others, comes first. The reference section comes
// after every guide that has the words, the page called by them first: a guide
// says "framework" to teach it, the reference to list its fields. Two words or
// more that are all in the title of a reference page (helm values) ask for that
// page, so it comes after the guides called by them only. A name that is
// written as only a field, a value or a flag is (spec.budgetUSD, budgetUSD,
// --max-agents) finds its place in the reference before all else. What is
// written for contributors counts by its title or else comes last.
document.addEventListener('DOMContentLoaded', () => {
  const engine = window.hextraSearch;
  if (!engine) return;
  const reference = new Set({{ apply (where site.Pages "Section" "reference") "partial" "address.html" "." | jsonify }});
  const contribute = new Set({{ apply (where site.Pages "Section" "contribute") "partial" "address.html" "." | jsonify }});
  const words = (text) => text.toLowerCase().match(/[\p{L}\p{N}]+/gu) ?? [];

  const same = (a, b) => a.join(' ') === b.join(' ');
  const written = (text) => /^\S*([.-][a-z]|[a-z][A-Z])\S*$/.test(text.trim());

  function rank({ title, matches, route }, query, name) {
    const has = (text) => {
      const found = words(text);
      return query.every((word) => found.some((w) => w.startsWith(word)));
    };
    const called = same(words(title), query);
    const passage = matches.some((m) => has(`${title} ${m.title} ${m.content}`));
    if (reference.has(route)) {
      if (name && matches.some((m) => same(words(m.title).slice(-query.length), query))) return 0;
      if (name && matches.some((m) => words(m.content).join(' ').includes(query.join(' ')))) return 0.5;
      if (query.length > 1 && has(title)) return 3;
      if (called) return 7;
      return has(title) ? 8 : passage ? 9 : 11;
    }
    const contributes = contribute.has(route);
    if (called) return 1;
    if (has(title)) return contributes ? 3 : 2;
    if (!passage) return 11;
    if (contributes) return 10;
    const others = words(title).filter((w) => !query.includes(w)).length / words(title).length;
    return (matches.some((m) => has(`${title} ${m.title}`)) ? 4 : 5) + others / 2;
  }

  const most = 20;
  const search = engine.search;
  engine.search = async (text) => {
    const query = words(text);
    const groups = await search(text);
    const found = groups
      .map((group) => ({ group, rank: rank(group, query, written(text)) }))
      .sort((a, b) => a.rank - b.rank);
    // Many guides may have the word. They don't push out the page it names.
    const named = found.findIndex((f) => f.rank === 7);
    if (named >= most) found.splice(most - 1, 0, ...found.splice(named, 1));
    return found.slice(0, most).map(({ group }) => group);
  };
});
