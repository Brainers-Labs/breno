"use client";

import { useEffect } from "react";
import { usePathname } from "next/navigation";

/**
 * Read once per mount.
 *
 * `globals.css` already damps CSS animation and transition for these visitors,
 * but every effect below is driven by script — a scroll-pinned panel, an
 * interval that rewrites a grid — so the media query reaches none of them and
 * it has to be asked again here. A visitor who changes the setting mid-session
 * keeps the behaviour they arrived with until they reload; that is a deliberate
 * trade, because re-running this on the change event would tear down and
 * rebuild the scroll work under them.
 */
function prefersReducedMotion() {
  return window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}

/**
 * The interactive behaviour the migrated markup expects.
 *
 * The original page ran a single large script that did all of this, along with
 * a WebGL layer and a heading animation that are not carried over. What is here
 * is the part that decides whether the page is readable: the tier accordions,
 * the hero's cycling strip, and the pinned vision panel. Everything else the
 * original script did was decorative and its absence costs nothing.
 *
 * The hero strip's cycling is gone: it swapped ten fixed categories in and out
 * of eight slots every two seconds, which hid two of them at all times and made
 * a list of what Breno holds look like a client logo wall. It is a static list
 * in the markup now, and nothing here needs to run for it.
 */
export default function ClientInteractions() {
  const pathname = usePathname();

  useEffect(() => {
    // 1. Tier accordions
    function initTiers() {
      const cards = Array.from(document.querySelectorAll<HTMLElement>("[data-tier-card]"));
      if (!cards.length) return;
      const media = window.matchMedia("(max-width: 991px)");
      const getBody = (c: HTMLElement) => c.querySelector<HTMLElement>(".tier__body");
      const getToggle = (c: HTMLElement) => c.querySelector<HTMLElement>("[data-tier-toggle]");

      const closeCard = (c: HTMLElement) => {
        c.classList.remove("is-open");
        const b = getBody(c);
        if (b) b.style.maxHeight = "";
        getToggle(c)?.setAttribute("aria-expanded", "false");
      };

      const openCard = (c: HTMLElement) => {
        c.classList.add("is-open");
        const b = getBody(c);
        if (b) b.style.maxHeight = `${b.scrollHeight}px`;
        getToggle(c)?.setAttribute("aria-expanded", "true");
      };

      const updateState = () => {
        cards.forEach((c) => {
          if (media.matches) {
            c.classList.add("is-collapsible");
            closeCard(c);
          } else {
            c.classList.remove("is-collapsible", "is-open");
            const b = getBody(c);
            if (b) b.style.maxHeight = "";
            getToggle(c)?.setAttribute("aria-expanded", "true");
          }
        });
      };

      cards.forEach((c) => {
        c.onclick = (ev) => {
          const target = ev.target as HTMLElement;
          if (!media.matches || target.closest("a")) return;
          const isOpen = c.classList.contains("is-open");
          cards.forEach(closeCard);
          if (!isOpen) openCard(c);
        };
      });

      media.onchange = updateState;
      updateState();
      return () => {
        media.onchange = null;
        cards.forEach((c) => {
          c.onclick = null;
        });
      };
    }

    // 3. The vision panel. Its three points are stacked in one grid cell and
    //    the three images are stacked behind them, so the section is a
    //    sequence the visitor scrubs through rather than a list they scroll
    //    past. The stylesheet describes every state; this decides when to
    //    enter each one.
    //
    //    The original pinned it with GSAP's ScrollTrigger. The same effect is
    //    had here without the dependency: the panel is taken out of flow
    //    inside a spacer tall enough to scroll through, and moved by the same
    //    distance the page has scrolled, which is what pinning is. Positions
    //    are computed from the spacer's live rectangle rather than cached, so
    //    nothing drifts when images above it finish loading.
    function initStickyFeature() {
      const wraps = Array.from(
        document.querySelectorAll<HTMLElement>("[data-sticky-feature-wrap]")
      );
      const cleanups: Array<() => void> = [];

      wraps.forEach((wrap) => {
        const visuals = Array.from(
          wrap.querySelectorAll<HTMLElement>("[data-sticky-feature-visual-wrap]")
        );
        const items = Array.from(
          wrap.querySelectorAll<HTMLElement>("[data-sticky-feature-item]")
        );
        const progress = wrap.querySelector<HTMLElement>("[data-sticky-feature-progress]");
        const steps = Math.min(visuals.length, items.length);
        if (steps < 2) return;

        // The panel is upgraded here rather than in the markup, and that is the
        // whole of its fallback story. `is-sticky` is what makes the stylesheet
        // stack the three points in one grid cell and show only the first, so
        // without this line the section stays what it is in the HTML: an
        // ordinary list of all three, separated by rules. That is what a
        // visitor with JavaScript off gets, and it is what a visitor who has
        // asked for less motion keeps — the sequence without the scrolling.
        if (prefersReducedMotion()) return;
        wrap.classList.add("is-sticky");

        const textsOf = (item: HTMLElement) =>
          Array.from(item.querySelectorAll<HTMLElement>("[data-sticky-feature-text]"));

        // Resting state: step one shown, the rest waiting behind it.
        visuals.forEach((visual, i) => {
          visual.style.transition = "clip-path .75s cubic-bezier(.65,0,.35,1)";
          visual.style.clipPath = i === 0 ? "inset(0% round .75em)" : "inset(50% round .75em)";
        });
        items.forEach((item, i) => {
          item.style.visibility = i === 0 ? "visible" : "hidden";
          textsOf(item).forEach((text) => {
            text.style.transition = "opacity .4s ease, transform .4s ease";
            text.style.opacity = i === 0 ? "1" : "0";
            text.style.transform = i === 0 ? "none" : "translateY(30px)";
          });
        });

        // The spacer holds the panel's place in the flow and supplies the
        // scroll distance the pin runs for. The original scrubbed over one
        // viewport height per step after the first — 1,800px for three cards,
        // or roughly 600px of scrolling for a heading and four lines, which
        // made the page's tallest band (28% of its length) feel slow. The
        // travel is scaled down to a fraction of a viewport per step: the
        // sequence still reads as a sequence, but it no longer asks the
        // visitor to scroll through most of a screen for each sentence.
        const STEP_TRAVEL = 0.55;
        const spacer = document.createElement("div");
        spacer.style.position = "relative";
        wrap.parentNode?.insertBefore(spacer, wrap);
        spacer.appendChild(wrap);

        let panelHeight = 0;
        let pinTop = 0;
        let current = 0;
        let frame = 0;

        const show = (next: number) => {
          if (next === current) return;
          const previous = current;
          current = next;
          visuals.forEach((visual, i) => {
            visual.style.clipPath =
              i <= next ? "inset(0% round .75em)" : "inset(50% round .75em)";
          });
          [previous, next].forEach((index, position) => {
            const item = items[index];
            if (!item) return;
            const showing = position === 1;
            item.style.visibility = showing ? "visible" : "hidden";
            textsOf(item).forEach((text) => {
              text.style.opacity = showing ? "1" : "0";
              text.style.transform = showing ? "none" : "translateY(30px)";
            });
          });
        };

        const update = () => {
          const rect = spacer.getBoundingClientRect();
          const travel = Math.max(1, spacer.offsetHeight - panelHeight);
          const ratio = Math.min(Math.max((pinTop - rect.top) / travel, 0), 1);
          // Moving the panel by exactly the distance the spacer has scrolled
          // holds it still on screen; at ratio 0 it sits where the flow put it
          // and at ratio 1 it has landed where the flow would have it next.
          wrap.style.top = `${ratio * travel}px`;
          if (progress) progress.style.transform = `scaleX(${ratio})`;
          // The original finished the sequence at 90% of the pin, leaving the
          // last stretch to hold on the final point rather than cutting away
          // the moment the panel releases.
          const eased = Math.min(ratio, 0.9) / 0.9;
          show(Math.min(Math.max(Math.floor(eased * (steps - 1) + 1e-6), 0), steps - 1));
        };

        const onScroll = () => {
          if (frame) return;
          frame = window.requestAnimationFrame(() => {
            frame = 0;
            update();
          });
        };

        const measure = () => {
          // Back into flow to read the panel's own height, which is a
          // viewport-relative clamp and so changes with the window.
          wrap.style.position = "";
          panelHeight = wrap.offsetHeight;
          pinTop = Math.max(0, (window.innerHeight - panelHeight) / 2);
          spacer.style.height = `${panelHeight + (steps - 1) * window.innerHeight * STEP_TRAVEL}px`;
          wrap.style.position = "absolute";
          wrap.style.left = "0";
          wrap.style.width = "100%";
          update();
        };

        measure();
        window.addEventListener("scroll", onScroll, { passive: true });
        window.addEventListener("resize", measure);

        cleanups.push(() => {
          window.removeEventListener("scroll", onScroll);
          window.removeEventListener("resize", measure);
          if (frame) window.cancelAnimationFrame(frame);
          wrap.classList.remove("is-sticky");
          wrap.style.position = "";
          wrap.style.top = "";
          wrap.style.left = "";
          wrap.style.width = "";
          spacer.parentNode?.insertBefore(wrap, spacer);
          spacer.remove();
        });
      });

      return () => cleanups.forEach((fn) => fn());
    }

    // 4. The stylesheet keys its smooth-scroll rules off this class.
    document.documentElement.classList.add("lenis");

    const teardownTiers = initTiers();
    const teardownSticky = initStickyFeature();

    return () => {
      teardownTiers?.();
      teardownSticky?.();
    };
  }, [pathname]);

  // The header compacts once the page has moved: a shorter bar, raised, with a
  // fade behind it, so content scrolling up never shows beside or under it.
  useEffect(() => {
    const nav = document.querySelector<HTMLElement>(".tsnav");
    if (!nav) return;
    const update = () => {
      if (window.scrollY > 24) nav.setAttribute("data-scrolled", "");
      else nav.removeAttribute("data-scrolled");
    };
    update();
    window.addEventListener("scroll", update, { passive: true });
    return () => window.removeEventListener("scroll", update);
  }, [pathname]);

  return null;
}
