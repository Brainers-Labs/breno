"""Act 1 — landing hero: the dashboard mockup, living charts, theme toggle.

Beats: window entrance → cursor glides the sidebar (capture affordances) →
typewriter question in the ask bar → spotlight tour (stats / growth / origins)
→ growth crosshair sweep → theme toggle crossfade to dark → fade to canvas.
"""
from __future__ import annotations

import numpy as np
from manim import Circle, FadeIn, FadeOut, Group, rate_functions

from breno_demo import charts, data
from breno_demo.framework import BaseScene
from breno_demo.geom import GH, px, rounded_rect, v
from breno_demo.geom import mrgb
from breno_demo.palette import DARK, LIGHT
from breno_demo.screens import home_shell
from breno_demo.typekit import T
from breno_demo.widgets import PBODY_X, PBODY_W, STATS_Y, STAT_H
from breno_demo.fx import click_pulse, cursor, spotlight, typed_reveal

ASK_QUESTION = "Where is our refund policy for EU customers?"
ASK_X = 682.0
ASK_CY = 104.4 + 22.0


class Act1(BaseScene):
    def construct(self):
        t = LIGHT
        self.TTS = "act1"
        self.camera.background_color = t.rgb("bg-canvas")

        shell, axx = home_shell(t)
        sba = axx["sidebar"].anchors
        page = axx["page"]
        ask = page["ask"]

        start_off = np.array([0.0, -22 * px(1), 0.0])
        shell.shift(start_off)
        self.add(shell)
        self.beat(0.35)
        self.anim(
            lambda run_time: shell.animate.shift(np.array([0.0, 22 * px(1), 0.0])),
            1.0,
        )

        cur = cursor()
        cur.move_to(v(1740, GH + 60))
        self.play(FadeIn(cur), run_time=0.3)

        def glide(x, y, rt=0.55, hold=0.3):
            self.play(cur.animate.move_to(v(x, y)), run_time=rt)
            self.beat(hold)

        # -- cue 0: intro over the settled window -----------------------------
        self.say(0, hold_after=0.4)

        # cursor visits the sidebar: knowledge row / new chat
        glide(*sba["knowledge"])
        hover_high(t, self, sba["knowledge"])
        glide(*sba["new_chat"])
        hover_high(t, self, sba["new_chat"])

        # typewriter into the ask bar
        self.play(cur.animate.move_to(v(ASK_X + 40, ASK_CY)), run_time=0.7)
        self.beat(0.2)
        placeholder, caret = ask["placeholder"], ask["caret"]
        typed = T(ASK_QUESTION, 13, color=t.rgb("text-primary"))
        typed.move_to(v(ASK_X, ASK_CY + 2))
        self.add(typed)
        caret.set_opacity(0.0)
        self.play(placeholder.animate.set_opacity(0.0), run_time=0.25)
        self.play(typed_reveal(typed, 1.5), rate_func=rate_functions.linear, run_time=1.5)
        caret.move_to(v(ASK_X + typed.width / px(1) + 3, ASK_CY + 2))
        for _ in range(2):
            self.play(caret.animate.set_opacity(1.0), run_time=0.18)
            self.beat(0.34)
            self.play(caret.animate.set_opacity(0.0), run_time=0.18)
            self.beat(0.26)

        # -- cue 1 & 2: knowledge stays organized; growth ---------------------
        self.say(1)
        self.say(2, hold_after=0.3)

        # crosshair hand-off: day-28 kit -> a moving sweep to day 12
        grw = page["growth"]
        kit = grw["hover"]

        self.play(FadeOut(kit), run_time=0.25)
        sweep = charts.growth_hover(t, grw["x"], grw["y"], grw["w"], grw["h"], grw["points"], 12)
        self.play(FadeIn(sweep), run_time=0.4)
        self.beat(0.5)
        self.play(FadeOut(sweep), run_time=0.3)
        self.play(FadeIn(kit), run_time=0.35)

        # -- cue 3: origins spotlight -----------------------------------------
        self.say(3)
        sh = spotlight(t, PBODY_X + 558 + 14, page_row2_y(), 272, 194)
        self.play(FadeIn(sh), run_time=0.45)
        self.beat(0.5)
        self.play(FadeOut(sh), run_time=0.45)

        # -- cue 4: theme toggle ----------------------------------------------
        self.play(cur.animate.move_to(v(*sba["theme_toggle"])), run_time=0.6)
        self.play(FadeIn(p := click_pulse(*sba["theme_toggle"], t)), run_time=0.14)
        self.play(FadeOut(p), run_time=0.24)
        self.say(4, hold_after=1.0)

        dark_shell, _ = home_shell(DARK)
        self.camera.background_color = DARK.rgb("bg-canvas")
        self.play(
            FadeOut(shell, run_time=0.55),
            FadeIn(dark_shell, run_time=0.55),
        )
        self.beat(1.0)
        self.play(FadeOut(Group(dark_shell, cur), run_time=0.8))
        self.finish()


def page_row2_y() -> float:
    from breno_demo.widgets import ROW2_Y

    return ROW2_Y


def hover_high(t, scene, xy, w: float = 208.0):
    """A soft pill flash behind a sidebar row while the cursor is on it."""
    x, y = xy
    pill = rounded_rect(w, 34, 9, fill=t.rgb("bg-surface-subtle"))
    pill.move_to(v(x + w / 2, y))
    pill.set_stroke(width=0)
    scene.play(FadeIn(pill), run_time=0.2)
    scene.beat(0.25)
    scene.play(FadeOut(pill), run_time=0.2)
