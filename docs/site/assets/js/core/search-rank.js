// Puts the page a reader most likely wants first. The theme ranks by how often
// a page has the words, and a reference has them all, many times. Here a page
// whose title is the query comes first, then the pages with every word of it
// in the title, in a heading, and in one passage; of two such pages the one
// whose title has more of the query's words, and fewer others, comes first.
// The reference section comes after every guide that has the words, the page
// called by them first: a guide says "framework" to teach it, the reference to
// list its fields. Two words or more that are all in the title of a reference
// page (helm values) ask for that page, so it comes after the guides called by
// them only. A name that is written as only a field, a value or a flag is
// (spec.budgetUSD, budgetUSD, --max-agents) finds its place in the reference
// before all else, that of the kind that people write most first. What is
// written for contributors counts by its title or else comes last. The words
// that nav/ gives a page (search) find it though its text has none of them.
// They count as its title when they are the query, and just less than a title
// when the query is only a part of them: in, of "sign in", asks for Install.
document.addEventListener('DOMContentLoaded', () => {
  const engine = window.hextraSearch;
  if (!engine) return;
  const reference = new Set({{ apply (where site.Pages "Section" "reference") "partial" "address.html" "." | jsonify }});
  const contribute = new Set({{ apply (where site.Pages "Section" "contribute") "partial" "address.html" "." | jsonify }});
  {{- $wanted := dict }}
  {{- range $page := site.RegularPages }}{{ with .Params.search }}
    {{- $wanted = merge $wanted (dict $page.RelPermalink (dict "title" $page.LinkTitle "text" $page.Description "parent" $page.Parent.LinkTitle "words" .)) }}
  {{- end }}{{ end }}
  const wanted = new Map(Object.entries({{ $wanted | jsonify }}));
  const kinds = ['crew', 'unit', 'problem', 'agent', 'task'];
  const words = (text) => text.toLowerCase().match(/[\p{L}\p{N}]+/gu) ?? [];

  const same = (a, b) => a.join(' ') === b.join(' ');
  const written = (text) => /^\S*([.-][a-z]|[a-z][A-Z])\S*$/.test(text.trim());

  const starts = (text, query) => {
    const found = words(text);
    return query.length > 0 && query.every((word) => found.some((w) => w.startsWith(word)));
  };

  function rank({ title, matches, route }, query, name) {
    const has = (text) => starts(text, query);
    const called = same(words(title), query);
    const asked = wanted.get(route)?.words ?? [];
    const passage = matches.some((m) => has(`${title} ${m.title} ${m.content}`));
    if (reference.has(route)) {
      const kind = kinds.indexOf(route.match(/\/resources\/(\w+)\/$/)?.[1]);
      const order = (kind < 0 ? kinds.length : kind) / 100;
      if (name && matches.some((m) => same(words(m.title).slice(-query.length), query))) return order;
      if (name && matches.some((m) => words(m.content).join(' ').includes(query.join(' ')))) return 0.5 + order;
      if (asked.some((text) => same(words(text), query))) return 1.5;
      if (query.length > 1 && has(title)) return 3;
      if (called) return 7;
      return has(title) ? 8 : passage ? 9 : 11;
    }
    const contributes = contribute.has(route);
    if (called || asked.some((text) => same(words(text), query))) return 1;
    if (has(title)) return contributes ? 3 : 2;
    if (asked.some(has)) return 2.1;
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
    for (const [route, page] of wanted) {
      if (groups.some((g) => g.route === route) || !page.words.some((w) => starts(w, query))) continue;
      const id = `hextra-search-opt-${route}`;
      const match = { id: `${id}#`, route, title: page.title, content: page.text };
      groups.push({ id, route, title: page.title, breadcrumbs: [page.parent], matches: [match] });
    }
    const found = groups
      .map((group) => ({ group, rank: rank(group, query, written(text)) }))
      .sort((a, b) => a.rank - b.rank);
    // Many guides may have the word. They don't push out the page it names.
    const named = found.findIndex((f) => f.rank === 7);
    if (named >= most) found.splice(most - 1, 0, ...found.splice(named, 1));
    return found.slice(0, most).map(({ group }) => group);
  };
});
