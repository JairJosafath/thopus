// Marks in "On this page" the heading whose text is being read: the last one
// above a line at 30% of the window. In place of the theme's, which marks one
// only as it comes into view, so that it is wrong for who scrolls up.
document.addEventListener('DOMContentLoaded', () => {
  const box = document.querySelector('.hextra-toc > div');
  const parts = [...(box?.querySelectorAll('a[href^="#"]') ?? [])].flatMap((link) => {
    const target = document.getElementById(decodeURIComponent(link.hash.slice(1)));
    // The theme's id is on a span above its heading.
    return target ? [{ link, heading: target.closest('h1, h2, h3, h4, h5, h6') ?? target }] : [];
  });
  if (!parts.length) return;

  let marked;
  let chosen; // the heading that a link led to, until the reader scrolls on
  function mark() {
    // Over the last screen the line moves down to the window's end, so that the
    // last headings get their turn.
    const all = document.documentElement.scrollHeight - innerHeight;
    const last = Math.min(all, innerHeight);
    const end = last > 0 ? Math.max(0, 1 - (all - scrollY) / last) : 0;
    const line = innerHeight * (0.3 + 0.7 * end);
    // A heading in a closed box (fold.html) has no place on the page.
    const now = chosen ?? parts.findLast(({ heading }) => heading.checkVisibility() && heading.getBoundingClientRect().top <= line);
    if (now === marked) return;
    marked?.link.classList.remove('hextra-toc-active');
    marked?.link.removeAttribute('aria-current');
    marked = now;
    if (!now) return;
    now.link.classList.add('hextra-toc-active');
    now.link.setAttribute('aria-current', 'location');
    // A long list scrolls along.
    const [frame, item] = [box.getBoundingClientRect(), now.link.getBoundingClientRect()];
    if (item.top < frame.top || item.bottom > frame.bottom) box.scrollTop += item.top - frame.top - frame.height / 3;
  }
  function choose() {
    chosen = location.hash ? parts.find(({ link }) => link.hash === location.hash) : undefined;
    mark();
  }

  let waits = false;
  addEventListener('scroll', () => {
    if (waits) return;
    waits = true;
    requestAnimationFrame(() => { waits = false; mark(); });
  }, { passive: true });
  addEventListener('resize', mark);
  for (const own of ['wheel', 'touchmove', 'keydown', 'pointerdown']) {
    addEventListener(own, () => { chosen = undefined; }, { passive: true });
  }
  addEventListener('hashchange', choose);
  choose();
});
