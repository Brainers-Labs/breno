import type { Variants, Transition } from "framer-motion";

// A single easing curve governs the whole landing: a confident ease-out with no
// overshoot. Nothing bounces — everything decelerates like it was engineered.
export const ease = [0.22, 1, 0.36, 1] as const;

export const springSoft: Transition = { type: "spring", stiffness: 120, damping: 20, mass: 0.6 };

// Reveal: content rises and sharpens into place. Used via <Reveal/>.
export const reveal: Variants = {
  hidden: { opacity: 0, y: 24, filter: "blur(6px)" },
  show: {
    opacity: 1,
    y: 0,
    filter: "blur(0px)",
    transition: { duration: 0.7, ease },
  },
};

// Stagger container: children reveal in a calm cascade.
export const stagger = (delayChildren = 0, staggerChildren = 0.08): Variants => ({
  hidden: {},
  show: { transition: { delayChildren, staggerChildren } },
});

// Standard viewport trigger — fire once, a little before fully in view.
export const inView = { once: true, amount: 0.3, margin: "0px 0px -10% 0px" } as const;
