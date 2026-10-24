"""Act 10 — finale: the home screen (dark), then the brand lockup.

Beats: the dark home dashboard rises -> cue 0 recaps the promise over the
capture bar (Capture once. Recall forever. Take it anywhere.) -> the shell
fades and "Breno. Your knowledge stays with you." lands center -> hold.
"""
from __future__ import annotations

import numpy as np
from manim import FadeIn, FadeOut, Group

from breno_demo.framework import BaseScene
from breno_demo.geom import px, v
from breno_demo.images import logo_mob
from breno_demo.screens import home_shell
from breno_demo.typekit import T, apply_tracking
from breno_demo.fx import spotlight
from breno_demo.palette import DARK
from breno_demo.widgets import ASK_H, ASKBAR_Y, PBODY_W, PBODY_X


def _np(n: float) -> np.ndarray:
    return np.array([0.0, n * px(1), 0.0])


class Act10(BaseScene):
    def construct(self):
        t = DARK
        self.TTS = "act10"
        self.camera.background_color = t.rgb("bg-canvas")

        shell, sh = home_shell(t)
        shell.shift(_np(-22.0))
        self.add(shell)
        self.beat(0.3)
        self.anim(lambda run_time: shell.animate.shift(_np(22.0)), 0.9)

        bar = (PBODY_X, ASKBAR_Y, PBODY_W, ASK_H)
        # -- cue 0: capture once, recall forever, take it anywhere ----------------
        self.say(0, hold_after=0.0)

        sp = spotlight(t, *bar, pad=12)
        self.play(FadeIn(sp), run_time=0.5)
        self.beat(0.7)
        self.play(FadeOut(sp), run_time=0.4)

        # -- cue 1: the brand line --------------------------------------------------
        self.say(1, hold_after=0.0)

        lock = Group()
        mark = logo_mob(28, dark=True)
        mark.move_to(v(913, 500))
        wm = T("Breno", 28, weight="SEMIBOLD", color=t.rgb("text-primary"), tracking=-0.02)
        apply_tracking(wm, -0.02 * 28)
        wm.move_to(v(982, 500))
        tag = T("Your knowledge stays with you.", 15, color=t.rgb("text-secondary"))
        tag.move_to(v(960, 534))
        lock.add(mark, wm, tag)
        self.play(FadeOut(shell), FadeIn(lock), run_time=0.8)
        self.beat(1.4)
        self.play(FadeOut(lock), run_time=0.6)
        self.finish()
