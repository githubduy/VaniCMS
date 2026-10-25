// Infinite scroll for the photo library. When the end of the grid comes near the screen, the next part of the photos is
// fetched and its cards are added below the ones shown. The server sends the address of the part after in X-Next.
// Without this script, the "more" link at the bottom of the page still works.
(() => {
  const grid = document.querySelector('[data-grid]');
  const end = document.querySelector('[data-more-end]');
  const link = document.querySelector('[data-more-link]');
  if (!grid || !end || !('IntersectionObserver' in window)) return;

  let next = grid.dataset.more || '';
  let busy = false;
  const near = el => el.getBoundingClientRect().top < window.innerHeight + 400;

  function load() {
    if (!next || busy) return;
    busy = true;
    if (link) link.parentElement.hidden = true;
    fetch(next + '&fragment=1', { credentials: 'same-origin', headers: { Accept: 'text/html' } })
      .then(res => {
        if (!res.ok) throw new Error(String(res.status));
        next = res.headers.get('X-Next') || '';
        return res.text();
      })
      .then(html => {
        grid.insertAdjacentHTML('beforeend', html);
        document.dispatchEvent(new CustomEvent('media:loaded', { detail: grid }));
        busy = false;
        if (!next) observer.disconnect();
        else if (near(end)) load();
      })
      .catch(() => {
        busy = false;
        if (link) link.parentElement.hidden = false;
      });
  }

  const observer = new IntersectionObserver(entries => {
    if (entries.some(e => e.isIntersecting)) load();
  }, { rootMargin: '400px 0px' });
  if (next) observer.observe(end);
  else observer.disconnect();
  if (link) link.parentElement.hidden = true;
})();
