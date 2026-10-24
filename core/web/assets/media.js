// VaniCMS media: the picker inside any [data-media] fieldset (paste Ctrl/Cmd+V, drag-drop or choose photos), and the
// uploader the photo library uses too (window.VaniMedia.postFile). Photos are shrunk in the browser (longest side
// 2000 px) before upload; the server still re-processes every image. Uploads run 3 at a time.
(() => {
  const MAX_SIDE = 2000, PARALLEL = 3, TRIES = 3;

  async function shrink(file) {
    if (!file.type.startsWith('image/') || file.type === 'image/gif' || !('createImageBitmap' in window)) return file;
    try {
      const bmp = await createImageBitmap(file, { imageOrientation: 'from-image' });
      const scale = Math.min(1, MAX_SIDE / Math.max(bmp.width, bmp.height));
      if (scale === 1 && file.size < 1.5e6) { bmp.close(); return file; }
      const w = Math.round(bmp.width * scale), h = Math.round(bmp.height * scale);
      const canvas = 'OffscreenCanvas' in window ? new OffscreenCanvas(w, h) : Object.assign(document.createElement('canvas'), { width: w, height: h });
      const ctx = canvas.getContext('2d');
      ctx.fillStyle = '#fff'; ctx.fillRect(0, 0, w, h);
      ctx.drawImage(bmp, 0, 0, w, h); bmp.close();
      const blob = canvas.convertToBlob ? await canvas.convertToBlob({ type: 'image/jpeg', quality: 0.9 })
        : await new Promise(r => canvas.toBlob(r, 'image/jpeg', 0.9));
      return new File([blob], (file.name || 'pasted').replace(/\.\w+$/, '') + '.jpg', { type: 'image/jpeg' });
    } catch { return file; }
  }

  // postFile shrinks one photo, uploads it and returns the stored item. A dropped connection is tried again.
  async function postFile(file) {
    const body = new FormData(); body.append('file', await shrink(file));
    const token = document.querySelector('meta[name="csrf-token"]')?.content || '';
    for (let attempt = 1; ; attempt++) {
      try {
        const res = await fetch('/admin/api/media', { method: 'POST', body, credentials: 'same-origin', headers: { 'X-CSRF-Token': token } });
        if (!res.ok) throw new Error(await res.text());
        const [item] = await res.json();
        return item;
      } catch (e) {
        if (!(e instanceof TypeError) || attempt >= TRIES) throw e; // only a network failure is tried again
        await new Promise(done => setTimeout(done, 1000 * attempt));
      }
    }
  }

  window.VaniMedia = { postFile };

  function setup(box) {
    const hidden = box.querySelector('input[type=hidden]'), thumbs = box.querySelector('.thumbs');
    const status = box.querySelector('[data-status]'), picker = box.querySelector('input[type=file]');
    let pending = 0;
    const ids = () => hidden.value ? hidden.value.split(',') : [];
    const say = msg => { if (status) status.textContent = msg; };

    function addThumb(src, id) {
      const img = new Image(); img.src = src; img.alt = '';
      if (id) img.dataset.id = id;
      thumbs.append(img); return img;
    }

    async function upload(file) {
      const preview = addThumb(URL.createObjectURL(file)); // instant local preview
      preview.classList.add('uploading');
      let item;
      try { item = await postFile(file); } catch (e) { preview.remove(); throw e; }
      preview.src = item.thumb; preview.dataset.id = item.id; preview.classList.remove('uploading');
      if (!ids().includes(String(item.id))) hidden.value = [...ids(), item.id].join(',');
      else preview.remove(); // same photo twice
    }

    async function handle(files) {
      const queue = [...files].filter(f => f.type.startsWith('image/'));
      if (!queue.length) return;
      pending += queue.length; say(`Uploading ${pending}…`);
      const worker = async () => {
        while (queue.length) {
          const f = queue.shift();
          try { await upload(f); } catch (e) { say('Upload failed: ' + e.message); }
          pending--; if (pending > 0) say(`Uploading ${pending}…`); else say('Photos ready.');
        }
      };
      await Promise.all(Array.from({ length: Math.min(PARALLEL, queue.length) }, worker));
    }

    picker?.addEventListener('change', () => { handle(picker.files); picker.value = ''; });
    box.addEventListener('dragover', e => { e.preventDefault(); box.classList.add('over'); });
    box.addEventListener('dragleave', () => box.classList.remove('over'));
    box.addEventListener('drop', e => { e.preventDefault(); box.classList.remove('over'); handle(e.dataTransfer.files); });
    // Paste anywhere on the page goes to the first media box (unless typing in a text field with text on the clipboard).
    if (box === document.querySelector('[data-media]')) {
      document.addEventListener('paste', e => {
        const files = [...(e.clipboardData?.files || [])];
        if (files.length) { e.preventDefault(); handle(files); }
      });
    }
    // Click a thumbnail to remove it from the product.
    thumbs.addEventListener('click', e => {
      const id = e.target.dataset?.id; if (!id) return;
      hidden.value = ids().filter(x => x !== id).join(','); e.target.remove();
    });
  }

  document.querySelectorAll('[data-media]').forEach(setup);
})();
