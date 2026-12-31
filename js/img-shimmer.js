// Subtle shimmer skeleton while uncached images load; skips already-complete and reduced-motion/LCP flashes.
(function () {
  var imgs = document.querySelectorAll('.portrait img, .logo img, .card img');
  imgs.forEach(function (img) {
    if (img.complete && img.naturalWidth > 0) return;
    var host = img.parentElement;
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
    img.addEventListener('error', clear, { once: true });
  });
})();
