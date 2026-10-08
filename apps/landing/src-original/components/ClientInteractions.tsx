"use client";

import { useEffect } from "react";
import { usePathname } from "next/navigation";

export default function ClientInteractions() {
  const pathname = usePathname();

  useEffect(() => {
    // 1. Re-initialize Tier Accordions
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
    }

    // 2. Re-initialize Logo Wall cycle
    function initLogoWall() {
      const walls = document.querySelectorAll<HTMLElement>("[data-logo-wall-cycle-init]");
      walls.forEach((wall) => {
        const list = wall.querySelector<HTMLElement>("[data-logo-wall-list]");
        if (!list) return;
        const items = Array.from(list.querySelectorAll<HTMLElement>("[data-logo-wall-item]"));
        if (items.length <= 8) return;

        let currentIndex = 0;
        const interval = setInterval(() => {
          if (document.hidden) return;
          const visibleCount = window.innerWidth <= 767 ? 4 : window.innerWidth <= 991 ? 6 : 8;
          items.forEach((item, idx) => {
            const isVisible = (idx >= currentIndex && idx < currentIndex + visibleCount) ||
              (currentIndex + visibleCount > items.length && idx < (currentIndex + visibleCount) % items.length);
            item.style.display = isVisible ? "block" : "none";
          });
          currentIndex = (currentIndex + 1) % items.length;
        }, 3000);

        return () => clearInterval(interval);
      });
    }

    // 3. Smooth scroll with Lenis if available
    document.documentElement.classList.add("lenis");

    // 4. Trigger base scripts
    initTiers();
    initLogoWall();

    // Trigger custom events so existing astro modules listen if needed
    window.dispatchEvent(new Event("astro:page-load"));
  }, [pathname]);

  return null;
}
