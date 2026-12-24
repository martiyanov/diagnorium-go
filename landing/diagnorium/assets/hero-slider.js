/*
 * Hero report slider: five pages from the same demo protocol.
 * Manual only: buttons, numbered pages, swipe (native scroll-snap), arrow keys.
 * No dependencies, no network requests, no autoplay.
 */
(function () {
  "use strict";

  const roots = document.querySelectorAll("[data-hero-slider]");
  const reduceMotion = window.matchMedia ? window.matchMedia("(prefers-reduced-motion: reduce)") : { matches: false };

  for (const root of roots) {
    const track = root.querySelector("[data-hs-track]");
    const slides = Array.from(root.querySelectorAll("[data-hs-slide]"));
    const pages = Array.from(root.querySelectorAll("[data-hs-page]"));
    const prev = root.querySelector("[data-hs-prev]");
    const next = root.querySelector("[data-hs-next]");
    const currentLabel = root.querySelector("[data-hs-current]");
    const status = root.querySelector("[data-hs-status]");
    if (!track || slides.length < 2 || pages.length !== slides.length || !prev || !next) continue;

    const rtl = window.getComputedStyle(track).direction === "rtl";
    let current = 0;
    let programmatic = false;
    let settleTimer = 0;
    let scrollTimer = 0;

    function clamp(index) {
      return Math.max(0, Math.min(slides.length - 1, index));
    }

    function visibleIndex() {
      if (!track.clientWidth) return current;
      // RTL scrollLeft is 0 at the right edge and decreases towards later slides.
      return clamp(Math.round(Math.abs(track.scrollLeft) / track.clientWidth));
    }

    function setActive(index, announce) {
      current = clamp(index);
      if (currentLabel) currentLabel.textContent = String(current + 1).padStart(2, "0");
      pages.forEach(function (page, i) {
        if (i === current) page.setAttribute("aria-current", "true");
        else page.removeAttribute("aria-current");
      });
      prev.disabled = current === 0;
      next.disabled = current === slides.length - 1;
      slides.forEach(function (slide, i) {
        const active = i === current;
        slide.classList.toggle("is-active", active);
        if (active) {
          slide.removeAttribute("aria-hidden");
          slide.removeAttribute("inert");
        } else {
          slide.setAttribute("aria-hidden", "true");
          slide.setAttribute("inert", "");
        }
      });
      if (announce && status) status.textContent = slides[current].getAttribute("aria-label") || "";
    }

    function settle() {
      clearTimeout(settleTimer);
      clearTimeout(scrollTimer);
      settleTimer = 0;
      scrollTimer = 0;
      programmatic = false;
      setActive(visibleIndex(), false);
    }

    function go(index) {
      const target = clamp(index);
      if (target === current) return;
      programmatic = true;
      setActive(target, true);
      track.scrollTo({
        left: (rtl ? -1 : 1) * Math.round(target * track.clientWidth),
        behavior: reduceMotion.matches ? "auto" : "smooth",
      });
      clearTimeout(settleTimer);
      settleTimer = window.setTimeout(settle, 650);
    }

    prev.addEventListener("click", function () { go(current - 1); });
    next.addEventListener("click", function () { go(current + 1); });
    pages.forEach(function (page, i) {
      page.addEventListener("click", function () { go(i); });
    });

    track.addEventListener("scroll", function () {
      if (programmatic) return;
      clearTimeout(scrollTimer);
      scrollTimer = window.setTimeout(function () { setActive(visibleIndex(), true); }, 120);
    }, { passive: true });
    track.addEventListener("scrollend", function () {
      if (programmatic) settle();
    });

    root.addEventListener("keydown", function (event) {
      if (event.altKey || event.ctrlKey || event.metaKey) return;
      const key = event.key;
      if (key === "ArrowLeft") { event.preventDefault(); go(current + (rtl ? 1 : -1)); }
      if (key === "ArrowRight") { event.preventDefault(); go(current + (rtl ? -1 : 1)); }
      if (key === "Home") { event.preventDefault(); go(0); }
      if (key === "End") { event.preventDefault(); go(slides.length - 1); }
    });

    window.addEventListener("resize", function () {
      if (!track.clientWidth) return;
      track.scrollLeft = (rtl ? -1 : 1) * Math.round(current * track.clientWidth);
    }, { passive: true });

    setActive(0, false);
    root.classList.add("is-ready");
  }
})();
