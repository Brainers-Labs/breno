"use client";

import { useEffect, useRef } from "react";
import { usePathname } from "next/navigation";

/**
 * The original site's two-step navigation, with its behaviour unchanged.
 *
 * Only the markup it renders has been rewritten (see
 * scripts/build-breno-content.js). It is passed in as a prop rather than
 * embedded so the HTML stays reviewable as HTML instead of as a 10KB string
 * literal, and so the file reads as a component.
 */
export default function Nav({ html }: { html: string }) {
  const containerRef = useRef<HTMLDivElement>(null);
  const pathname = usePathname();

  useEffect(() => {
    const container = containerRef.current;
    if (!container) return;

    const nav = container.querySelector<HTMLElement>("[data-twostep-nav]");
    if (!nav) return;

    const toggleBtn = nav.querySelector<HTMLButtonElement>('[data-nav-toggle="toggle"]');
    const closeBtns = nav.querySelectorAll<HTMLElement>('[data-nav-toggle="close"]');
    const servicesHead = nav.querySelector<HTMLButtonElement>(".tsnav__acc-head");
    const servicesCol = nav.querySelector<HTMLElement>(".tsnav__col--services");

    const setStatus = (status: "active" | "not-active") => {
      nav.setAttribute("data-nav-status", status);
      const isActive = status === "active";
      toggleBtn?.setAttribute("aria-expanded", String(isActive));
      toggleBtn?.setAttribute("aria-label", isActive ? "Close menu" : "Open menu");
    };

    const isNavActive = () => nav.getAttribute("data-nav-status") === "active";
    const openMenu = () => setStatus("active");
    // Closing puts focus back on the toggle when it was inside the menu, so
    // keyboard users are not dropped at the top of the document.
    const closeMenu = () => {
      const hadFocus = nav.contains(document.activeElement);
      setStatus("not-active");
      if (hadFocus) toggleBtn?.focus();
    };
    const toggleMenu = () => (isNavActive() ? closeMenu() : openMenu());

    // Toggle button handler
    const onToggleClick = (e: MouseEvent) => {
      e.preventDefault();
      toggleMenu();
    };
    toggleBtn?.addEventListener("click", onToggleClick);

    // Open on hover only on a wide screen with a real hover (mouse, trackpad).
    // On a phone or tablet layout (991px and under, where the menu is a stacked
    // panel) it opens and closes by click only, even with a mouse, so it never
    // closes under the pointer. Asked at each event, so resizing the window
    // switches modes without a reload. The whole bar — toggle and panel —
    // counts as "inside", so moving down from the button into the panel does not
    // close it, and a short grace period absorbs the gap between them.
    const hoverMode = window.matchMedia("(hover: hover) and (pointer: fine) and (min-width: 992px)");
    const canHover = () => hoverMode.matches;
    const bar = nav.querySelector<HTMLElement>(".tsnav__bar");
    let leaveTimer: ReturnType<typeof setTimeout> | undefined;
    const onEnterToggle = () => {
      if (!canHover()) return;
      clearTimeout(leaveTimer);
      if (!isNavActive()) setStatus("active");
    };
    const onEnterBar = () => clearTimeout(leaveTimer);
    const onLeaveBar = () => {
      clearTimeout(leaveTimer);
      if (!canHover()) return;
      leaveTimer = setTimeout(() => {
        if (isNavActive()) setStatus("not-active");
      }, 180);
    };
    toggleBtn?.addEventListener("mouseenter", onEnterToggle);
    bar?.addEventListener("mouseenter", onEnterBar);
    bar?.addEventListener("mouseleave", onLeaveBar);

    // Close buttons handler
    const onCloseClick = (e: MouseEvent) => {
      e.preventDefault();
      closeMenu();
    };
    closeBtns.forEach((btn) => btn.addEventListener("click", onCloseClick));

    // Escape key
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape" && isNavActive()) {
        closeMenu();
      }
    };
    document.addEventListener("keydown", onKeyDown);

    // Services accordion toggle
    const onServicesClick = (e: MouseEvent) => {
      e.preventDefault();
      const isOpen = servicesCol?.hasAttribute("data-acc-open") ?? false;
      if (isOpen) {
        servicesCol?.removeAttribute("data-acc-open");
      } else {
        servicesCol?.setAttribute("data-acc-open", "");
      }
      servicesHead?.setAttribute("aria-expanded", String(!isOpen));
    };
    servicesHead?.addEventListener("click", onServicesClick);

    // Keep Tab inside the menu while it is open, wrapping at both ends.
    // Prefers checkVisibility where available so display:none controls are
    // skipped, falling back to offsetParent for older browsers.
    const onKeyDownTab = (e: KeyboardEvent) => {
      if (e.key !== "Tab" || !isNavActive()) return;
      const focusable = Array.from(
        nav.querySelectorAll<HTMLElement>('a[href], button:not([disabled])')
      ).filter((el) =>
        typeof (el as any).checkVisibility === "function"
          ? (el as any).checkVisibility({ checkVisibilityCSS: true })
          : el.offsetParent !== null
      );
      if (!focusable.length) return;
      const first = focusable[0];
      const last = focusable[focusable.length - 1];
      const active = document.activeElement as HTMLElement | null;
      if (!active || !nav.contains(active)) {
        e.preventDefault();
        first.focus();
        return;
      }
      if (e.shiftKey && active === first) {
        e.preventDefault();
        last.focus();
      } else if (!e.shiftKey && active === last) {
        e.preventDefault();
        first.focus();
      }
    };
    document.addEventListener("keydown", onKeyDownTab);

    // Menu links are left as ordinary anchors on purpose. The dither
    // canvases in /_astro are load-once modules with no teardown: they only
    // re-initialise on a real navigation, so routing nav clicks through the
    // client router would leave them bound to the previous page's DOM.

    // Always ensure menu is closed on route load
    closeMenu();

    return () => {
      clearTimeout(leaveTimer);
      toggleBtn?.removeEventListener("mouseenter", onEnterToggle);
      bar?.removeEventListener("mouseenter", onEnterBar);
      bar?.removeEventListener("mouseleave", onLeaveBar);
      toggleBtn?.removeEventListener("click", onToggleClick);
      closeBtns.forEach((btn) => btn.removeEventListener("click", onCloseClick));
      document.removeEventListener("keydown", onKeyDown);
      document.removeEventListener("keydown", onKeyDownTab);
      servicesHead?.removeEventListener("click", onServicesClick);
    };
  }, [pathname]);

  return <div ref={containerRef} style={{ display: "contents" }} dangerouslySetInnerHTML={{ __html: html }} />;
}
