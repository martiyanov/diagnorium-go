/*
 * Yandex Metrica for Diagnorium.
 * The .ru and .com sites have separate counters. Only the matching domain
 * initializes its counter; local/preview hosts are not tracked.
 */
(function () {
  // A report hash carries local diagnostic data; never start analytics on that pageview.
  if (/^#reportz?=/.test(location.hash || "")) return;
  var cleanUrl = location.href.split("#")[0];
  var host = location.hostname;
  if (!/(^|\.)diagnorium\.(ru|com)$/.test(host)) return;
  var id = /(^|\.)diagnorium\.ru$/.test(host) ? 115186874 : 115186892;

  (function (m, e, t, r, i, k, a) {
    m[i] = m[i] || function () { (m[i].a = m[i].a || []).push(arguments); };
    m[i].l = 1 * new Date();
    for (var j = 0; j < document.scripts.length; j++) {
      if (document.scripts[j].src === r) { return; }
    }
    k = e.createElement(t);
    a = e.getElementsByTagName(t)[0];
    k.async = 1;
    k.src = r;
    a.parentNode.insertBefore(k, a);
  })(window, document, 'script', 'https://mc.yandex.ru/metrika/tag.js?id=' + id, 'ym');

  ym(id, 'init', {
    ssr: true,
    webvisor: false,
    clickmap: false,
    ecommerce: 'dataLayer',
    referrer: (document.referrer || "").split("#")[0],
    url: cleanUrl,
    accurateTrackBounce: true,
    trackLinks: true
  });
})();
