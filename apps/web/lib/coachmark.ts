// Shared positioning math for onboarding-style coachmarks (onboarding-tour.tsx
// and the library-item card-tour) — measures a target element's real
// position and places a card beside it, with a highlight rect for the ring.

// Assumed upper bounds for the card's own size, used only to keep it inside
// the viewport — the card's real width/height is set by its content (w-fit,
// capped by a max-w in the component), so a short step renders visibly
// smaller than a long one instead of every step sharing one fixed box.
export const CARD_MAX_WIDTH = 320;
export const CARD_MAX_HEIGHT = 260;
const GAP = 16;
const MARGIN = 16;

export interface Placement {
  top: number;
  left: number;
  highlight?: { top: number; left: number; width: number; height: number };
}

export function computePlacement(target: Element | null): Placement {
  if (!target) {
    return { top: window.innerHeight / 2, left: window.innerWidth / 2 };
  }
  const rect = target.getBoundingClientRect();
  const vw = window.innerWidth;
  const vh = window.innerHeight;

  const spaceRight = vw - rect.right;
  let top: number;
  let left: number;
  if (spaceRight >= CARD_MAX_WIDTH + GAP + MARGIN) {
    // Room to the right (the common case — rail/toolbar items on the left):
    // vertically centered against the target.
    left = rect.right + GAP;
    top = rect.top + rect.height / 2 - CARD_MAX_HEIGHT / 2;
  } else {
    // Not enough room to the right (near the right edge): drop below
    // instead, right-aligned to the target.
    left = rect.right - CARD_MAX_WIDTH;
    top = rect.bottom + GAP;
  }
  left = Math.min(Math.max(left, MARGIN), vw - CARD_MAX_WIDTH - MARGIN);
  top = Math.min(Math.max(top, MARGIN), vh - CARD_MAX_HEIGHT - MARGIN);

  return {
    top,
    left,
    highlight: { top: rect.top - 6, left: rect.left - 6, width: rect.width + 12, height: rect.height + 12 },
  };
}
