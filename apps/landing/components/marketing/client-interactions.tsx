"use client";

import { useEffect } from "react";
import { usePathname } from "next/navigation";

import { useTheme } from "@/components/theme/theme-provider";

/**
 * The interactive behaviour the migrated markup expects.
 *
 * The original page ran a single large script that did all of this, along with
 * a WebGL layer and a heading animation that are not carried over. What is here
 * is the part that decides whether the page is readable: the tier accordions,
 * the hero's cycling strip, and the pinned vision panel. Everything else the
 * original script did was decorative and its absence costs nothing.
 */
export default function ClientInteractions() {
  const pathname = usePathname();
  const { resolved, setPreference } = useTheme();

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

    // 2. Hero strip. The original never moved a tile. It held eight slots where
    //    they were and swapped the mark inside one of them every couple of
    //    seconds, so the band reads as live without the row ever shifting. This
    //    is that behaviour: the slot count and the marks' positions are the
    //    design's, and reproducing the motion is part of reproducing the design.
    //
    //    Two things the original's markup did for free are load-bearing here.
    //    The slots that are on show are the first ones in the list — the
    //    stylesheet hides the rest with `:nth-child`, not with anything this
    //    script controls — so a swap is a change of contents, never of display.
    //    And because the marks are laid out twice over, a mark drawn at random
    //    would eventually land in two visible slots at once; restricting the
    //    candidates to the marks that are not currently on show keeps the eight
    //    distinct, which is what the original's twenty clients always were.
    function initLogoWall() {
      const walls = document.querySelectorAll<HTMLElement>("[data-logo-wall-cycle-init]");
      const timers: ReturnType<typeof setInterval>[] = [];
      const observers: IntersectionObserver[] = [];

      // Mirrors the stylesheet's own breakpoints for this wall.
      const visibleCount = () => (window.matchMedia("(max-width: 991px)").matches ? 6 : 8);

      walls.forEach((wall) => {
        const list = wall.querySelector<HTMLElement>("[data-logo-wall-list]");
        if (!list) return;
        const items = Array.from(list.querySelectorAll<HTMLElement>("[data-logo-wall-item]"));
        const images = items.map((item) => item.querySelector<HTMLImageElement>("img"));
        if (images.some((img) => !img)) return;

        const slot = (i: number) => ({
          src: images[i]!.getAttribute("src") ?? "",
          alt: images[i]!.getAttribute("alt") ?? "",
        });

        // The original idled when the strip was off screen, and it is worth
        // keeping: this band sits under the hero, so it is out of view on every
        // visit that does not scroll, and a timer that rewrites twenty images
        // for nobody is pure cost.
        let inView = false;
        const observer = new IntersectionObserver((entries) => {
          inView = entries.some((entry) => entry.isIntersecting);
        });
        observer.observe(wall);
        observers.push(observer);

        const interval = setInterval(() => {
          if (!inView || document.hidden) return;

          const shown = visibleCount();
          if (items.length <= shown) return;
          const onShow = new Set(
            images.slice(0, shown).map((img) => img!.getAttribute("alt") ?? "")
          );

          // The marks that are held back, and so may safely be brought forward.
          const candidates: number[] = [];
          for (let h = shown; h < items.length; h++) {
            if (!onShow.has(images[h]!.getAttribute("alt") ?? "")) candidates.push(h);
          }
          if (!candidates.length) return;

          const target = Math.floor(Math.random() * shown);
          const source = candidates[Math.floor(Math.random() * candidates.length)];
          const outgoing = slot(target);
          const incoming = slot(source);
          for (const [i, next] of [
            [target, incoming],
            [source, outgoing],
          ] as const) {
            images[i]!.setAttribute("src", next.src);
            images[i]!.setAttribute("alt", next.alt);
          }
        }, 2000);

        timers.push(interval);
      });
      return () => {
        timers.forEach(clearInterval);
        observers.forEach((observer) => observer.disconnect());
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
        // scroll distance the pin runs for — one viewport height per step
        // after the first, which is the range the original scrubbed over.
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
          spacer.style.height = `${panelHeight + (steps - 1) * window.innerHeight}px`;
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
    const teardownWall = initLogoWall();
    const teardownSticky = initStickyFeature();

    return () => {
      teardownTiers?.();
      teardownWall?.();
      teardownSticky?.();
    };
  }, [pathname]);

  // The theme control in the navigation bar, in its own effect so that changing
  // the theme does not tear down and rebuild the scroll work above — which
  // would drop the visitor back to the top of the pinned panel every time they
  // pressed it.
  //
  // The button is part of the migrated markup, so it is reached by delegation
  // rather than by a ref. Which icon it shows is decided by the stylesheet, so
  // all this does is flip the theme and keep the label honest about where the
  // next press leads.
  useEffect(() => {
    const buttons = Array.from(
      document.querySelectorAll<HTMLButtonElement>("[data-theme-toggle]")
    );
    const next = resolved === "dark" ? "light" : "dark";
    buttons.forEach((button) => {
      button.setAttribute("aria-label", `Switch to ${next} theme`);
      button.setAttribute("aria-pressed", String(resolved === "dark"));
    });

    const onClick = (event: MouseEvent) => {
      const button = (event.target as HTMLElement)?.closest?.("[data-theme-toggle]");
      if (!button) return;
      setPreference(next);
    };

    document.addEventListener("click", onClick);
    return () => document.removeEventListener("click", onClick);
  }, [resolved, setPreference]);

  return null;
}
