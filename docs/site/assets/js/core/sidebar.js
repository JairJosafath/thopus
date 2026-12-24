// Brings the current page into the menu's view, and leaves the menu alone when
// it is there already. In place of the theme's, which always moves it to the
// top and folds sections: this menu has none to fold.
document.addEventListener('DOMContentLoaded', () => {
  const menu = document.querySelector('.site-menu');
  const current = menu?.querySelector('.hextra-sidebar-active-item');
  if (!current) return;
  const [box, item] = [menu.getBoundingClientRect(), current.getBoundingClientRect()];
  if (item.top < box.top || item.bottom > box.bottom) {
    menu.scrollTop += item.top - box.top - box.height / 3;
  }
});
