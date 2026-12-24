// The logos and icons a drawing can use, and the names that call for one.
export function gallery(logos, icons) {
  const byId = new Map(logos.map((l) => [l.id, l]));
  const names = logos.filter((l) => l.text !== false).flatMap((l) => l.names.map((n) => [n, l])).sort((a, b) => b[0].length - a[0].length);
  // As internal/logos finds them in the pages: whole words, as they are written.
  const re = new RegExp(`(?<![\\w./@-])(?:${names.map(([n]) => n.replace(/[.*+?^${}()|[\]\\]/g, '\\$&').replace(/ /g, '\\s+')).join('|')})(?![\\w/@-]|\\.\\w)`, 'g');
  const of = new Map(names);
  return {
    find(id, also = {}) {
      return byId.get(id) ?? icons[also[id] ?? id] ?? names.find(([n]) => n.toLowerCase() === String(id).toLowerCase())?.[1];
    },
    named(text) { return [...new Set([...text.matchAll(re)].map((m) => of.get(m[0].replace(/\s+/g, ' '))))]; },
  };
}
