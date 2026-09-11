# Mobile Parallel Lanes — Agent A (Android) + Agent B (iOS)

> One codebase `apps/mobile` — two binaries. Contract-first, no forking.

## Lane file (add rows as you claim)

| Task | Owner | Status | File(s) |
|---|---|---|---|
| Foundation scaffold `package.json/app.json/eas.json` | shared | done | `apps/mobile/package.json` `app.json` `eas.json` |
| Design tokens `FAFAFA/0F0F10` + `Satoshi` + `safe-area` | shared | done | `tailwind.config.js` `global.css` `lib/theme.ts` |
| Tabs `Home/Memory/Activity/You` | shared | done | `app/(tabs)/_layout.tsx` |
| Home screen `YourDay/BrenoNoticed/AskBreno` | shared | done | `app/(tabs)/home.tsx` `components/home/*` |
| API client `lib/api.ts` + auth + workspace switch | shared | done | `lib/api.ts` |
| Android `android/` prebuild + gradle | Agent A |todo| `android/app/build.gradle` |
| iOS `ios/` prebuild + pods | Agent B |todo| `ios/Podfile` |
| Home data binding `dueCommitments` | shared | todo | `components/home/YourDay.tsx` wire |
| Bridge modal | shared | todo | `components/bridge/*` |
| Sensitivity pill | shared | todo | integrate `SensitivityPill` |
| EAS preview builds | shared | todo | `eas build --platform` |

## Rules

1. **Single codebase:** Do not create `apps/mobile-ios`. Platform split via `Platform.select` or `*.ios.tsx`.
2. **Contract-first:** Lock `lib/api.ts` `GET /workspaces` + `switchWorkspace` before UI.
3. **Tokens 1:1:** `tailwind.config.js` is source-of-truth — lint forbids raw `#FAFAFA` outside config (alias `paper-0`, `ink-1000`).
4. **Icons:** `lucide-react-native` only, map `Home House/Brain/Activity/User` deterministically.
5. **Prebuild:** `expo prebuild` writes `ios/` + `android/` — don't commit without coordinating `git status`.
6. **Risk:** `BRENO_VISION: Personal P4 ambient` is `[PRE-MVP][GAP]` blocked until Attention Engine — no background capture sensors until Go service exists.
