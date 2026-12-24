// The logos and icons a drawing can use, and the names that call for one.
export function gallery(logos, icons) {
  const byId = new Map(logos.map((l) => [l.id, l]));
  const names = logos.filter((l) => l.text !== false).flatMap((l) => l.names.map((n) => [n, l])).sort((a, b) => b[0].length - a[0].length);
  // As internal/logos finds them in the pages: whole words, as they are written.
  const re = new RegExp(`(?<![\\w./@-])(?:${names.map(([n]) => n.replace(/[.*+?^${}()|[\]\\]/g, '\\$&').replace(/ /g, '\\s+')).join('|')})(?![\\w/@-]|\\.\\w)`, 'g');
  const of = new Map(names);
  const loose = new RegExp(re.source, 'gi');
  return {
    // wrong lists names such as Github, each with how it is written. A name in
    // small or in capital letters alone is a label or a setting.
    wrong(text) {
      return [...text.matchAll(loose)].map((m) => m[0].replace(/\s+/g, ' ')).filter((w) => !of.has(w) && w[0] !== w[0].toLowerCase() && w !== w.toUpperCase())
        .map((w) => [w, names.find(([n]) => n.toLowerCase() === w.toLowerCase())[0]]);
    },
    find(id, also = {}) {
      return byId.get(id) ?? icons[also[id] ?? id] ?? names.find(([n]) => n.toLowerCase() === String(id).toLowerCase())?.[1];
    },
    named(text) { return [...new Set([...text.matchAll(re)].filter((m) => { const other = of.get(m[0].replace(/\s+/g, ' ')).beside?.[m[0]]; return !other || text.includes(other); }).map((m) => of.get(m[0].replace(/\s+/g, ' '))))]; },
  };
}
