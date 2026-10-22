"""Scene framework: BaseScene with narration sync and karaoke captions.

Timeline model
--------------
Manim advances frame time sequentially; `add_sound()` starts at the *current*
scene time (time_offset defaults to 0). So `say(i)` simply: waits GAP_BEFORE,
starts the mp3, shows the caption, waits the cue's duration while
highlighting words with their real TTS timings, then waits GAP_AFTER.
Everything stays in sync by construction.

`self.anim(fn, seconds)` runs any play()-style call on the clock;
`self.beat(seconds)` waits. Scenes call `say(0)`, `say(1)`, ... in order.
"""
from __future__ import annotations

import json
from pathlib import Path

from manim import FadeIn, FadeOut, Scene

from breno_demo.captions import caption_group
from breno_demo.tts import MEDIA

GAP_BEFORE = 0.25
GAP_AFTER = 0.45


class BaseScene(Scene):
    TTS: str = "act1"          # which narration act this scene speaks

    def setup(self):
        mpath = MEDIA / "tts" / "manifest.json"
        self.manifest = json.loads(mpath.read_text("utf-8")) if mpath.exists() else {}
        self._cue_i = -1

    def cue_key(self, i: int) -> str:
        return f"{self.TTS}_{i}"

    def cue(self, i: int) -> dict:
        return self.manifest[self.cue_key(i)]

    def cue_duration(self, i: int) -> float:
        return float(self.cue(i)["duration"])

    # -- narration ----------------------------------------------------------

    def say(self, i: int, *, hold_after: float = 0.0, karaoke: bool = True):
        """Speak cue i now: sound starts immediately; caption tracks words."""
        key = self.cue_key(i)
        if key not in self.manifest:
            raise RuntimeError(f"missing TTS cue {key} — run tts.py first")
        cue = self.cue(i)
        self.wait(GAP_BEFORE)
        self.add_sound(str(MEDIA / "tts" / f"{key}.mp3"))

        cap = caption_group(cue["words"])
        self.play(FadeIn(cap), run_time=0.22)
        t_done = 0.22
        if karaoke:
            for w_start, _w_end, _word, word_mob in cap.words:
                # word timings are relative to audio start; the caption
                # appeared 0.22s in, so translate by that much.
                dt = max(0.0, w_start + 0.22 - t_done)
                if dt > 0.016:
                    self.wait(dt)
                    t_done += dt
                self.play(word_mob.animate.set_opacity(1.0), run_time=0.02)
                t_done += 0.02
        remaining = max(0.0, cue["duration"] + 0.22 - t_done)
        if remaining > 0:
            self.wait(remaining)
        self.play(FadeOut(cap), run_time=0.18)
        self.wait(GAP_AFTER + hold_after)

    def anim(self, fn, run_time: float):
        fn(run_time=run_time)

    def beat(self, seconds: float):
        self.wait(seconds)

    def finish(self):
        self.wait(0.6)
