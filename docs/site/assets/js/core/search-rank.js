// Puts the page a reader most likely wants first. The theme ranks by how often
// a page has the words, and a reference has them all, many times. Here a page
// whose title is the query comes first, then the pages with every word of it
// in the title, in a heading, and in one passage. A reference, and what is
// written for contributors, count by their title or else come after every
// guide, so that a field's or a flag's name still finds the reference.
document.addEventListener('DOMContentLoaded', () => {
  const engine = window.hextraSearch;
  if (!engine) return;
  const reference = new Set({{ apply (where site.Pages "Params.diataxis" "reference") "partial" "address.html" "." | jsonify }});
  const contribute = new Set({{ apply (where site.Pages "Section" "contribute") "partial" "address.html" "." | jsonify }});
  const words = (text) => text.toLowerCase().match(/[\p{L}\p{N}]+/gu) ?? [];

  function rank(group, query) {
    const has = (text) => {
      const found = words(text);
      return query.every((word) => found.some((w) => w.startsWith(word)));
    };
    const { title, matches, route } = group;
    const kind = contribute.has(route) ? 2 : reference.has(route) ? 1 : 0;
    if (words(title).join(' ') === query.join(' ')) return 0;
    if (has(title)) return 1 + kind;
    if (!matches.some((m) => has(`${title} ${m.title} ${m.content}`))) return 8;
    if (kind) return 5 + kind;
    return matches.some((m) => has(`${title} ${m.title}`)) ? 4 : 5;
  }

  const search = engine.search;
  engine.search = async (text) => {
    const query = words(text);
    const groups = await search(text);
    return groups
      .map((group) => ({ group, rank: rank(group, query) }))
      .sort((a, b) => a.rank - b.rank)
      .slice(0, 20)
      .map(({ group }) => group);
  };
});
