// Drag and drop for the menu editor. The move buttons do the same job without a mouse or a touch screen.
(() => {
  const lists = document.querySelectorAll('ul.menu-list[data-position]');
  if (!lists.length || typeof Sortable === 'undefined') return;
  const token = document.querySelector('meta[name="csrf-token"]')?.content || '';

  // collect walks one menu in display order and returns each entry with its parent (0 = top level).
  const collect = (root) => {
    const out = [];
    const walk = (list, parent) => {
      for (const li of list.children) {
        if (!li.dataset.id) continue;
        const id = Number(li.dataset.id);
        out.push({ id, parent });
        const sub = li.querySelector(':scope > .menu-list');
        if (sub) walk(sub, id);
      }
    };
    walk(root, 0);
    return out;
  };

  const save = async (position) => {
    const root = document.querySelector(`ul.menu-list[data-position="${position}"][data-parent="0"]`);
    const res = await fetch('/admin/menus/order', {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': token },
      body: JSON.stringify({ position, items: collect(root) }),
    });
    location.href = res.ok ? '/admin/menus?saved=1' : '/admin/menus';
  };

  for (const list of lists) {
    Sortable.create(list, {
      group: `menu-${list.dataset.position}`,
      handle: '.handle',
      animation: 150,
      delay: 300,
      delayOnTouchOnly: true,
      fallbackOnBody: true,
      onEnd: () => save(list.dataset.position),
    });
  }
})();
