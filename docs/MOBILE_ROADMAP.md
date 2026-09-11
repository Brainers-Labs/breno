# Mobile Roadmap — Breno (Android + iOS together, PWA stays)

> Sample home screen Image 1 is the source-of-truth for layout/gradient; bottom nav preserves PWA `mobile-bottom-nav.tsx` spec; light `FAFAFA` / dark `0F0F10` per Image 2.

## Foundation (done in this PR)

- `apps/mobile` Expo 52 + expo-router + nativewind + SecureStore + SafeArea + Satoshi (woff2→ttf) — one codebase, `ios/` + `android/` via prebuild, `pnpm-workspace.yaml:apps/*` auto-includes.
- `app.json scheme:breno` `background #FAFAFA / splash #0F0F10`, `eas.json` parallel channels `preview` (internal).
- Tabs `Home House/Brain/Activity/User` — `Home→/library`, `Memory→/graph`, `Activity→/meetings+review`, `You→/profile` (map preserves PWA pill `Library+Review` + More sheet semantics).
- Home MVP `app/(tabs)/home.tsx` — `breno` wordmark Satoshi Bold, `Personal v` pill, `Good morning, Ismail.` + `YOUR DAY` `View calendar >` card `2 meetings` + `1 important message` + `3 things keep mind`, `BRENO NOTICED` with `Remind me tomorrow`, `Ask Breno anything` `linear-gradient 135deg #8A5CF6→#6366F1→#3D9BFF` + mic + `Talk to Breno` sub-pill — `FAFAFA` light / `0F0F10` dark, `env(safe-area-inset-bottom)` via `SafeAreaProvider`.
- `lib/api.ts` `EXPO_PUBLIC_API_URL/api/v1` `Authorization Bearer` + `X-Workspace-ID` + refresh 10m (mirror `apps/web/lib/server/backend.ts` + `contexts/auth-context.tsx`), `lib/theme.ts` tokens, `README.md` PWA guide (`manifest.ts` + `sw.js` hand-rolled, not `next-pwa`).

## Multiphased plan (Android Agent A + iOS Agent B simultaneously)

| Phase | Weeks | Goal | Deliverable | Owner |
|---|---|---|---|---|
| 0 Foundation | 1 | Monorepo + tokens + API client — one codebase, two binaries, zero drift | `apps/mobile` boots on both simulators, Satoshi renders, `FAFAFA/0F0F10` toggle | shared |
| 1 Core Tabs | 2 | Preserve PWA bottom nav as expo-router Tabs | 4 tabs `Home/Memory/Activity/You` `84h` + `28px` radius + `insets.bottom+12`, `lucide-react-native` parity | shared |
| 2 Home MVP | 3 | Pixel Image 1 home — light `FAFAFA` dark `0F0F10` + gradient glow | `YourDay/BrenoNoticed/AskBreno` cards, `FAFAFA`/`0F0F10` screenshot diff <8% | shared |
| 3 Data Binding | 4 | Wire `GET /workspaces`, `GET /cards`, `GET /commitments/due?horizon=24h`, auth refresh | `YourDay` counts from `/commitments/due`, `Breno Noticed` artifact, `Ask Breno` SSE | shared |
| 4 Polish | 5 | Labels, bridge, actions, onboarding — close PWA gaps | `SensitivityPill`, `BridgeConfirmModal`, `ConfirmExecute`, `IntroCarousel` 4 slides | shared, platform split `*.ios.tsx` if needed |
| 5 Release | 6 | TestFlight + Play Console internal track — PWA stays fallback | `eas build --platform android|ios --profile preview` → stores, `apps/mobile/README.md` PWA guide | A: Android aab, B: iOS ipa |

See `apps/mobile/TASKS.md` lanes — shared `packages/types` contract-first, `ios/` + `android/` gitignored or shared prebuild lock, `EAS` parallel queues, `Satoshi` `ttf` bundle, `feature/*` branches per `apps/mobile`.

## PWA guide (remains)

`apps/web` PWA `app/manifest.ts: theme #0A0A0F` + `sw.js` cache-first `/_next/static` only + `components/pwa/*` + `middleware.ts` exclude `manifest.webmanifest|sw.js` + `next.config.ts output standalone` stays. Mobile `app.json` `portrait` + `viewportFit cover` → `react-native-safe-area-context` mirrors `env(safe-area-inset-*)`.
