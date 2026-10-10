# ADR-012: Native mobile apps — SwiftUI (iOS) and Jetpack Compose (Android)

**Status:** Accepted (2026-09-24) · **Source:** Master Documentation ADR-006
(SwiftUI), 10_VOICE_WEB_MOBILE; product decision to prioritise a native feel
on both platforms.

## Decision

The mobile human endpoint is built natively:

- **iOS:** Swift + SwiftUI (`apps/ios`), async/await, Keychain for tokens,
  AVFoundation for voice capture, APNs for approvals.
- **Android:** Kotlin + Jetpack Compose (`apps/android`), coroutines,
  tokens sealed with an Android Keystore AES‑GCM key (Jetpack Security's
  EncryptedSharedPreferences is deprecated), MediaRecorder for voice capture,
  FCM for approvals.

Both talk to the same `/api/v1` backend as the web app. There is no shared UI
code; the shared contract is the OpenAPI spec (`docs/openapi.yaml`) and the
product behaviour described in the Master Documentation (Home, Ask, Capture,
Attention/Approvals, Activity).

The Expo app (`apps/mobile`) was a prototype that showed fabricated data and a
scripted voice demo; it is superseded and should not ship.

## Consequences

- Two codebases to maintain; mitigated by keeping business logic in the API
  and each app thin (auth, networking, presentation).
- Realtime voice (LiveKit) is deferred: the first voice loop is push-to-talk
  → upload audio → existing transcription → Ask/Remember.
- Android 17 blocks apps from private‑network addresses unless they hold
  `ACCESS_LOCAL_NETWORK`. The app requests it only when the chosen server is a
  private IPv4 or `.local` host (self‑hosted workspaces, local development).
- Espresso must be ≥ 3.7 for instrumented tests on API 36+; Compose testing
  still pulls 3.5 transitively, so the app pins it.

## Addendum: photo capture (2026-09-28)

Phase 5's quick capture gained a photo option alongside text and voice, following the same pattern as push-to-talk: capture → read on the server → editable text → private/shared, via a new `POST /photo/describe` (multipart, reuses the vision extractor already used for document OCR and Teach Breno's frame reading).

- **Never present a placeholder as real content.** The existing vision extractor degrades to a labeled placeholder string (`"(Vision OCR API key not configured or call failed)"`) when nothing is configured — a reasonable, honestly-labeled fallback for a document kept as a binary attachment, but wrong for a capture flow where the person is about to save that text as something they said or noted. `ImageVisionExtractor` gained `ExtractText`, which shares the exact same provider-calling logic (no duplication, `Extract`'s existing contract and tests untouched) but returns `ErrVisionUnavailable` instead of the placeholder when nothing usable came back — configured or not.
- **iOS:** `PhotoButton` (`PhotosPicker` for the library, `UIImagePickerController` for the camera, gated on `UIImagePickerController.isSourceTypeAvailable(.camera)` so it degrades gracefully on the Simulator and cameraless devices). `NSCameraUsageDescription` added; `PhotosPicker` needs no privacy key.
- **Android:** `PhotoButton` (`ActivityResultContracts.PickVisualMedia` — the system Photo Picker, no storage permission — and `TakePicture` via a new `FileProvider`). No `CAMERA` permission is needed (an implicit intent launches the camera app rather than using the camera hardware directly); a missing camera app is caught and reported rather than crashing. Gallery picks are decoded and re-encoded as JPEG (handles HEIC and other source formats, and downscales to at most 2048px) so the server always receives a supported type.
- Verified live against the real vision model: a photo of an order record was read back accurately; no vision configured, an unsupported file type and an empty upload all fail clearly rather than degrading to placeholder text.

## Addendum: commitments on mobile (2026-09-28)

List, mark-done and snooze for commitments on both apps, reached from Home's "You promised" card. Neither app has full-screen navigation infrastructure beyond its tab root, so this stayed a locally-scoped screen (an extra `NavigationStack` push on iOS; a local toggle state plus a new optional back button on `ScreenScaffold` on Android) rather than introducing a navigation framework for one feature.

- **Snooze needed no new status.** `PATCH /commitments/{id}/status` now accepts `due` alone, which resets `status` to `pending` with the later date — `ListDueWithHorizon`'s existing `status == pending` + `IsDue` filter already drops it from "due soon" until the new date, unchanged.
- **Android's `JsonNamingStrategy.SnakeCase` transforms `@SerialName` too.** This project assumed (reasonably, but wrongly) that an explicit `@SerialName` on a property exempts it from the app-wide naming strategy — confirmed false with a direct diagnostic (`@SerialName("XyzCamelWeird")` still encoded as `xyz_camel_weird`). The Go API's `dueAt`/`artifactID`/`artifactTitle` commitment fields are plain camelCase, not snake_case, so this would have silently decoded them as null. `@JsonNames` is unaffected by the naming strategy (used as a literal decode key) and is the fix — confirmed with the same kind of diagnostic before trusting it. Worth remembering for any future Android model with an irregular Go JSON tag.
- iOS needed a parallel but different fix: `APIClient.encoder` had never set `dateEncodingStrategy`, so encoding a `Date` (the snooze request's `due` field — the first `Encodable` in the app to carry one) would have sent a Unix timestamp instead of RFC 3339.

## Addendum: streaming answers on mobile (2026-09-28)

Web already streamed Ask answers over SSE (backend, BFF proxy, hook, five call sites) before this session — only iOS and Android were still asking with a single blocking POST. Brought both to parity: `URLSession.bytes(for:)` on iOS, an OkHttp `ResponseBody.source()`/okio `BufferedSource` read on Android — both platforms' line-reading primitives already assemble complete UTF-8 lines regardless of TCP chunk boundaries, so no manual buffering was needed on either side, unlike the web hook's own hand-rolled buffer (browsers' `fetch` body reader has no equivalent line primitive).

- The SSE `done` event's payload is the bare `SearchAnswerData` shape, not the usual `{success,data,error}` envelope — both clients decode it directly.
- Both platforms fall back to the existing blocking POST on any streaming failure (flag off, dropped connection, no `done` event) — mirroring the web hook's `askStream`/`ask` fallback pattern, so the feature can ship (and be flagged on per org) without every client being perfectly reliable over SSE.
- iOS's `onChunk` callback needed `@MainActor` and an explicit `await` from inside `APIClient`'s actor-isolated method — otherwise it would mutate SwiftUI `@State` from a background actor context, a Swift 6 strict-concurrency violation (not caught by the compiler until the closure is actually typed `@MainActor`, so this needed deliberate attention rather than trial-and-error).
- Live-verified against the real running API and real model before trusting either implementation's parsing: `event: chunk` frames (including multi-byte UTF-8 split across frames) followed by one `event: done` carrying the unwrapped `Answer` JSON, exactly the shape both parsers assume.

## Addendum: push notifications (2026-09-29)

Closes Phase 5. Both apps register a device token with the backend's new `internal/push` package (real APNs and FCM senders — see the audit report §31 for the server side) right after sign-in, and unregister it on sign-out.

- **iOS and Android needed genuinely different "is this configured" answers.** iOS's Push Notifications capability is a build-time entitlement (`aps-environment` in `project.yml`) — it costs nothing to declare even without a real APNs key, since nothing at build time depends on Apple's actual credentials. Android's Firebase Messaging SDK is different: it needs a project-specific `google-services.json` at *build* time (the Google Services Gradle plugin generates resources from it), and that file doesn't exist without the product owner's own Firebase project. So `app/build.gradle.kts` applies the plugin only when the file is present, and a `BuildConfig.FIREBASE_CONFIGURED` flag additionally gates the runtime registration call — verified by actually building debug and release with the file absent, not just reasoning about it.
- **Android needed a token source independent of the sign-in flow.** `FirebaseMessagingService.onNewToken` only fires when FCM mints a *new* token (first install or rotation) — a token obtained before this particular account signed in would never reach the server through that path alone. `AppModel` also proactively asks FCM for whatever token it already has right after sign-in and registers that.
- **A device belongs to a user, not a workspace.** The same phone stays registered as its owner switches between workspaces (`migrations/postgres/085_device_tokens.sql`); only the *content* of a push (an approval, a routine failure) is workspace-scoped.
- **Push is a delivery channel, never the source of truth.** Every push call on both the server (approvals, routines) and both clients (registration, unregistration) is best-effort and swallows its own failures — a person can always still see an approval in the in-app inbox even if push silently isn't configured or a single send failed.
- Real delivery isn't verified live — it needs the product owner's actual Apple APNs key and Firebase project, which this step scaffolds `.env` for but doesn't fabricate. Everything short of that (JWT signature correctness verified cryptographically, HTTP request shape against real test servers, the DB registry, full builds on both platforms with no Firebase file present) was verified for real.
