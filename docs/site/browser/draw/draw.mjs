// Draws docs/drawings/*.yaml: for each source the Excalidraw file and the
// pictures of the site. docs/dev/drawings.md is its page, and
// "go run . draw" in docs/site runs it.
//
//   node draw/draw.mjs [--out DIR] [NAME...]
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { build } from 'esbuild';
import { chromium } from 'playwright';
import { parse } from 'yaml';

const here = import.meta.dirname;
const root = path.join(here, '../../../..');
const statics = path.join(here, '../../static');
export const DRAWINGS = path.join(root, 'docs/drawings');
const INTER = path.join(statics, 'fonts/inter-latin-wght-normal.woff2');
const PARTS = { wide: '.svg', 'wide-dark': '-dark.svg', phone: '-phone.svg', 'phone-dark': '-phone-dark.svg' };
const sha = (b) => createHash('sha256').update(b).digest('hex');

// One hash of several files of a folder, with their names.
const shaOf = (dir, names) => sha(names.map((n) => `${n}\0${sha(fs.readFileSync(path.join(dir, n)))}\n`).join(''));

// The files that decide what a source looks like. internal/drawings has the
// same rule: every .js here but the tests.
export function kitHash() {
  return shaOf(here, fs.readdirSync(here).filter((n) => n.endsWith('.js') && !n.endsWith('.test.js')).sort());
}

// sign writes in the text what it was made of, and a hash of itself.
function sign(text, stamp) {
  const blank = text.replace('@STAMP@', JSON.stringify(stamp).slice(1, -1));
  return blank.replace('"self":""', `"self":"${sha(blank)}"`);
}

function art() {
  const ratio = (svg) => {
    const box = svg.match(/viewBox="([^"]+)"/)?.[1].trim().split(/[\s,]+/).map(Number);
    const n = (k) => Number(svg.match(new RegExp(`<svg\\b[^>]*?\\s${k}="([\\d.]+)`))?.[1]);
    return box ? box[2] / box[3] : n('width') / n('height') || 1;
  };
  const get = (f) => fs.readFileSync(path.join(statics, f), 'utf8');
  const logos = parse(get('logos/logos.yaml')).filter((l) => !l.without).map((l) => {
    const svg = get(`logos/${l.file}`);
    return { ...l, key: `logo ${l.id}`, name: l.names[0], svg, darkSvg: l.dark && get(`logos/${l.dark}`), ratio: ratio(svg), files: [l.file, l.dark].filter(Boolean).map((f) => `logos/${f}`) };
  });
  const icons = {};
  for (const f of fs.readdirSync(path.join(statics, 'icons'))) {
    if (!f.endsWith('.svg')) continue;
    const id = f.slice(0, -4);
    icons[id] = { id, key: `icon ${id}`, name: '', icon: true, svg: get(`icons/${f}`), ratio: 1, files: [`icons/${f}`] };
  }
  return [logos, icons];
}

// open starts the browser with the kit in it, on files of this machine alone.
export async function open(env = {}) {
  const bundle = await build({
    entryPoints: [path.join(here, 'page.js')], bundle: true, format: 'esm', splitting: true, write: false, outdir: '/kit', minify: true,
    define: { 'process.env.NODE_ENV': '"production"', 'process.env.IS_PREACT': '"false"' }, external: ['@excalidraw/mermaid-to-excalidraw'], logLevel: 'error',
  });
  const files = new Map(bundle.outputFiles.map((f) => [f.path, f.contents]));
  const lib = path.join(here, '../node_modules/@excalidraw/excalidraw/dist/prod/fonts');
  // The widths come from the fonts alone, so any recent Chromium draws the same,
  // however its machine draws letters.
  const other = [process.env.CHROMIUM, path.join(process.env.PLAYWRIGHT_BROWSERS_PATH ?? '/none', 'chromium')].find((f) => f && fs.existsSync(f));
  const browser = await chromium.launch({ executablePath: other, env: { ...process.env, ...env } }).catch((e) => {
    throw new Error(`no browser to draw with: run "npx playwright install chromium" in docs/site/browser, or name one with CHROMIUM (${e.message.split('\n')[0]})`);
  });
  const page = await browser.newPage();
  await page.route('**/*', (r) => {
    const p = decodeURIComponent(new URL(r.request().url()).pathname);
    if (p === '/') return r.fulfill({ contentType: 'text/html', body: '<!doctype html><script>window.EXCALIDRAW_ASSET_PATH = "http://kit.localhost/"</script>' });
    if (files.has(p)) return r.fulfill({ contentType: 'text/javascript', body: Buffer.from(files.get(p)) });
    // Excalidraw takes Inter for its Nunito, and puts the letters in use in a picture.
    const font = p.startsWith('/fonts/Nunito/') ? INTER : path.join(lib, p.replace(/^\/fonts\//, ''));
    if (p.startsWith('/fonts/') && fs.existsSync(font)) return r.fulfill({ contentType: 'font/woff2', body: fs.readFileSync(font) });
    return r.fulfill({ status: 404 });
  });
  await page.goto('http://kit.localhost/');
  await page.evaluate(() => import('/kit/page.js'));
  await page.evaluate((f) => window.kit.prepare(f), { 6: [{ url: '/fonts/Nunito/inter', weight: '100 900' }], 3: [{ url: '/fonts/Cascadia/CascadiaCode-Regular.woff2' }] });
  const [logos, icons] = art(), kit = kitHash();
  return {
    close: () => browser.close(),
    // draw gives the faults of a source, or its files by their names.
    async draw(file) {
      const name = path.basename(file, '.yaml'), text = fs.readFileSync(file);
      let source;
      try { source = parse(text.toString()); } catch (e) { return { faults: [e.message.split('\n')[0]] }; }
      const of = source?.of === undefined ? null : path.join(DRAWINGS, `${path.basename(String(source.of))}.yaml`);
      const under = of && fs.existsSync(of) ? fs.readFileSync(of) : null;
      let base = null;
      try { base = under && parse(under.toString()); } catch (e) { return { faults: [`${source.of}.yaml: ${e.message.split('\n')[0]}`] }; }
      const { faults, out, alt, words, used } = await page.evaluate(([s, b, l, i]) => window.kit.draw(s, b, l, i), [source, base, logos, icons]);
      if (faults.length) return { faults, out };
      const made = Object.keys(PARTS).filter((k) => out[k]);
      const art = [...new Set(used)].sort();
      const from = under ? { of: path.basename(of, '.yaml'), source: sha(sha(text) + sha(under)) } : { source: sha(text) };
      const stamp = { drawing: name, ...from, kit, look: shaOf(statics, art), self: '', files: ['.excalidraw', ...made.map((k) => PARTS[k])], art };
      const files = {};
      for (const k of made) files[name + PARTS[k]] = sign(out[k].replace(/<metadata(\/>|>\s*<\/metadata>)/, '<metadata>{@STAMP@}</metadata>'), stamp) + '\n';
      files[`${name}.excalidraw`] = sign(JSON.stringify(out.scene, null, 1).replace(/^\{/, '{"thopus": {@STAMP@},'), stamp) + '\n';
      return { faults, files, alt, words };
    },
  };
}

async function main(args) {
  let to = DRAWINGS;
  if (args[0] === '--out') { to = path.resolve(args[1]); args = args.slice(2); }
  const names = args.length ? args.map((a) => path.basename(a).replace(/\.\w+$/, '')) : fs.readdirSync(DRAWINGS).filter((f) => f.endsWith('.yaml')).map((f) => f.slice(0, -5));
  const kit = await open();
  let bad = false;
  for (const name of names) {
    const file = path.join(DRAWINGS, `${name}.yaml`);
    if (!fs.existsSync(file)) { console.error(`docs/drawings/${name}.yaml does not exist`); bad = true; continue; }
    const { faults, files, alt, words, out } = await kit.draw(file);
    if (faults.length) {
      bad = true;
      console.error(`docs/drawings/${name}.yaml: not drawn, ${faults.length} to fix\n${faults.map((f) => `  ${f}`).join('\n')}`);
      if (faults.every((f) => f.startsWith('on a phone'))) console.error('  The wide one is fine. Give the phone its own arrangement with "phone: {draw: [...]}", or "phone: wide" to let it scroll.');
      if (process.env.DRAW_ANYWAY && out) for (const k of Object.keys(PARTS)) if (out[k]) fs.writeFileSync(path.join(to, `bad-${name}${PARTS[k]}`), out[k]);
      continue;
    }
    for (const part of ['.excalidraw', ...Object.values(PARTS)]) fs.rmSync(path.join(to, name + part), { force: true });
    for (const [f, text] of Object.entries(files)) fs.writeFileSync(path.join(to, f), text);
    const kb = Math.round(files[`${name}.svg`].length / 1024);
    console.log(`docs/drawings/${name}: ${Object.keys(files).length} files, ${words} words, the picture ${kb} KB\n  ![${alt}](drawings/${name}.svg)`);
  }
  await kit.close();
  if (bad) process.exitCode = 1;
}
if (process.argv[1] === import.meta.filename) await main(process.argv.slice(2));
