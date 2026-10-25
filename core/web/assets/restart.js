// The restart page: waits until the site stops answering, then until it answers again, and opens the plugins list.
// Waiting for the stop first keeps the page from opening the old copy that is still closing.
(function () {
  var main = document.querySelector('[data-restart]');
  if (!main) {
    return;
  }
  var target = main.getAttribute('data-target');
  var wait = document.getElementById('restart-wait');
  var timeout = document.getElementById('restart-timeout');
  var seenDown = false;
  var deadline = Date.now() + 60000;

  function next() {
    if (Date.now() > deadline) {
      wait.hidden = true;
      timeout.hidden = false;
      return;
    }
    setTimeout(check, 1000);
  }

  function check() {
    fetch('/healthz', { cache: 'no-store' }).then(function (res) {
      if (res.ok && seenDown) {
        location.href = target;
        return;
      }
      if (!res.ok) {
        seenDown = true;
      }
      next();
    }, function () {
      seenDown = true;
      next();
    });
  }

  check();
})();
