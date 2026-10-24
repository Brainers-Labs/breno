"""Act 7 — turn it outward: AI tools read Breno through one connection.

Beats: the Connect AI page rises -> cue 0 pulses "New token" and highlights
the Assistant-key row (a single token) -> cue 1 walks the setup card (client
tabs, steps, remote URL) and spotlights the authorized Claude grant with its
Ask-questions scope -> cue 2 hops the client tabs, spotlights the MCP
endpoint and proves the copy affordance (Copy -> Copied) -> fade out.
"""
from __future__ import annotations

import numpy as np
from manim import FadeIn, FadeOut, Group

from breno_demo.cascreen import CARD_W, CARD_X, MCP_Y, ca_shell
from breno_demo.framework import BaseScene
from breno_demo.geom import px, v
from breno_demo.icons import icon
from breno_demo.fx import click_pulse, cursor, spotlight
from breno_demo.palette import LIGHT


def _np(n: float) -> np.ndarray:
    return np.array([0.0, n * px(1), 0.0])


class Act7(BaseScene):
    def construct(self):
        t = LIGHT
        self.TTS = "act7"
        self.camera.background_color = t.rgb("bg-canvas")

        shell, sh = ca_shell(t)
        page = sh["page"]
        shell.shift(_np(-22.0))
        self.add(shell)
        self.beat(0.3)
        self.anim(lambda run_time: shell.animate.shift(_np(22.0)), 0.9)

        cur = cursor()
        cur.move_to(v(1740, 1120))
        self.play(FadeIn(cur), run_time=0.3)

        # -- cue 0: connect AI tools with a single token --------------------------
        self.say(0, hold_after=0.0)

        nx, ny, nw, nh = page["new_token"]
        self.play(cur.animate.move_to(v(nx + nw / 2, ny + nh / 2)), run_time=0.7)
        p = click_pulse(nx + nw / 2, ny + nh / 2, t, r=15)
        self.play(FadeIn(p), run_time=0.14)
        self.play(FadeOut(p), run_time=0.2)
        tok = page["token_rect"]
        self.play(cur.animate.move_to(v(tok[0] + 120, tok[1] + 30)), run_time=0.6)
        sp = spotlight(t, *page["token_rect"], pad=10)
        self.play(FadeIn(sp), run_time=0.4)
        self.beat(0.5)
        self.play(FadeOut(sp), run_time=0.35)

        # -- cue 1: answers from Breno, same sources, citations ------------------
        self.say(1, hold_after=0.0)

        tabsx = page["client_tabs"]
        tabs_y = page["tabs_y"]
        ctab_x, ctab_w = tabsx[0]
        self.play(cur.animate.move_to(v(ctab_x + ctab_w / 2, tabs_y + 12)), run_time=0.55)
        p = click_pulse(ctab_x + ctab_w / 2, tabs_y + 12, t, r=13)
        self.play(FadeIn(p), run_time=0.13)
        self.play(FadeOut(p), run_time=0.2)
        gc = page["grant_rect"]
        self.play(cur.animate.move_to(v(gc[0] + gc[2] * 0.4, gc[1] + gc[3] / 2)), run_time=0.6)
        sp = spotlight(t, *page["grant_rect"], pad=10)
        self.play(FadeIn(sp), run_time=0.4)
        self.beat(0.7)
        self.play(FadeOut(sp), run_time=0.35)

        # -- cue 2: one connection, many tools -------------------------------------
        self.say(2, hold_after=0.0)

        for i, (tx_, tw_) in enumerate(tabsx):
            self.play(cur.animate.move_to(v(tx_ + tw_ / 2, tabs_y + 12)), run_time=0.42)
        uc = page["url_code"]
        self.play(cur.animate.move_to(v(uc[0] + uc[2] / 2, uc[1] + 20)), run_time=0.55)
        sp = spotlight(t, *page["setup_rect"], pad=10)
        self.play(FadeIn(sp), run_time=0.4)
        self.beat(0.4)
        # Copy -> Copied (the endpoint row's copy affordance)
        cic = icon("circle-check", 13, color=t.rgb("text-primary"))
        cic.move_to(v(CARD_X + CARD_W - 28 - 6, MCP_Y + 63))
        self.play(FadeIn(cic), run_time=0.25)
        self.beat(0.5)
        self.play(FadeOut(sp), FadeOut(cic), run_time=0.3)

        self.play(FadeOut(Group(shell, cur)), run_time=0.7)
        self.finish()
