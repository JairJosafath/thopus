// Opens the box (fold.html) that holds what the address leads to. A browser of
// today does it by itself for a heading, and not yet each one in use.
(() => {
  const open = () => {
    const target = location.hash && document.getElementById(decodeURIComponent(location.hash.slice(1)));
    const box = target && target.closest('details.fold');
    if (!box || box.open) return;
    box.open = true;
    target.scrollIntoView();
  };
  document.addEventListener('DOMContentLoaded', open);
  window.addEventListener('hashchange', open);
})();
