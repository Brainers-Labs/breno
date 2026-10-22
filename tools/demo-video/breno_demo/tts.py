"""TTS: edge-tts narration with word-boundary timings.

Produces, per act and cue:  media/tts/<act>_<i>.mp3  +  media/tts/manifest.json
{ "<act>_<i>": {"duration": s, "words": [[start, end, word], ...]} }

Word timings come from WordBoundary stream events; they drive the animated
captions (karaoke-style highlight). Everything is cached: a cue is only
re-synthesized when its text changes (hash in the manifest).
"""
from __future__ import annotations

import asyncio
import hashlib
import json
from pathlib import Path

import edge_tts

VOICE = "en-US-AriaNeural"
RATE = "+0%"           # keep natural; bump to "+8%" if the cut feels slow
MEDIA = Path(__file__).resolve().parent.parent / "media"

# per-cue silence gaps (s) around speech, used by the framework
GAP_BEFORE = 0.25
GAP_AFTER = 0.45


def _manifest_path() -> Path:
    return MEDIA / "tts" / "manifest.json"


async def _synthesize(text: str, mp3: Path):
    words = []      # [(start_s, end_s, word)]
    chunks = []
    com = edge_tts.Communicate(text, VOICE, rate=RATE, boundary="WordBoundary")
    async for event in com.stream():
        if event["type"] == "audio":
            chunks.append(event["data"])
        elif event["type"] == "WordBoundary":
            start = event["offset"] / 1e7          # 100ns ticks -> s
            dur = event["duration"] / 1e7
            words.append([round(start, 3), round(start + dur, 3), event["text"]])
    mp3.write_bytes(b"".join(chunks))
    return words


def synthesize_all(narration: dict[str, list[str]], force: bool = False) -> dict:
    """(Re)generate mp3s + manifest; returns the manifest dict."""
    MEDIA.mkdir(parents=True, exist_ok=True)
    (MEDIA / "tts").mkdir(exist_ok=True)
    mpath = _manifest_path()
    manifest = json.loads(mpath.read_text("utf-8")) if mpath.exists() and not force else {}

    for act, cues in narration.items():
        for i, text in enumerate(cues):
            key = f"{act}_{i}"
            digest = hashlib.sha1(f"{VOICE}|{RATE}|{text}".encode()).hexdigest()[:10]
            entry = manifest.get(key, {})
            mp3 = MEDIA / "tts" / f"{key}.mp3"
            if force or entry.get("hash") != digest or not mp3.exists():
                words = asyncio.run(_synthesize(text, mp3))
                entry = {"hash": digest, "duration": (words[-1][1] if words else 0.0), "words": words}
                manifest[key] = entry
            entry.setdefault("duration", 0.0)
    mpath.write_text(json.dumps(manifest, indent=1), "utf-8")
    return manifest


def cue_len(manifest: dict, act: str, i: int) -> float:
    return manifest[f"{act}_{i}"]["duration"]


if __name__ == "__main__":
    from breno_demo.narration import NARRATION

    m = synthesize_all(NARRATION, force=False)
    print(f"synthesized {len(m)} cues")
    for act, cues in NARRATION.items():
        total = sum(cue_len(m, act, i) for i in range(len(cues)))
        print(f"  {act}: {total:.1f}s")
