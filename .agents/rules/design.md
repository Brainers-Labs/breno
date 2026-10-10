# Breno Design System (design.md)

## 1. System Vision & Architecture
Breno is a neutral organizational and personal intelligence layer. It preserves what matters, retains contextual continuity across tools, and serves actionable intelligence wherever work happens.

> **Terminology Rule:** Never refer to the platform as a "second brain" or an "AI assistant/chatbot." Strictly refer to Breno as an **Intelligence Layer** or **Organizational Memory Layer**.

---

## 2. Core Color System & Tokens

### Palette Distribution Rule (70 / 20 / 10)
* **70% Neutral:** Ivory (`#F7F8F4`) in light mode; Deep (`#071412`) and Graphite (`#161B19`) in dark mode.
* **20% Structural Green:** Forest (`#0D2924`) for cards, secondary containers, and structural surfaces.
* **10% Accent:** Emerald (`#176B5B`) for active states/primary buttons; Mint (`#8FD8BF`) for intelligence indicators.

### Raw Hex Tokens
* `brand-deep`: `#071412` (Almost-black green; canvas base for dark mode, footers, splash screens)
* `brand-forest`: `#0D2924` (Deep green; dark-mode card surfaces, panels, elevated navigation)
* `brand-emerald`: `#176B5B` (Primary brand green; primary actions, active states, key focus rings)
* `brand-mint`: `#8FD8BF` (Intelligence indicator; waveform states, subtle gradients, live AI badges)
* `brand-soft-mint`: `#CDEDE0` (Tint accent; notification badges, light-mode active fills)
* `brand-ivory`: `#F7F8F4` (Primary light canvas; editorial background replacing raw white)
* `brand-white`: `#FFFFFF` (Surface card background in light mode; high-contrast typography in dark mode)
* `brand-graphite`: `#161B19` (Primary typography in light mode; secondary dark surface)
* `brand-stone`: `#7C8581` (Muted/tertiary typography, disabled states)
* `brand-mist`: `#E5EBE7` (Borders, subtle dividers in light mode)

### CSS Variables
```css
:root {
  /* Light Theme (Default Canvas) */
  --bg-canvas: #F7F8F4;
  --bg-surface: #FFFFFF;
  --bg-surface-subtle: #E8EFEB;
  --border-default: #E5EBE7;
  --border-hover: #D8E2DD;

  --text-primary: #161B19;
  --text-secondary: #7C8581;
  --text-inverted: #FFFFFF;

  --action-primary: #176B5B;
  --action-primary-hover: #21816E;
  --action-primary-text: #FFFFFF;

  --intelligence-accent: #8FD8BF;
  --intelligence-soft: #CDEDE0;

  /* Gradients */
  --gradient-intelligence: linear-gradient(135deg, #0D2924 0%, #176B5B 55%, #8FD8BF 100%);
  --gradient-ambient-light: linear-gradient(180deg, #F7F8F4 0%, #CDEDE0 50%, #FFFFFF 100%);
}

[data-theme="dark"] {
  /* Dark Theme */
  --bg-canvas: #071412;
  --bg-surface: #0D2924;
  --bg-surface-elevated: #112F29;
  --border-default: rgba(205, 237, 224, 0.10);
  --border-hover: rgba(143, 216, 191, 0.25);

  --text-primary: #F7F8F4;
  --text-secondary: #9BA8A3;
  --text-muted: #7C8581;

  --action-primary: #176B5B;
  --action-primary-hover: #21816E;
  --action-primary-text: #FFFFFF;

  --intelligence-accent: #8FD8BF;
  --intelligence-soft: rgba(205, 237, 224, 0.08);

  /* Gradients */
  --gradient-ambient-dark: radial-gradient(circle at 75% 25%, rgba(23, 107, 91, 0.28), transparent 35%),
                          radial-gradient(circle at 90% 80%, rgba(143, 216, 191, 0.10), transparent 30%),
                          #071412;
}
```
