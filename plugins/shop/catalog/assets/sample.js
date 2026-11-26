// Sample pack with photos: before the industrial pack loads, each bundled photo goes to the media library, and the pack
// loads with the ids the library gave back. A photo that fails to upload is skipped; its product loads without one.
(function () {
  var form = document.querySelector('form[data-sample]');
  if (!form || !window.fetch || !window.FormData) return;
  var status = form.querySelector('[data-status]');
  var meta = document.querySelector('meta[name="csrf-token"]');
  var csrf = meta ? meta.content : '';

  function upload(file) {
    return fetch(form.dataset.sampleUrl + file, { credentials: 'same-origin' })
      .then(function (r) { if (!r.ok) throw new Error(file); return r.blob(); })
      .then(function (blob) {
        var body = new FormData();
        body.append('file', blob, file);
        return fetch(form.dataset.uploadUrl, { method: 'POST', body: body, credentials: 'same-origin', headers: { 'X-CSRF-Token': csrf } });
      })
      .then(function (r) { if (!r.ok) throw new Error(file); return r.json(); })
      .then(function (list) { return list[0].id; });
  }

  function hidden(name, value) {
    var input = document.createElement('input');
    input.type = 'hidden';
    input.name = name;
    input.value = value;
    form.appendChild(input);
  }

  form.addEventListener('submit', function (e) {
    var button = e.submitter;
    var items = form.querySelectorAll('[data-sku]');
    if (!button || button.value !== 'industrial' || !items.length || form.dataset.loading) return;
    e.preventDefault();
    form.dataset.loading = '1';
    status.hidden = false;
    status.textContent = form.dataset.uploading || '';
    var pairs = Array.prototype.map.call(items, function (li) {
      return upload(li.dataset.file).then(function (id) { return li.dataset.sku + ':' + id; }, function () { return ''; });
    });
    Promise.all(pairs).then(function (list) {
      list.forEach(function (pair) { if (pair) hidden('photo', pair); });
      hidden('pack', 'industrial');
      form.submit();
    });
  });
})();
