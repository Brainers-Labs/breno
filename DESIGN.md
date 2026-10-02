# Breno Design System (design.md)

## 1. System Vision & Architecture
Breno is a neutral organizational and personal intelligence layer. It preserves what matters, retains contextual continuity across tools, and serves actionable intelligence wherever work happens.

> **Terminology Rule:** Never refer to the platform as a "second brain" or an "AI assistant/chatbot." Strictly refer to Breno as an **Intelligence Layer** or **Organizational Memory Layer**.

---

## 2. Core Color System & Tokens

### Palette Distribution Rule (70 / 20 / 10)
* **70% Neutral:** Warm Cream (`#FFFDF7`) and Surface White (`#FFFFFF`) in light mode; Obsidian (`#09090B`) and Deep Zinc (`#18181B`) in dark mode.
* **20% Structural & Atmosphere:** Grounding Zinc (`#18181B` / `#27272A`) for containers, cards, and structural surfaces; Dual-cycle Living Aurora in Amber (`#F59E0B`) and Lavender (`#C4B5FD`) for contextual ambience.
* **10% Accent:** High-energy Sunset Flame (`#EA580C` / `#F97316`) for active states and primary conversion actions; Amber Spark (`#D97706` / `#F59E0B`) for intelligence status.

### Raw Hex Tokens
* `brand-deep`: `#09090B` (Obsidian canvas base for dark mode, footers, deep backgrounds)
* `brand-forest`: `#18181B` (Deep Zinc; structural cards, pills, high-contrast anchors)
* `brand-emerald`: `#EA580C` (Sunset Flame; primary actions, active states, key focus rings)
* `brand-emerald-hover`: `#C2410C` (Deep sunset hover state)
* `brand-mint`: `#F59E0B` (Amber intelligence indicator; spark states, glowing waveform indicators)
* `brand-soft-mint`: `#FEF3C7` (Warm amber tint accent; notification badges, light-mode active fills)
* `brand-lavender`: `#C4B5FD` (Soft lavender aura; counter-phase intelligence depth)
* `brand-lavender-soft`: `#DDD6FE` (Gentle violet highlight)
* `brand-ivory`: `#FFFDF7` (Warm cream primary canvas; editorial background replacing sterile gray)
* `brand-white`: `#FFFFFF` (Surface card background in light mode; high-contrast typography in dark mode)
* `brand-graphite`: `#18181B` (Primary typography in light mode; secondary dark surface)
* `brand-stone`: `#71717A` (Muted/tertiary typography, disabled states)
* `brand-mist`: `#E4E4E7` (Borders, subtle dividers in light mode)

### CSS Variables
```css
:root {
  /* Light Theme (Default Warm Cream Canvas) */
  --bg-canvas: #FFFDF7;
  --bg-surface: #FFFFFF;
  --bg-surface-subtle: #F4F4F5;
  --border-default: #E4E4E7;
  --border-hover: #D4D4D8;

  --text-primary: #18181B;
  --text-secondary: #71717A;
  --text-inverted: #FFFFFF;

  --action-primary: #EA580C;
  --action-primary-hover: #C2410C;
  --action-primary-text: #FFFFFF;

  --intelligence-accent: #F59E0B;
  --intelligence-soft: #C4B5FD;

  /* Gradients */
  --gradient-intelligence: linear-gradient(135deg, #F97316 0%, #EA580C 50%, #C2410C 100%);
  --gradient-ambient-light: linear-gradient(180deg, #FFFDF7 0%, #FFFFFF 100%);
  --gradient-aurora-amber: radial-gradient(circle, rgba(245, 158, 11, 0.6) 0%, rgba(251, 191, 36, 0.35) 45%, transparent 70%);
  --gradient-aurora-purple: radial-gradient(circle, rgba(196, 181, 253, 0.65) 0%, rgba(221, 214, 254, 0.45) 50%, transparent 75%);
}

[data-theme="dark"] {
  /* Dark Theme */
  --bg-canvas: #09090B;
  --bg-surface: #18181B;
  --bg-surface-elevated: #27272A;
  --border-default: rgba(255, 255, 255, 0.10);
  --border-hover: rgba(255, 255, 255, 0.18);

  --text-primary: #FAFAFA;
  --text-secondary: #A1A1AA;
  --text-muted: #71717A;

  --action-primary: #F97316;
  --action-primary-hover: #EA580C;
  --action-primary-text: #FFFFFF;

  --intelligence-accent: #FBBF24;
  --intelligence-soft: rgba(196, 181, 253, 0.15);

  /* Gradients */
  --gradient-ambient-dark: radial-gradient(circle at 75% 25%, rgba(234, 88, 12, 0.22), transparent 40%),
                          radial-gradient(circle at 90% 80%, rgba(196, 181, 253, 0.14), transparent 35%),
                          #09090B;
}
```

---

## 3. Motion & Atmosphere Specifications
* **Dual-Aurora Oscillation:** Two counter-phase blurred ambient radials (Amber at 8–9s ease-in-out, Lavender at 8–9s with inverse scale and opacity).
* **Marquee Carousel Edge Dissolve:** CSS horizontal mask `linear-gradient(to right, transparent, black 16%, black 84%, transparent)`.
* **Action Shadows:** Primary buttons utilize tinted drop shadows matching the action hue (`box-shadow: 0 10px 25px -5px rgba(234, 88, 12, 0.25)`).
