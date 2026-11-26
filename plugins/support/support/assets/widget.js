// Chat widget: a button in the corner of every public page that opens the customer care chat. It talks to the same
// endpoints as the chat page (/ho-tro/chat/messages and /ho-tro/chat/send). Its styles live in a shadow root, so the
// theme's CSS cannot change how it looks.
(function () {
  if (window.vaniChatWidget) return;
  window.vaniChatWidget = true;

  var lang = ((document.documentElement.lang || 'en') + '').slice(0, 2).toLowerCase();
  var text = {
    vi: { open: 'Chat với chúng tôi', title: 'Chat trực tuyến', hint: 'Hỏi ở đây, nhân viên sẽ trả lời trong khung này.',
          placeholder: 'Nhập câu hỏi', send: 'Gửi', close: 'Đóng', full: 'Mở trang chat' },
    en: { open: 'Chat with us', title: 'Live chat', hint: 'Ask here and our staff will answer in this window.',
          placeholder: 'Type your question', send: 'Send', close: 'Close', full: 'Open the chat page' }
  };
  var t = text[lang] || text.en;

  var host = document.createElement('div');
  host.className = 'vani-chat-host';
  document.body.appendChild(host);
  var root = host.attachShadow({ mode: 'open' });
  root.innerHTML =
    '<style>' +
    ':host{all:initial}' +
    '.fab{position:fixed;right:16px;bottom:16px;z-index:2147483000;border:0;border-radius:999px;padding:.7rem 1.1rem;' +
    'font:600 14px/1.2 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif;background:#0f7b4b;color:#fff;cursor:pointer;' +
    'box-shadow:0 4px 16px #0004}' +
    '.fab:focus-visible,button:focus-visible,textarea:focus-visible{outline:3px solid #0f7b4baa;outline-offset:2px}' +
    '.panel{position:fixed;right:16px;bottom:72px;z-index:2147483000;width:min(360px,calc(100vw - 32px));height:min(480px,60vh);' +
    'display:flex;flex-direction:column;background:Canvas;color:CanvasText;border:1px solid #8886;border-radius:12px;' +
    'box-shadow:0 8px 28px #0005;font:14px/1.4 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif}' +
    '.panel[hidden]{display:none}' +
    'header{display:flex;align-items:center;justify-content:space-between;gap:.5rem;padding:.6rem .8rem;border-bottom:1px solid #8884}' +
    'header strong{font-size:15px}' +
    'header button{border:0;background:none;color:inherit;cursor:pointer;font-size:14px;text-decoration:underline}' +
    'p.hint{margin:.5rem .8rem 0;font-size:12px;opacity:.75}' +
    '.log{flex:1;overflow-y:auto;display:flex;flex-direction:column;gap:.35rem;padding:.6rem .8rem}' +
    '.log p{margin:0;max-width:82%;padding:.4rem .6rem;border-radius:.6rem;white-space:pre-wrap;word-break:break-word}' +
    '.me{align-self:flex-end;background:#8882}' +
    '.staff{align-self:flex-start;background:#4a84d433}' +
    'form{display:flex;gap:.4rem;padding:.6rem .8rem;border-top:1px solid #8884}' +
    'textarea{flex:1;resize:none;font:inherit;padding:.4rem;border-radius:.4rem;border:1px solid #8888;background:Field;color:FieldText}' +
    'form button{border:0;border-radius:.4rem;padding:0 .9rem;background:#0f7b4b;color:#fff;font:600 14px system-ui,sans-serif;cursor:pointer}' +
    '</style>' +
    '<button class="fab" aria-expanded="false" aria-controls="panel"></button>' +
    '<section id="panel" class="panel" role="dialog" aria-label="' + t.title + '" hidden>' +
    '<header><strong>' + t.title + '</strong><button type="button" class="close">' + t.close + '</button></header>' +
    '<p class="hint">' + t.hint + '</p>' +
    '<div class="log" aria-live="polite"></div>' +
    '<form><textarea rows="2" maxlength="1000" required placeholder="' + t.placeholder + '" aria-label="' + t.placeholder + '"></textarea>' +
    '<button type="submit">' + t.send + '</button></form>' +
    '</section>';

  var fab = root.querySelector('.fab');
  var panel = root.querySelector('#panel');
  var log = root.querySelector('.log');
  var form = root.querySelector('form');
  var box = root.querySelector('textarea');
  var meta = document.querySelector('meta[name="csrf-token"]');
  var csrf = meta ? meta.content : '';
  var last = 0, timer = null;

  fab.textContent = t.open;

  function add(line) {
    var p = document.createElement('p');
    p.className = line.staff ? 'staff' : 'me';
    p.textContent = line.body;
    log.appendChild(p);
    last = Math.max(last, line.id);
    log.scrollTop = log.scrollHeight;
  }

  function poll() {
    fetch('/ho-tro/chat/messages?after=' + last, { credentials: 'same-origin' })
      .then(function (r) { return r.ok ? r.json() : []; })
      .then(function (list) { list.forEach(add); })
      .catch(function () {});
  }

  function open(on) {
    panel.hidden = !on;
    fab.setAttribute('aria-expanded', on ? 'true' : 'false');
    if (on) {
      poll();
      timer = timer || setInterval(poll, 3000);
      box.focus();
    } else if (timer) {
      clearInterval(timer);
      timer = null;
    }
  }

  fab.addEventListener('click', function () { open(panel.hidden); });
  root.querySelector('.close').addEventListener('click', function () { open(false); fab.focus(); });
  root.addEventListener('keydown', function (e) { if (e.key === 'Escape' && !panel.hidden) open(false); });

  form.addEventListener('submit', function (e) {
    e.preventDefault();
    var msg = box.value.trim();
    if (!msg) return;
    var body = new URLSearchParams();
    body.set('message', msg);
    fetch('/ho-tro/chat/send', {
      method: 'POST', credentials: 'same-origin', body: body,
      headers: { 'X-CSRF-Token': csrf, 'Content-Type': 'application/x-www-form-urlencoded' }
    }).then(function (r) {
      if (r.ok) { box.value = ''; poll(); }
    });
  });
})();
