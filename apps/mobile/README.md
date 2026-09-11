# Breno Mobile — Foundation

**Stack:** Expo 52 + expo-router + nativewind + expo-secure-store + react-native-safe-area-context + lucide-react-native + Satoshi
**Monorepo:** `pnpm-workspace.yaml: apps/*` — `apps/mobile` is sibling to `apps/web` + `apps/api` → shared `packages/types`, `packages/sdk-ts` wrapper.
**Created:** Week 1 Phase 0 foundation — one codebase, two binaries (Android + iOS together).

## Quick start

```bash
pnpm install
pnpm --filter mobile dev        # start expo dev client (choose a/i)
pnpm --filter mobile dev:android
pnpm --filter mobile dev:ios
# EAS builds (parallel queues)
pnpm --filter mobile build:android # eas build --platform android --profile preview
pnpm --filter mobile build:ios     # eas build --platform ios --profile preview
```

Env: `EXPO_PUBLIC_API_URL=http://localhost:8080` (dev) — mirror `NEXT_PUBLIC_API_URL` `apps/web/lib/server/backend.ts:17` `normalizeOrigin`. Add to `.env.example`.

## PWA stays — guide

`apps/web` PWA is **hand-rolled, not next-pwa** (`app/manifest.ts:17` `display standalone / start_url /library`, `public/sw.js:2564` cache-first `/_next/static` only, `components/pwa/service-worker-registration.tsx`, `pwa/install-prompt.tsx`, `pwa/splash-screen.tsx`, `middleware.ts:matcher` excludes `manifest.webmanifest|sw.js|offline.html`). That remains the web installable baseline. `apps/mobile` is Expo native with `app.json scheme:breno`, `orientation:portrait`, `backgroundColor FAFAFA` light / `0F0F10` dark. Do not touch `apps/web/components/mobile/mobile-bottom-nav.tsx:129` grouped pill — keep spec reference (`pb-[calc(env(safe-area-inset-bottom)+12px)]`, `bottom-sheet.tsx:60` swipe) via `react-native-safe-area-context` `insets.bottom`.

Many things will change — `apps/web` pill `Library+Review` vs mobile 4 tabs `Home/Memory/Activity/You` per Image 1 is intentional divergence in labels but shared routes (`Home→/library`, `Memory→/graph`, `Activity→/meetings+review`, `You→/profile`).

## Design system

- **Colors:** Light `FAFAFA` (`paper-0 FAFAFA` `tailwind.config.js:paper`) / Dark `0F0F10` (`ink-1000 0F0F10`, `space 0F0F10` per Image 2 `Color Palette: #FAFAFA Ivory, #0F0F10 Charcoal, #6B6B6F Slate, #ABA9AD Stone`). Use `apps/web/tailwind.config.ts` tokens via `nativewind` alias — **no raw `#hex` outside `tailwind.config.js`**.
- **Gradient/layout:** `Ask Breno` pill `linear-gradient 135deg #8A5CF6→#6366F1→#3D9BFF` (`globals.css:198 electric-gradient`) via `expo-linear-gradient`, glow top-right `rgba(99,102,241,0.10)`.
- **Nav bar:** Preserve PWA nav spec (`mobile-bottom-nav.tsx: pill h-14 rounded-full bg-paper-0 dark:bg-ink-900, active bg-ink-1000`) but implement as `expo-router` `Tabs` 4 tabs `Home House/Brain/Activity/User` — same `lucide-react-native` icons.
- **Typography:** Satoshi 400/500/700 (`apps/web/public/fonts/satoshi/Satoshi-*.woff2` → `assets/fonts/Satoshi-*.ttf` via `expo-font useFonts`), title `Satoshi-Bold`, `viewportFit: cover` → `SafeAreaProvider`.

## Architecture

- **API:** `lib/api.ts` wraps `EXPO_PUBLIC_API_URL/api/v1` (`apiUrl` mirrors `backendUrl`), headers `Authorization Bearer <jwt>` + `X-Workspace-ID` (`effectiveWorkspace` + `console.warn` fallback per `sdk-ts/src/client.ts:52`), refresh `POST /api/v1/auth/refresh` every 10m (same as `contexts/auth-context.tsx:290`).
- **Workspace:** `GET /api/v1/workspaces` (fallback `organizations`) → `WorkspaceSwitcher` (same UI as `components/layout/org-switcher.tsx:125 Workspaces eyebrow, Personal P`), `POST /api/v1/auth/switch-org {org_id}` → re-mint tokens → `SecureStore workspace_id` → navigate `home`.
- **Home data:** `YourDay` → `GET /commitments/due?horizon=24h` (Phase 5 horizon 24h), `Breno Noticed` → first `pending` with `artifactID`, `Ask Breno` → `POST /api/v1/search/ask` SSE.

## Parallel lanes — Agent A (Android) + Agent B (iOS) simultaneously

Single codebase `apps/mobile` — **do not fork** `mobile-ios/mobile-android`. Split via `*.ios.tsx`/`*.android.tsx` or `Platform.select`. Shared contract: `packages/types` + `docs/openapi.yaml` (`apps/api` Go monolith `/api/v1/*`). `ios/` + `android/` generated via `expo prebuild` — **gitignore** or shared prebuild lock. `EAS Build` parallel (`android` vs `ios` queues). See `TASKS.md`.
