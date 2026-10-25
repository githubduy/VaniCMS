// The photo library page. Photos are uploaded when they are dropped, pasted or chosen, through window.VaniMedia (the
// same uploader as the picker in the editors). A click on a photo sets its focal point. Moving a photo that is in use
// to the trash asks first. Photos added by the infinite scroll get the same behaviour: the focal dot is placed again
// when media-more.js reports them.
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

  // placeFocal moves the dot of every focal box in scope to the saved point.
  function placeFocal(scope) {
    for (const box of scope.querySelectorAll('[data-focal]')) {
      const form = box.closest('form');
      const x = form.querySelector('input[name=x]'), y = form.querySelector('input[name=y]');
      const dot = box.querySelector('i');
      dot.style.left = x.value + '%'; dot.style.top = y.value + '%';
    }
  }
  placeFocal(document);
  document.addEventListener('media:loaded', e => placeFocal(e.detail));

  // A click on the photo puts the focal point there; the form beside it saves the point. The listener is on the
  // document, so photos added later by the infinite scroll work too.
  document.addEventListener('click', e => {
    const box = e.target.closest('[data-focal]');
    if (!box) return;
    const img = box.querySelector('img'), form = box.closest('form');
    const x = form.querySelector('input[name=x]'), y = form.querySelector('input[name=y]');
    const r = img.getBoundingClientRect();
    if (!r.width || !r.height) return; // the picture is not laid out yet
    x.value = String(Math.round(((e.clientX - r.left) / r.width) * 1000) / 10);
    y.value = String(Math.round(((e.clientY - r.top) / r.height) * 1000) / 10);
    placeFocal(box.parentElement || document);
  });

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
