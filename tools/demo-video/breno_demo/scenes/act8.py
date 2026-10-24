"""Act 8 — portability: export everything, take it anywhere.

Beats: the Export card rises -> cue 0 clicks "Start export" on the whole-
workspace row and plays the build-then-ready sequence (Start export →
Building… → Download .zip) -> cue 1 walks the quick downloads (Markdown
archive, Breno bundle) and the import row -> fade to canvas.
"""
from __future__ import annotations

import numpy as np
from manim import FadeIn, FadeOut, Group, Rotate

from breno_demo.framework import BaseScene
from breno_demo.geom import px, v
from breno_demo.portscreen import CARD_X, _sbtn, port_card
from breno_demo.fx import click_pulse, cursor, spotlight
from breno_demo.palette import LIGHT


def _np(n: float) -> np.ndarray:
    return np.array([0.0, n * px(1), 0.0])


class Act8(BaseScene):
    def construct(self):
        t = LIGHT
        self.TTS = "act8"
        self.camera.background_color = t.rgb("bg-canvas")

        card_g, ax = port_card(t)
        card_g.shift(_np(-16.0))
        self.add(card_g)
        self.beat(0.25)
        self.anim(lambda run_time: card_g.animate.shift(_np(16.0)), 0.8)

        cur = cursor()
        cur.move_to(v(1740, 1120))
        self.play(FadeIn(cur), run_time=0.3)

        # -- cue 0: not a lock-in; export on demand --------------------------------
        self.say(0, hold_after=0.0)

        row0 = ax["export_rows"][0]
        bx, by = row0["bx"], row0["by"]
        cx, cyy = bx - row0["start"][3] / 2, by + 14
        self.play(cur.animate.move_to(v(cx, cyy)), run_time=0.7)
        p = click_pulse(cx, cyy, t, r=14)
        self.play(FadeIn(p), run_time=0.14)
        self.play(FadeOut(p), run_time=0.2)
        # Start export -> Building…
        building = _sbtn(t, "Building…", "loader-circle", bx, by)
        self.play(FadeOut(row0["start"][0]), FadeOut(row0["start"][1]),
                  FadeOut(row0["start"][2]), FadeIn(building[0]),
                  FadeIn(building[1]), FadeIn(building[2]), run_time=0.3)
        self.play(Rotate(building[1], angle=-2 * np.pi), run_time=1.3)
        # Building… -> Download .zip
        dl = _sbtn(t, "Download .zip", "download", bx, by)
        self.play(FadeOut(building[0]), FadeOut(building[1]), FadeOut(building[2]),
                  FadeIn(dl[0]), FadeIn(dl[1]), FadeIn(dl[2]), run_time=0.3)
        self.beat(0.4)

        # -- cue 1: your knowledge stays with you -----------------------------------
        self.say(1, hold_after=0.0)

        q0, q1 = ax["quick_rows"][0], ax["quick_rows"][1]
        for qr in (q0, q1):
            r = qr["rect"]
            tgt = v(r[0] + r[2] - 40, r[1] + 26)
            self.play(cur.animate.move_to(tgt), run_time=0.55)
        p = click_pulse(tgt[0], tgt[1], t, r=14)
        self.play(FadeIn(p), run_time=0.14)
        self.play(FadeOut(p), run_time=0.2)
        imp = ax["import_rect"]
        self.play(cur.animate.move_to(v(imp[0] + imp[2] / 2, imp[1] + imp[3] / 2)),
                  run_time=0.55)
        sp = spotlight(t, CARD_X + 14, 318.0 + 14, 620.0 - 28, 442.0 - 28, pad=10)
        self.play(FadeIn(sp), run_time=0.4)
        self.beat(0.6)
        self.play(FadeOut(sp), run_time=0.35)

        self.play(FadeOut(Group(card_g, cur, dl[0], dl[1], dl[2])), run_time=0.7)
        self.finish()
