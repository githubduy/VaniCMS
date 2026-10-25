// The page editor: drag a block by its handle to move it. After a move the fields and buttons of every block are
// numbered again in the new order, so the form posts the blocks in that order. Keyboard users keep the up and down
// buttons, which work the same way on the server.
(() => {
  const form = document.querySelector('[data-blocks-form]');
  if (!form || !window.Sortable) return;

  const renumber = () => {
    [...form.querySelectorAll(':scope > fieldset[data-block]')].forEach((fs, i) => {
      const old = fs.dataset.block;
      if (old === String(i)) return;
      fs.querySelectorAll('[name]').forEach(el => {
        if (el.name.startsWith('b' + old + '_')) el.name = 'b' + i + '_' + el.name.slice(old.length + 2);
      });
      fs.querySelectorAll('button[name="action"]').forEach(b => { b.value = b.value.replace(/:\d+$/, ':' + i); });
      fs.dataset.block = String(i);
      const num = fs.querySelector('[data-num]');
      if (num) num.textContent = String(i + 1);
    });
  };

  window.Sortable.create(form, {
    draggable: 'fieldset[data-block]',
    handle: '.handle',
    animation: 150,
    delay: 300,
    delayOnTouchOnly: true,
    onEnd: renumber,
  });
})();
