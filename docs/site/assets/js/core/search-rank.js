// Puts guides above reference pages in the search results. The theme ranks by
// how often a page has the words, and a reference has them all, many times.
// A page whose title is the query stays first, and a guide comes before a
// reference page only when one of its passages has every word of the query, so
// that a field's or a flag's name still finds the reference.
document.addEventListener('DOMContentLoaded', () => {
  const engine = window.hextraSearch;
  if (!engine) return;
  const reference = new Set({{ apply (where site.Pages "Params.diataxis" "reference") "partial" "address.html" "." | jsonify }});
  const words = (text) => text.toLowerCase().match(/[\p{L}\p{N}]+/gu) ?? [];

  function rank(group, query) {
    if (words(group.title).join(' ') === query.join(' ')) return 0;
    const whole = group.matches.some((match) => {
      const found = words(`${group.title} ${match.title} ${match.content}`);
      return query.every((word) => found.some((w) => w.startsWith(word)));
    });
    if (!whole) return 3;
    return reference.has(group.route) ? 2 : 1;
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
