// The flow, played in the picture's own CSS: a dot runs along each link in
// turn, and the shape it reaches lights up. Nothing moves for a reader who
// asked for less motion: the picture is whole without it.
import { ROUND } from './theme.js';

const HOP = 1.5, REST = 1.6;

export function play(spec, theme, pad) {
  const { play: hops } = spec;
  if (!hops.length) return { style: '', shapes: '' };
  const total = hops.length * HOP + REST;
  const at = (s) => `${((s / total) * 100).toFixed(2)}%`;
  let style = '.dot,.glow{opacity:0;animation-duration:' + total.toFixed(1) + 's;animation-iteration-count:infinite}', shapes = '';
  hops.forEach((l, i) => {
    const s = i * HOP, ink = theme[l.toNode.role][2], n = l.toNode;
    style += `@keyframes d${i}{0%,${at(s)}{opacity:0;offset-distance:0%;animation-timing-function:ease-in-out}${at(s + 0.1)}{opacity:1}${at(s + 0.95)}{opacity:1;offset-distance:100%}${at(s + 1.05)},100%{opacity:0;offset-distance:100%}}`;
    style += `@keyframes g${i}{0%,${at(s + 0.85)}{opacity:0}${at(s + 1.1)}{opacity:.55}${at(s + HOP + 0.3)}{opacity:.55}${at(s + HOP + 0.8)},100%{opacity:0}}`;
    style += `.d${i}{offset-path:path("${path(l.points, pad)}");animation-name:d${i}}.g${i}{animation-name:g${i}}`;
    const r = ROUND + 3;
    shapes += n.kind === 'decision'
      ? `<path class="glow g${i}" d="M${n.x + pad + n.w / 2} ${n.y + pad - 5}l${n.w / 2 + 5} ${n.h / 2 + 5} ${-n.w / 2 - 5} ${n.h / 2 + 5} ${-n.w / 2 - 5} ${-n.h / 2 - 5}z" fill="none" stroke="${ink}" stroke-width="3" stroke-linejoin="round"/>`
      : `<rect class="glow g${i}" x="${(n.x + pad - 3).toFixed(1)}" y="${(n.y + pad - 3).toFixed(1)}" width="${(n.w + 6).toFixed(1)}" height="${(n.h + 6).toFixed(1)}" rx="${r.toFixed(1)}" fill="none" stroke="${ink}" stroke-width="3"/>`;
    shapes += `<circle class="dot d${i}" r="5" fill="${ink}" stroke="${theme.page}" stroke-width="1.5"/>`;
  });
  return { style: `${style}@media (prefers-reduced-motion:reduce){.dot,.glow{animation:none;display:none}}`, shapes: `<g>${shapes}</g>` };
}

function path(points, pad) {
  const P = points.map(([x, y]) => [x + pad, y + pad]), f = (v) => v.toFixed(1);
  let d = `M${f(P[0][0])} ${f(P[0][1])}`;
  for (let i = 1; i < P.length; i++) {
    const [a, b, c] = [P[i - 1], P[i], P[i + 1]];
    if (!c) { d += `L${f(b[0])} ${f(b[1])}`; break; }
    const r = Math.min(16, Math.hypot(b[0] - a[0], b[1] - a[1]) / 2, Math.hypot(c[0] - b[0], c[1] - b[1]) / 2);
    const to = (p) => { const l = Math.hypot(p[0] - b[0], p[1] - b[1]); return `${f(b[0] + ((p[0] - b[0]) / l) * r)} ${f(b[1] + ((p[1] - b[1]) / l) * r)}`; };
    d += `L${to(a)}Q${f(b[0])} ${f(b[1])} ${to(c)}`;
  }
  return d;
}
