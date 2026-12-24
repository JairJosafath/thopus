// Takes a logo from a checkout of theSVG (https://github.com/JairJosafath/thesvg)
// into static/logos, byte for byte, and lists it in static/logos/logos.yaml.
//
//   node draw/add-logo.mjs THESVG SLUG[:VARIANT[:DARK VARIANT]] ID NAME...
//
// With no dark variant a logo that is too dark for the dark theme gets
// "tile: true" by hand: it then stands on a light tile there.
import fs from 'node:fs';
import path from 'node:path';
import { parseDocument } from 'yaml';

const [from, what, id, ...names] = process.argv.slice(2);
if (!names.length) throw new Error('usage: node draw/add-logo.mjs THESVG SLUG[:VARIANT[:DARK]] ID NAME...');
const [slug, variant = 'default', dark] = what.split(':');
const to = path.join(import.meta.dirname, '../../static/logos');
const icon = JSON.parse(fs.readFileSync(path.join(from, 'src/data/icons.json'), 'utf8')).find((i) => i.slug === slug);
if (!icon) throw new Error(`theSVG has no ${slug}`);
const list = path.join(to, 'logos.yaml');
const doc = parseDocument(fs.readFileSync(list, 'utf8'));
if (doc.toJS()?.some((l) => l.id === id)) throw new Error(`${id} is in logos.yaml already`);
const entry = { id, names, file: `${id}.svg` };
fs.copyFileSync(path.join(from, 'public/icons', slug, `${variant}.svg`), path.join(to, entry.file));
if (dark) {
  entry.dark = `${id}-dark.svg`;
  fs.copyFileSync(path.join(from, 'public/icons', slug, `${dark}.svg`), path.join(to, entry.dark));
}
entry.from = dark ? `${slug}: ${variant}, ${dark}` : `${slug}: ${variant}`;
entry.license = icon.license ?? 'none given';
entry.owner = icon.url;
const node = doc.createNode(entry);
node.spaceBefore = true;
node.get('names').flow = true;
doc.add(node);
fs.writeFileSync(list, doc.toString({ lineWidth: 0 }));
