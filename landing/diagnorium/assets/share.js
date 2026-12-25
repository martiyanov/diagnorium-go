/*
 * Copy a permanent news link. No network requests; progressive enhancement —
 * the canonical URL is in the address bar and the share links work without JS.
 */
(function () {
  "use strict";

  var buttons = Array.prototype.slice.call(document.querySelectorAll("[data-share-copy]"));
  if (!buttons.length) return;

  function statusFor(button) {
    var host = button.parentNode;
    return host ? host.querySelector(".news-share-status") : null;
  }

  function fallbackCopy(text, button, status) {
    var area = document.createElement("textarea");
    area.value = text;
    area.setAttribute("readonly", "");
    area.setAttribute("aria-hidden", "true");
    area.style.position = "fixed";
    area.style.top = "-1000px";
    area.style.opacity = "0";
    document.body.appendChild(area);
    area.select();
    var ok = false;
    try { ok = document.execCommand("copy"); } catch (e) { ok = false; }
    document.body.removeChild(area);
    if (status) status.textContent = ok ? (button.getAttribute("data-copied") || "") : (button.getAttribute("data-failed") || "");
    button.focus();
  }

  function copy(text, button) {
    var status = statusFor(button);
    function fallback() { fallbackCopy(text, button, status); }
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(text).then(function () {
        if (status) status.textContent = button.getAttribute("data-copied") || "";
      }, fallback);
    } else {
      fallback();
    }
  }

  buttons.forEach(function (button) {
    button.addEventListener("click", function () {
      copy(button.getAttribute("data-share-url") || location.href, button);
    });
  });
})();
