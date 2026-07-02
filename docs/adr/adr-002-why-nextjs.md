# ADR-002: Selection of Next.js for Frontend Application

* **Status**: Accepted
* **Date**: 2026-07-02
* **Deciders**: CEO, Technical Co-Founder, Project Manager, Lead Staff Engineer
* **Context**: The Company Brain frontend requires a polished, highly responsive, dashboard-like user interface. It needs to support a drag-and-drop ingestion interface, a conversational search drawer, a chronological timeline panel, and an interactive spatial relationship node graph utilizing React Flow. The frontend must hydrate quickly and support easy local and cloud deployment (e.g., Vercel).

* **Decision**: Use **Next.js 15 (App Router)** with React 19, TypeScript, and Tailwind CSS.

* **Rationale**:
  1. **React Flow Integration**: React Flow is the industry-standard UI framework for rendering interactive graphical nodes and layouts. React Flow works directly with React state and components, and fits seamlessly into a React/Next.js client-side workspace.
  2. **Monorepo Readiness**: Next.js fits natively into a monorepo setup (using pnpm workspaces) and shares development setups, style variables, and configs easily.
  3. **Optimized Rendering**: The App Router permits Server Components for static/read-only initial dashboard states, combined with fast Client Components for interactive canvas graphs and websockets, reducing client-side bundle size.
  4. **Deployment Velocity**: Next.js is optimized for zero-config deployments to Vercel, allowing us to publish frontend changes instantly throughout the 7-day sprint.

* **Trade-offs & Alternatives**:
  * *Vite (Single Page Application)*: While Vite bypasses routing framework overhead, Next.js provides a unified structure (including standard server components and built-in routing) which eliminates the need to select and configure custom React routers. The team has standardized on Next.js to leverage unified build configurations.
  * *D3.js (Raw DOM layout)*: We evaluated building a custom D3 graph. However, D3.js requires manual DOM reconciliation and extensive layout configuration. React Flow provides high-performance (60 FPS) canvas capabilities out of the box, reducing front-end development time from days to hours.
