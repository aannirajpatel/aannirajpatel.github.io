// Progressive shimmer skeleton while uncached images load, plus clean Option 4 fallback on error.
(function () {
  var ICON_FULL = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="2" y1="2" x2="22" y2="22"/><path d="M10.41 10.41a2 2 0 1 0 2.83 2.83"/><path d="M13.5 13.5 6 21"/><path d="M18 12.22 21 15"/><path d="M3.59 3.59A1.99 1.99 0 0 0 3 5v14a2 2 0 0 0 2 2h14c.55 0 1.052-.22 1.41-.59"/><path d="M21 15V5a2 2 0 0 0-2-2H9"/></svg>';
  var ICON_MINI = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="2" y1="2" x2="22" y2="22"/><path d="M3.59 3.59A1.99 1.99 0 0 0 3 5v14a2 2 0 0 0 2 2h14c.55 0 1.052-.22 1.41-.59"/><path d="M21 15V5a2 2 0 0 0-2-2H9"/></svg>';

  function showFallback(img) {
    if (img.dataset.fallbackApplied) return;
    img.dataset.fallbackApplied = '1';
    var host = img.closest('.portrait, .logo, .card') || img.parentElement;
    if (!host) return;
    var isMini = host.classList.contains('logo') || (img.getAttribute('width') && Number(img.getAttribute('width')) <= 64);
    var alt = (img.getAttribute('alt') || '').trim();
    var box = document.createElement('div');
    box.setAttribute('role', 'img');
    box.setAttribute('aria-label', alt ? alt + ' (image unavailable)' : 'Image unavailable');
    if (isMini) {
      box.className = 'img-err img-err-mini';
      box.title = alt ? alt + ' - image unavailable' : 'Image unavailable';
      box.innerHTML = ICON_MINI;
    } else {
      box.className = 'img-err';
      box.innerHTML = ICON_FULL + '<span class="img-err-label">Image unavailable</span>';
      if (alt) {
        var sub = document.createElement('span');
        sub.className = 'img-err-sub';
        sub.textContent = alt;
        box.appendChild(sub);
      }
    }
    var target = (img.parentElement && img.parentElement.tagName === 'PICTURE') ? img.parentElement : img;
    target.replaceWith(box);
  }

  var imgs = document.querySelectorAll('.portrait img, .logo img, .card img');
  imgs.forEach(function (img) {
    if (img.complete) {
      if (img.naturalWidth === 0) showFallback(img);
      return;
    }
    var host = img.closest('.portrait, .logo, .card') || img.parentElement;
    if (!host) return;
    // Delay slightly so fast/cached loads never flash a skeleton.
    var done = false;
    var t = setTimeout(function () {
      if (!done && !img.complete) host.classList.add('img-skel');
    }, 120);
    function clear() {
      done = true;
      clearTimeout(t);
      host.classList.remove('img-skel');
    }
    img.addEventListener('load', clear, { once: true });
    img.addEventListener('error', function () {
      clear();
      showFallback(img);
    }, { once: true });
  });
})();
