# Media Upload Backlog — direct image & short-video upload with analysis

**Status:** Deferred, not started. Captured 2026-07-23 after a scoping
discussion; revisit when prioritized. This is a backlog note, not a ratified
plan like the PE docs — no gate numbers yet.

## The ask

"Upload document" should also accept short videos and images, and have them
analyzed (not just stored) — same as a PDF or note gets summarized, tagged,
and folded into the knowledge graph today.

## Why this is bigger than it looks

Today's upload path (`mime_validator.go`) only accepts pdf/docx/txt/md.
"Video" support that exists today is YouTube-URL captions/transcript only
(`capture_service.go`) — there is no raw video file upload, and no vision-
capable model wired in anywhere in this codebase. Every existing AI provider
(Qwen, GLM, optional Claude) is text-only; the one non-text provider
(DashScope/Whisper transcription) is audio-only.

This splits into two genuinely different features:

1. **Images** — needs a new vision-capable model call (OCR + captioning).
   Moderate lift: one new provider integration point, following the same
   env-gated pattern as the existing providers (`ai/providers/*`), plus a new
   `extractor.Extractor` implementation for image MIME types.
2. **Short videos** — "analyzed" could mean:
   - **Audio-only transcription** (cheap): reuse the existing `Transcriber`
     interface, ignore the visual track entirely. Note the existing YouTube
     audio-fallback path (`transcribeYouTubeAudio`) has its own real bug
     (tracked separately — DashScope transcriber requires a remote
     `AudioURL` but is only ever given a local `FilePath` for this path, so
     it currently fails for every uncaptioned video, not just this feature)
     that should be fixed regardless of whether direct video upload ships.
   - **Full visual understanding** (expensive): no infra for it today,
     meaningfully higher per-upload cost, and a much bigger storage/size-limit
     question since video files dwarf a PDF.

## Recommended scope, when this is picked up

- Ship images + audio-only video transcription first — both reuse or lightly
  extend infra that already exists.
- Treat true visual/frame-level video analysis as a separate, later decision
  once real use cases clarify what "analyzed" needs to mean (a talking-head
  video is a very different problem from a silent screen recording).

## Open questions before implementation starts

- Vision provider choice (Qwen-VL / GLM-4V / Claude vision) — cost and
  latency tradeoffs, same env-gated-optional pattern as existing providers.
- Video file size limits and storage cost — storage today is local disk only
  (`infrastructure/storage/local`); an S3/R2-compatible backend is a
  prerequisite for anything beyond small test videos.
- Whether "short video" gets a hard duration/size cap up front, and how that
  interacts with the existing transcription-minutes metering.
