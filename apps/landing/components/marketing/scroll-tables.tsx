"use client";

import { useEffect } from "react";

/**
 * On a phone a wide table scrolls sideways inside its own box (see the
 * `.doc__body table` rule in breno.css). A scrolling box that cannot take
 * keyboard focus is unreachable without a mouse or touch, which fails WCAG 2.1.1,
 * so each table in a document body is made a focus stop. It renders nothing.
 */
export default function ScrollTables() {
  useEffect(() => {
    document.querySelectorAll<HTMLTableElement>(".doc__body table").forEach((t) => {
      if (!t.hasAttribute("tabindex")) t.tabIndex = 0;
    });
  }, []);
  return null;
}
