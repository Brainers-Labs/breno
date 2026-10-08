"use client";

import { useEffect, useRef } from "react";
import { usePathname } from "next/navigation";

const NAV_HTML = "<nav class=\"tsnav\" data-twostep-nav data-nav-status=\"not-active\" aria-label=\"Main\" data-astro-cid-wpvy4v7s><div class=\"tsnav__bg\" data-nav-toggle=\"close\" aria-hidden=\"true\" data-astro-cid-wpvy4v7s></div><div class=\"tsnav__wrap\" data-astro-cid-wpvy4v7s><div class=\"tsnav__width\" data-astro-cid-wpvy4v7s><div class=\"tsnav__bar\" data-astro-cid-wpvy4v7s><div class=\"tsnav__back\" aria-hidden=\"true\" data-astro-cid-wpvy4v7s><div class=\"tsnav__back-bg\" data-astro-cid-wpvy4v7s></div></div><div class=\"tsnav__top\" data-astro-cid-wpvy4v7s><a class=\"tsnav__logo\" href=\"/\" aria-label=\"Legency Media home\" data-astro-cid-wpvy4v7s><img src=\"/img/logo.svg\" alt=\"Legency\" width=\"231\" height=\"57\" data-astro-cid-wpvy4v7s></a><button class=\"tsnav__toggle\" data-nav-toggle=\"toggle\" aria-expanded=\"false\" aria-controls=\"nav-panel\" aria-label=\"Open menu\" data-astro-cid-wpvy4v7s><span class=\"tsnav__toggle-icon\" aria-hidden=\"true\" data-astro-cid-wpvy4v7s><i class=\"tsnav__toggle-bar\" data-astro-cid-wpvy4v7s></i><i class=\"tsnav__toggle-bar\" data-astro-cid-wpvy4v7s></i></span><span class=\"tsnav__toggle-words\" aria-hidden=\"true\" data-astro-cid-wpvy4v7s><span class=\"tsnav__toggle-word tsnav__toggle-word--menu\" data-astro-cid-wpvy4v7s>Menu</span><span class=\"tsnav__toggle-word tsnav__toggle-word--close\" data-astro-cid-wpvy4v7s>Close</span></span></button><div class=\"tsnav__top-line\" aria-hidden=\"true\" data-astro-cid-wpvy4v7s></div></div><div class=\"tsnav__bottom\" id=\"nav-panel\" data-astro-cid-wpvy4v7s><div class=\"tsnav__bottom-overflow\" data-astro-cid-wpvy4v7s><div class=\"tsnav__bottom-inner\" data-astro-cid-wpvy4v7s><div class=\"tsnav__row\" data-astro-cid-wpvy4v7s><div class=\"tsnav__col tsnav__col--info\" data-astro-cid-wpvy4v7s><p class=\"tsnav__eyebrow tsnav__eyebrow--site\" data-astro-cid-wpvy4v7s>Site</p><ul class=\"tsnav__ul\" data-astro-cid-wpvy4v7s><li data-astro-cid-wpvy4v7s><a class=\"tsnav__li\" href=\"/\" data-astro-cid-wpvy4v7s>Home</a></li><li data-astro-cid-wpvy4v7s><a class=\"tsnav__li\" href=\"/about/\" data-astro-cid-wpvy4v7s>About</a></li><li data-astro-cid-wpvy4v7s><a class=\"tsnav__li\" href=\"/how-we-work/\" data-astro-cid-wpvy4v7s>How we work</a></li><li data-astro-cid-wpvy4v7s><a class=\"tsnav__li\" href=\"/case-studies/\" data-astro-cid-wpvy4v7s>Case studies</a></li><li data-astro-cid-wpvy4v7s><a class=\"tsnav__li\" href=\"/blog/\" data-astro-cid-wpvy4v7s>Blog</a></li><li data-astro-cid-wpvy4v7s><a class=\"tsnav__li\" href=\"/resources/\" data-astro-cid-wpvy4v7s>Resources</a></li><li data-astro-cid-wpvy4v7s><a class=\"tsnav__li\" href=\"/get-in-touch/\" data-astro-cid-wpvy4v7s>Get in touch</a></li></ul><div class=\"tsnav__social\" data-astro-cid-wpvy4v7s><a href=\"https://www.linkedin.com/company/legencymedia/\" target=\"_blank\" rel=\"noopener\" aria-label=\"Legency Media on LinkedIn\" data-astro-cid-wpvy4v7s><svg width=\"30\" height=\"30\" viewBox=\"0 0 24 24\" fill=\"currentColor\" aria-hidden=\"true\" data-astro-cid-wpvy4v7s><path d=\"M20.447 20.452h-3.554v-5.569c0-1.328-.027-3.037-1.852-3.037-1.853 0-2.136 1.445-2.136 2.939v5.667H9.351V9h3.414v1.561h.046c.477-.9 1.637-1.85 3.37-1.85 3.601 0 4.267 2.37 4.267 5.455v6.286zM5.337 7.433a2.062 2.062 0 1 1 0-4.125 2.062 2.062 0 0 1 0 4.125zM7.119 20.452H3.555V9h3.564v11.452zM22.225 0H1.771C.792 0 0 .774 0 1.729v20.542C0 23.227.792 24 1.771 24h20.451C23.2 24 24 23.227 24 22.271V1.729C24 .774 23.2 0 22.225 0z\" data-astro-cid-wpvy4v7s></path></svg></a></div></div><div class=\"tsnav__col tsnav__col--services\" data-astro-cid-wpvy4v7s><p class=\"tsnav__eyebrow tsnav__eyebrow--services\" data-astro-cid-wpvy4v7s>Services</p><button class=\"tsnav__acc-head\" aria-expanded=\"false\" aria-controls=\"nav-services\" data-astro-cid-wpvy4v7s><span data-astro-cid-wpvy4v7s>Services</span><span class=\"tsnav__acc-chip\" aria-hidden=\"true\" data-astro-cid-wpvy4v7s><i data-astro-cid-wpvy4v7s></i><i data-astro-cid-wpvy4v7s></i></span></button><div class=\"tsnav__acc\" id=\"nav-services\" data-astro-cid-wpvy4v7s><div class=\"tsnav__acc-clip\" data-astro-cid-wpvy4v7s><div class=\"tsnav__services-row\" data-astro-cid-wpvy4v7s><div class=\"tsnav__groups\" data-astro-cid-wpvy4v7s><div class=\"tsnav__group\" data-astro-cid-wpvy4v7s><span class=\"tsnav__group-label\" data-astro-cid-wpvy4v7s>Websites</span><ul class=\"tsnav__group-list\" data-astro-cid-wpvy4v7s><li data-astro-cid-wpvy4v7s><a class=\"tsnav__link\" href=\"/services/webflow-enterprise/\" data-astro-cid-wpvy4v7s><span class=\"tsnav__link-title\" data-astro-cid-wpvy4v7s>Webflow Enterprise</span><span class=\"tsnav__link-blurb\" data-astro-cid-wpvy4v7s>Webflow builds for complex sites and the teams who manage them.</span></a></li><li data-astro-cid-wpvy4v7s><a class=\"tsnav__link\" href=\"/services/webflow-support/\" data-astro-cid-wpvy4v7s><span class=\"tsnav__link-title\" data-astro-cid-wpvy4v7s>Webflow support</span><span class=\"tsnav__link-blurb\" data-astro-cid-wpvy4v7s>Ongoing development and technical support for your Webflow site.</span></a></li><li data-astro-cid-wpvy4v7s><a class=\"tsnav__link\" href=\"/services/wordpress-to-webflow-migration/\" data-astro-cid-wpvy4v7s><span class=\"tsnav__link-title\" data-astro-cid-wpvy4v7s>WordPress to Webflow</span><span class=\"tsnav__link-blurb\" data-astro-cid-wpvy4v7s>A planned migration with URL mapping, redirects and search checks.</span></a></li><li data-astro-cid-wpvy4v7s><a class=\"tsnav__link\" href=\"/services/astro-agency/\" data-astro-cid-wpvy4v7s><span class=\"tsnav__link-title\" data-astro-cid-wpvy4v7s>Astro web development</span><span class=\"tsnav__link-blurb\" data-astro-cid-wpvy4v7s>Fast static sites in your own repository, on the same design system.</span></a></li></ul></div><div class=\"tsnav__group\" data-astro-cid-wpvy4v7s><span class=\"tsnav__group-label\" data-astro-cid-wpvy4v7s>Search &amp; AI</span><ul class=\"tsnav__group-list\" data-astro-cid-wpvy4v7s><li data-astro-cid-wpvy4v7s><a class=\"tsnav__link\" href=\"/services/search-ai-visibility/\" data-astro-cid-wpvy4v7s><span class=\"tsnav__link-title\" data-astro-cid-wpvy4v7s>Search &amp; AI visibility</span><span class=\"tsnav__link-blurb\" data-astro-cid-wpvy4v7s>SEO and AI visibility work based on how buyers research your category.</span></a></li><li data-astro-cid-wpvy4v7s><a class=\"tsnav__link\" href=\"/aeo-agency/\" data-astro-cid-wpvy4v7s><span class=\"tsnav__link-title\" data-astro-cid-wpvy4v7s>AEO agency</span><span class=\"tsnav__link-blurb\" data-astro-cid-wpvy4v7s>Improve how AI tools find and describe your business, with citation tracking.</span></a></li><li data-astro-cid-wpvy4v7s><a class=\"tsnav__link\" href=\"/services/technical-seo/\" data-astro-cid-wpvy4v7s><span class=\"tsnav__link-title\" data-astro-cid-wpvy4v7s>Technical SEO</span><span class=\"tsnav__link-blurb\" data-astro-cid-wpvy4v7s>Fix technical issues affecting search visibility and page performance.</span></a></li></ul></div><div class=\"tsnav__group\" data-astro-cid-wpvy4v7s><span class=\"tsnav__group-label\" data-astro-cid-wpvy4v7s>Conversion</span><ul class=\"tsnav__group-list\" data-astro-cid-wpvy4v7s><li data-astro-cid-wpvy4v7s><a class=\"tsnav__link\" href=\"/services/conversion-rate-optimization/\" data-astro-cid-wpvy4v7s><span class=\"tsnav__link-title\" data-astro-cid-wpvy4v7s>Conversion rate optimisation</span><span class=\"tsnav__link-blurb\" data-astro-cid-wpvy4v7s>Review key pages, improve conversion and test changes where traffic allows.</span></a></li><li data-astro-cid-wpvy4v7s><a class=\"tsnav__link\" href=\"/services/conversion-measurement/\" data-astro-cid-wpvy4v7s><span class=\"tsnav__link-title\" data-astro-cid-wpvy4v7s>Measurement &amp; reporting</span><span class=\"tsnav__link-blurb\" data-astro-cid-wpvy4v7s>Reliable tracking and monthly reports on progress and next steps.</span></a></li><li data-astro-cid-wpvy4v7s><a class=\"tsnav__link\" href=\"/b2b-web-design/\" data-astro-cid-wpvy4v7s><span class=\"tsnav__link-title\" data-astro-cid-wpvy4v7s>B2B web design</span><span class=\"tsnav__link-blurb\" data-astro-cid-wpvy4v7s>Pages that answer the questions buyers and their colleagues ask.</span></a></li></ul></div></div><aside class=\"tsnav__book\" data-astro-cid-wpvy4v7s><canvas class=\"tsnav__book-dither\" data-nav-dither width=\"1\" height=\"1\" aria-hidden=\"true\" hidden data-astro-cid-wpvy4v7s></canvas><p class=\"tsnav__book-title\" data-astro-cid-wpvy4v7s>Let's talk about your next priorities.</p><div class=\"tsnav__book-cta\" data-astro-cid-wpvy4v7s><a class=\"btn-bubble-arrow btn-bubble-arrow--blue\" href=\"/get-in-touch/\" data-astro-cid-ekguhzzh=\"true\"><div class=\"btn-bubble-arrow__arrow\" aria-hidden=\"true\" data-astro-cid-ekguhzzh><svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 24 24\" width=\"100%\" class=\"btn-bubble-arrow__arrow-svg\" data-astro-cid-ekguhzzh><polyline points=\"18 8 18 18 8 18\" fill=\"none\" stroke=\"currentColor\" stroke-miterlimit=\"10\" stroke-width=\"1.5\" data-astro-cid-ekguhzzh></polyline><line x1=\"18\" y1=\"18\" x2=\"5\" y2=\"5\" fill=\"none\" stroke=\"currentColor\" stroke-miterlimit=\"10\" stroke-width=\"1.5\" data-astro-cid-ekguhzzh></line></svg></div><div class=\"btn-bubble-arrow__content\" data-astro-cid-ekguhzzh><span class=\"btn-bubble-arrow__content-text\" data-astro-cid-ekguhzzh>Get in touch</span></div><div class=\"btn-bubble-arrow__arrow is--duplicate\" aria-hidden=\"true\" data-astro-cid-ekguhzzh><svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 24 24\" width=\"100%\" class=\"btn-bubble-arrow__arrow-svg\" data-astro-cid-ekguhzzh><polyline points=\"18 8 18 18 8 18\" fill=\"none\" stroke=\"currentColor\" stroke-miterlimit=\"10\" stroke-width=\"1.5\" data-astro-cid-ekguhzzh></polyline><line x1=\"18\" y1=\"18\" x2=\"5\" y2=\"5\" fill=\"none\" stroke=\"currentColor\" stroke-miterlimit=\"10\" stroke-width=\"1.5\" data-astro-cid-ekguhzzh></line></svg></div></a></div></aside></div></div></div></div></div></div></div></div></div><div class=\"tsnav__mobile-cta\" data-astro-cid-wpvy4v7s><a class=\"btn-bubble-arrow btn-bubble-arrow--blue\" href=\"/get-in-touch/\" data-astro-cid-ekguhzzh=\"true\"><div class=\"btn-bubble-arrow__arrow\" aria-hidden=\"true\" data-astro-cid-ekguhzzh><svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 24 24\" width=\"100%\" class=\"btn-bubble-arrow__arrow-svg\" data-astro-cid-ekguhzzh><polyline points=\"18 8 18 18 8 18\" fill=\"none\" stroke=\"currentColor\" stroke-miterlimit=\"10\" stroke-width=\"1.5\" data-astro-cid-ekguhzzh></polyline><line x1=\"18\" y1=\"18\" x2=\"5\" y2=\"5\" fill=\"none\" stroke=\"currentColor\" stroke-miterlimit=\"10\" stroke-width=\"1.5\" data-astro-cid-ekguhzzh></line></svg></div><div class=\"btn-bubble-arrow__content\" data-astro-cid-ekguhzzh><span class=\"btn-bubble-arrow__content-text\" data-astro-cid-ekguhzzh>Get in touch</span></div><div class=\"btn-bubble-arrow__arrow is--duplicate\" aria-hidden=\"true\" data-astro-cid-ekguhzzh><svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 24 24\" width=\"100%\" class=\"btn-bubble-arrow__arrow-svg\" data-astro-cid-ekguhzzh><polyline points=\"18 8 18 18 8 18\" fill=\"none\" stroke=\"currentColor\" stroke-miterlimit=\"10\" stroke-width=\"1.5\" data-astro-cid-ekguhzzh></polyline><line x1=\"18\" y1=\"18\" x2=\"5\" y2=\"5\" fill=\"none\" stroke=\"currentColor\" stroke-miterlimit=\"10\" stroke-width=\"1.5\" data-astro-cid-ekguhzzh></line></svg></div></a></div></div><div class=\"tsnav__cta\" data-astro-cid-wpvy4v7s><a class=\"btn-bubble-arrow btn-bubble-arrow--blue\" href=\"/get-in-touch/\" data-astro-cid-ekguhzzh=\"true\"><div class=\"btn-bubble-arrow__arrow\" aria-hidden=\"true\" data-astro-cid-ekguhzzh><svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 24 24\" width=\"100%\" class=\"btn-bubble-arrow__arrow-svg\" data-astro-cid-ekguhzzh><polyline points=\"18 8 18 18 8 18\" fill=\"none\" stroke=\"currentColor\" stroke-miterlimit=\"10\" stroke-width=\"1.5\" data-astro-cid-ekguhzzh></polyline><line x1=\"18\" y1=\"18\" x2=\"5\" y2=\"5\" fill=\"none\" stroke=\"currentColor\" stroke-miterlimit=\"10\" stroke-width=\"1.5\" data-astro-cid-ekguhzzh></line></svg></div><div class=\"btn-bubble-arrow__content\" data-astro-cid-ekguhzzh><span class=\"btn-bubble-arrow__content-text\" data-astro-cid-ekguhzzh>Get in touch</span></div><div class=\"btn-bubble-arrow__arrow is--duplicate\" aria-hidden=\"true\" data-astro-cid-ekguhzzh><svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 24 24\" width=\"100%\" class=\"btn-bubble-arrow__arrow-svg\" data-astro-cid-ekguhzzh><polyline points=\"18 8 18 18 8 18\" fill=\"none\" stroke=\"currentColor\" stroke-miterlimit=\"10\" stroke-width=\"1.5\" data-astro-cid-ekguhzzh></polyline><line x1=\"18\" y1=\"18\" x2=\"5\" y2=\"5\" fill=\"none\" stroke=\"currentColor\" stroke-miterlimit=\"10\" stroke-width=\"1.5\" data-astro-cid-ekguhzzh></line></svg></div></a></div></div></nav>";

export default function Nav() {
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

    // Menu links are left as ordinary anchors on purpose. Every other link on
    // the site already triggers a full page load, and the Astro bundles in
    // /_astro (Base, Footer, the enquiry form, the dither canvases) are
    // load-once modules with no teardown - they only re-initialise on a real
    // navigation. Routing nav clicks through the client router left those
    // scripts bound to the previous page's DOM.

    // Always ensure menu is closed on route load
    closeMenu();

    return () => {
      toggleBtn?.removeEventListener("click", onToggleClick);
      closeBtns.forEach((btn) => btn.removeEventListener("click", onCloseClick));
      document.removeEventListener("keydown", onKeyDown);
      document.removeEventListener("keydown", onKeyDownTab);
      servicesHead?.removeEventListener("click", onServicesClick);
    };
  }, [pathname]);

  return <div ref={containerRef} style={{ display: "contents" }} dangerouslySetInnerHTML={{ __html: NAV_HTML }} />;
}
