# Intelligence Explorer UX Specification

## Company Brain — Phase 2.8

---

## 1. User Journey & Navigation
The Intelligence Explorer is the primary visual gateway into Company Brain's organizational knowledge:
1. **Interactive Exploration**: Users access the Knowledge Canvas, which renders a visual network representation of parsed entities and connections.
2. **Interactive Layout Controls**: Users can toggle between `circular`, `grid`, `hierarchical` (categorized by type), or simple concentric `force` layouts.
3. **Canvas Operations**: The canvas supports zoom, pan, element dragging, legend toggles, and mini-map overlays for navigating density.
4. **Search & Filter Controls**: The top toolbar allows users to type queries to highlight matches, select type categories from dropdowns, and filter low-confidence facts using a slider.

---

## 2. Details Inspection & Drawer Patterns
Selecting nodes or edges triggers the sliding details drawer:
- **Node Selection**:
  - Highlights the chosen node and dims other nodes/edges.
  - Draws detailed information (name, type, description, confidence metrics, and processing metadata).
  - Fetches and displays linked evidence quotes showing document titles, chunks, confidence, run ID, and prompt/model versions.
- **Edge Selection**:
  - Renders relationship type and details.
  - Lists the supporting evidence IDs and source document counts.

---

## 3. Accessibility & Response Rules
- **Color Contrast**: Custom styles from `entity_theme.ts` use readable text over high-contrast translucent backgrounds (e.g., slate/indigo dark interfaces).
- **Keyboard Access**: Node selections and drawer closures support standard key controls (`Escape` to close drawers).
- **Responsive Layout**: Sidebar inspector positions on the right on desktop, adapting to full-width overlays on mobile screens.
