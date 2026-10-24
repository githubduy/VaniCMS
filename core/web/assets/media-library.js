// The photo library page. Photos are uploaded when they are dropped, pasted or chosen, through window.VaniMedia (the
// same uploader as the picker in the editors). A click on a photo sets its focal point. Moving a photo that is in use
// to the trash asks first.
(() => {
  const PARALLEL = 3;
  const root = document.querySelector('[data-library]');
  const queue = document.querySelector('[data-queue]');
  if (!root || !queue) return;
  const waiting = [];
  let active = 0, uploaded = 0, failed = 0;

  // addRow shows one file in the upload list, with its state.
  function addRow(file) {
    const el = document.createElement('li');
    const img = new Image(); img.src = URL.createObjectURL(file); img.alt = ''; img.width = 56; img.height = 56;
    const name = document.createElement('span'); name.textContent = file.name;
    const state = document.createElement('small'); state.textContent = queue.dataset.waiting;
    el.append(img, name, state);
    queue.append(el);
    return { el, state };
  }

  function add(files) {
    for (const file of files) {
      if (file.type.startsWith('image/')) waiting.push({ file, row: addRow(file) });
    }
    pump();
  }

  // pump starts uploads until PARALLEL of them run at once.
  function pump() {
    while (active < PARALLEL && waiting.length) {
      const job = waiting.shift();
      active++;
      run(job).finally(() => { active--; pump(); settle(); });
    }
  }

  async function run(job) {
    job.row.state.textContent = queue.dataset.uploading;
    try {
      const item = await window.VaniMedia.postFile(job.file);
      uploaded++;
      job.row.state.textContent = queue.dataset.done;
      job.row.el.dataset.id = item.id;
    } catch (e) {
      failed++;
      job.row.state.textContent = `${queue.dataset.failed} ${e.message}`.trim();
      const retry = document.createElement('button');
      retry.type = 'button'; retry.className = 'secondary'; retry.textContent = queue.dataset.retry;
      retry.addEventListener('click', () => { retry.remove(); failed--; waiting.push(job); pump(); });
      job.row.el.append(retry);
    }
  }

  // settle reloads the page once every photo is in, so the library lists the new ones.
  function settle() {
    if (active || waiting.length || !uploaded || failed) return;
    setTimeout(() => location.reload(), 600);
  }

  root.addEventListener('dragover', e => { e.preventDefault(); root.classList.add('over'); });
  root.addEventListener('dragleave', () => root.classList.remove('over'));
  root.addEventListener('drop', e => { e.preventDefault(); root.classList.remove('over'); add(e.dataTransfer.files); });
  document.addEventListener('paste', e => {
    const files = [...(e.clipboardData?.files || [])];
    if (files.length) { e.preventDefault(); add(files); }
  });
  for (const input of root.querySelectorAll('input[type=file]')) {
    input.addEventListener('change', () => { add(input.files); input.value = ''; });
  }

  // A click on the photo puts the focal point there; the form beside it saves the point.
  for (const box of document.querySelectorAll('[data-focal]')) {
    const img = box.querySelector('img'), dot = box.querySelector('i'), form = box.closest('form');
    const x = form.querySelector('input[name=x]'), y = form.querySelector('input[name=y]');
    const place = () => { dot.style.left = x.value + '%'; dot.style.top = y.value + '%'; };
    place();
    box.addEventListener('click', e => {
      const r = img.getBoundingClientRect();
      x.value = String(Math.round(((e.clientX - r.left) / r.width) * 1000) / 10);
      y.value = String(Math.round(((e.clientY - r.top) / r.height) * 1000) / 10);
      place();
    });
  }

  // A photo in use goes to the trash only after the editor confirms; the form then says force.
  document.addEventListener('click', e => {
    const button = e.target.closest('button[data-used="1"]');
    if (!button) return;
    if (!confirm(button.dataset.confirm)) { e.preventDefault(); return; }
    const force = document.createElement('input');
    force.type = 'hidden'; force.name = 'force'; force.value = '1';
    button.form.append(force);
  });
})();
