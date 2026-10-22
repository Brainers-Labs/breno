"""Render orchestrator: TTS -> per-scene manim renders -> concat -> voice mix.

Usage:
    python -m breno_demo.render                 # everything missing / changed
    python -m breno_demo.render --scene act1    # one scene
    python -m breno_demo.render --res 960,540   # quick preview sizes
    python -m breno_demo.render --force-tts     # re-synthesize all narration

Pipeline
--------
1. edge-tts narration + word timings (cache hashed by text).
2. Each act renders with manim's file writer directly (import path kept as a
   package so relative imports work; the manim CLI's standalone import would
   break them). Sound comes from BaseScene.add_sound at the right offsets.
3. Per-scene mp4s are concatenated losslessly-ish by re-encode to the shared
   resolution; out/breno-demo.mp4 is the deliverable.
"""
from __future__ import annotations

import argparse
import subprocess
import sys
from pathlib import Path

from breno_demo import tts as tts_mod
from breno_demo.narration import NARRATION
from breno_demo.tts import MEDIA

ROOT = Path(__file__).resolve().parent.parent
ACTS = [f"act{i}" for i in range(1, 11)]


def _venv_python() -> Path:
    return Path(sys.executable)


def render_scene(scene: str, res: str, fps: int = 30) -> Path:
    out = _render_one(scene, res, fps)
    return out


def _render_one(scene: str, res: str, fps: int) -> Path:
    args = [
        sys.executable, "-X", "utf8", "-m", "breno_demo.preview",
        f"breno_demo.scenes.{scene}.{scene.capitalize()}", res,
        "--fps", str(fps),
    ]
    print("render:", " ".join(args[3:]))
    subprocess.run(args, check=True)
    w, h = res.split(",")
    path = MEDIA / "videos" / f"{h}p{fps}" / f"{scene.capitalize()}.mp4"
    if not path.exists():
        raise RuntimeError(f"expected render at {path}")
    return path


def concat(parts: list[Path], out: Path, res: str, fps: int):
    tmp = out.with_suffix(".concat.txt")
    tmp.write_text("\n".join(f"file '{p.as_posix()}'" for p in parts), "utf-8")
    subprocess.run(
        ["ffmpeg", "-y", "-f", "concat", "-safe", "0", "-i", str(tmp),
         "-c:v", "libx264", "-pix_fmt", "yuv420p", "-crf", "18",
         "-r", str(fps), "-c:a", "aac", "-b:a", "192k", str(out)],
        check=True,
    )
    tmp.unlink(missing_ok=True)
    print("wrote", out)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--scene", action="append", default=None, help="act scene(s); default all")
    ap.add_argument("--res", default="1920,1080")
    ap.add_argument("--fps", type=int, default=30)
    ap.add_argument("--force-tts", action="store_true")
    args = ap.parse_args()

    scenes = args.scene or ACTS
    tts_mod.synthesize_all(NARRATION, force=args.force_tts)

    parts = [_render_one(s, args.res, args.fps) for s in scenes]
    if len(parts) > 1:
        out = ROOT / "out" / f"breno-demo-{'-'.join(scenes)}.mp4"
        out.parent.mkdir(exist_ok=True)
        concat(parts, out, args.res, args.fps)
    else:
        print("single scene, no concat:", parts[0])


if __name__ == "__main__":
    main()
