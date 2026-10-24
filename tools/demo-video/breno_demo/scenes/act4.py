"""Act 4 — ask in plain language; answers arrive with citations.

Beats: the Ask card rises -> the question is typed into the bubble (cue 0
runs over it) -> the answer reveals word by word, then its citation chips
pop -> cue 1 hovers [1] and [2], each opening its source quote tip ->
cue 2 walks the open sources list -> fade to canvas.
"""
from __future__ import annotations

import numpy as np
from manim import AnimationGroup, FadeIn, FadeOut, Group, LaggedStart, rate_functions

from breno_demo.askscreen import (
    CARD_W,
    CARD_X,
    cite_tip,
    ask_card,
)
from breno_demo.framework import BaseScene
from breno_demo.geom import px, v
from breno_demo.fx import click_pulse, cursor, typed_reveal
from breno_demo.palette import LIGHT

TIP_W, TIP_H = 250.0, 96.0


def _np(n: float) -> np.ndarray:
    return np.array([0.0, n * px(1), 0.0])


def _tip_pos(cx: float, cyy: float) -> tuple[float, float]:
    tx = min(max(cx + 8 - TIP_W / 2, CARD_X + 8), CARD_X + CARD_W - TIP_W - 8)
    ty = cyy - 8 - TIP_H
    return tx, ty


class Act4(BaseScene):
    def construct(self):
        t = LIGHT
        self.TTS = "act4"
        self.camera.background_color = t.rgb("bg-canvas")

        card_g, ax = ask_card(t)
        # staged bits start hidden; the card itself shows complete
        word_mobs, badge_pairs = [], []
        for kind, mob in ax["a_words"]:
            if kind[0] == "word":
                word_mobs.append(mob)
            else:
                badge_pairs.append(mob)
        for m in word_mobs:
            m.set_opacity(0.0)
        for b, bm in badge_pairs:
            b.set_opacity(0.0)
            bm.set_opacity(0.0)
        q = ax["q_text"]
        for gl in q:
            gl.set_opacity(0.0)

        card_g.shift(_np(-16.0))
        self.add(card_g)
        self.beat(0.25)
        self.anim(lambda run_time: card_g.animate.shift(_np(16.0)), 0.8)

        cur = cursor()
        cur.move_to(v(1740, 1120))
        self.play(FadeIn(cur), run_time=0.3)

        # ask the question and reveal the answer in the lead-in so cue 0
        # narrates a complete ask-and-answer card
        bx, by, bw, bh = ax["bubble"]
        self.play(cur.animate.move_to(v(bx + bw / 2, by + bh / 2)), run_time=0.6)
        p = click_pulse(bx + bw / 2, by + bh / 2, t, r=14)
        self.play(FadeIn(p), run_time=0.13)
        self.play(FadeOut(p), run_time=0.2)
        if q is not None:
            self.play(typed_reveal(q, 1.6),
                      rate_func=rate_functions.linear, run_time=1.6)
        wlag = LaggedStart(*[w.animate.set_opacity(1.0) for w in word_mobs],
                           lag_ratio=0.15, run_time=2.2)
        self.play(wlag, run_time=2.2)
        blag = LaggedStart(
            *[AnimationGroup(b.animate.set_opacity(0.15), bm.animate.set_opacity(1.0))
              for b, bm in badge_pairs],
            lag_ratio=0.6, run_time=0.9)
        self.play(blag, run_time=0.9)
        self.beat(0.2)

        # -- cue 0: ask in plain language ----------------------------------------
        self.say(0, hold_after=0.0)

        # -- cue 1: citations you can check --------------------------------------
        self.say(1, hold_after=0.0)

        def hover_cite(n: int, dwell: float):
            cx, cyy, cw, chh = ax["cites"][n]
            tipx, tipy = _tip_pos(cx + cw / 2, cyy)
            tip = cite_tip(t, n)
            tip.move_to(v(tipx + TIP_W / 2, tipy + TIP_H / 2))
            self.play(cur.animate.move_to(v(cx + cw / 2, cyy + chh / 2)), run_time=0.45)
            self.play(FadeIn(tip), run_time=0.3)
            self.beat(dwell)
            self.play(FadeOut(tip), run_time=0.25)

        hover_cite(1, 1.35)
        hover_cite(2, 1.1)

        # -- cue 2: one click to the source --------------------------------------
        self.say(2, hold_after=0.35)

        rows = ax["src_rows"]
        r1 = rows[1]["rect"]
        self.play(cur.animate.move_to(v(r1[0] + r1[2] / 2, r1[1] + r1[3] / 2)), run_time=0.6)
        lit = rows[1]["lit"]
        self.play(lit.animate.set_opacity(1.0), run_time=0.3)
        p = click_pulse(r1[0] + r1[2] / 2, r1[1] + r1[3] / 2, t, r=18)
        self.play(FadeIn(p), run_time=0.14)
        self.play(FadeOut(p), run_time=0.2)
        self.beat(0.6)
        r3 = rows[3]["rect"]
        self.play(cur.animate.move_to(v(r3[0] + r3[2] / 2, r3[1] + r3[3] / 2)), run_time=0.5)
        self.play(rows[3]["lit"].animate.set_opacity(1.0), run_time=0.3)
        self.beat(0.4)

        self.play(FadeOut(Group(card_g, cur)), run_time=0.7)
        self.finish()
