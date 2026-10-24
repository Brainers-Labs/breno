"""Act 3 — open an item: what it is, where it came from, what connects to it.

Beats: the item page rises on the window chrome -> cursor visits the title
and the "Where it came from" panel (spotlight) -> hovering the glossary
term opens the 'Pricing update' entity card -> the Connections list
crossfades in over the content card -> fade to canvas.
"""
from __future__ import annotations

import numpy as np
from manim import FadeIn, FadeOut, Group

from breno_demo.framework import BaseScene
from breno_demo.geom import place, px, rounded_rect, v
from breno_demo.itemscreen import connections_card, item_shell
from breno_demo.palette import LIGHT
from breno_demo.typekit import T
from breno_demo.fx import click_pulse, cursor, spotlight

TOOLTIP_W, TOOLTIP_H = 264.0, 88.0


def _np(n: float) -> np.ndarray:
    return np.array([0.0, n * px(1), 0.0])


def glossary_tip(t):
    """Hover card for the underlined term: entity + its source quote.

    Built around the canvas origin with every child inside the group, then
    screen-anchored by the scene with move_to(v(...)).
    """
    g = Group()
    bg = rounded_rect(TOOLTIP_W, TOOLTIP_H, 12, fill=t.rgb("bg-surface-elevated"),
                      stroke=t.rgb("border-default"))
    place(bg, 0, 0, ax="l", ay="t")
    g.add(bg)
    th1 = T("Pricing update", 12.5, weight="SEMIBOLD", color=t.rgb("text-primary"))
    place(th1, 14, 14, ax="l", ay="t")
    th2 = T("topic · extracted from this item", 11.5, color=t.rgb("text-muted"))
    place(th2, 14, 31, ax="l", ay="t")
    th3 = T("“Existing customers keep their rate", 11.5, color=t.rgb("text-secondary"))
    place(th3, 14, 49, ax="l", ay="t")
    th4 = T("for 90 days after the change.”", 11.5, color=t.rgb("text-secondary"))
    place(th4, 14, 64, ax="l", ay="t")
    g.add(th1, th2, th3, th4)
    return g


class Act3(BaseScene):
    def construct(self):
        t = LIGHT
        self.TTS = "act3"
        self.camera.background_color = t.rgb("bg-canvas")

        shell, sh_anchors = item_shell(t)
        page = sh_anchors["page"]
        shell.shift(_np(-22.0))
        self.add(shell)
        self.beat(0.3)
        self.anim(lambda run_time: shell.animate.shift(_np(22.0)), 0.9)

        cur = cursor()
        cur.move_to(v(1740, 1120))
        self.play(FadeIn(cur), run_time=0.3)

        # -- cue 0: what it is / where it came from ------------------------------
        self.say(0, hold_after=0.25)

        tx, ty, tw, th = page["title"]
        self.play(cur.animate.move_to(v(tx + 60, ty + th / 2)), run_time=0.6)
        p = click_pulse(tx + 60, ty + th / 2, t, r=15)
        self.play(FadeIn(p), run_time=0.13)
        self.play(FadeOut(p), run_time=0.2)

        self.beat(0.4)
        pra = page["prov_rect"]
        self.play(cur.animate.move_to(v(pra[0] + pra[2] / 2, pra[1] + pra[3] / 2)), run_time=0.7)
        sh = spotlight(t, pra[0], pra[1], pra[2], pra[3], pad=10)
        self.play(FadeIn(sh), run_time=0.45)
        self.beat(0.5)
        self.play(FadeOut(sh), run_time=0.4)

        # -- cue 1: key terms explained on the page -------------------------------
        self.say(1, hold_after=0.25)

        tex, tey, tew, teh = page["term"]
        tipx = tex + tew / 2 - TOOLTIP_W / 2
        tipy = tey + 30
        tip = glossary_tip(t)
        tip.move_to(v(tipx + TOOLTIP_W / 2, tipy + TOOLTIP_H / 2))
        self.play(cur.animate.move_to(v(tex + tew / 2, tey + teh / 2)), run_time=0.5)
        self.play(FadeIn(tip), run_time=0.3)
        self.beat(0.9)
        self.play(FadeOut(tip), run_time=0.25)

        # -- cue 2: every related item one click away -----------------------------
        self.say(2, hold_after=0.35)

        tabx, tabw = page["tabs"]["Connections"]
        und = page["tab_underline"]
        self.play(cur.animate.move_to(v(tabx + tabw / 2, 186 + 10)), run_time=0.55)
        p = click_pulse(tabx + tabw / 2, 186 + 10, t, r=16)
        self.play(FadeIn(p), run_time=0.14)
        self.play(FadeOut(p), run_time=0.2)

        conn, rows = connections_card(t)
        conn.shift(_np(-10))
        und_dx = np.array([(tabx + tabw / 2 - 960.0) * px(1) - und.get_x(), 0.0, 0.0])
        self.play(und.animate.shift(und_dx), run_time=0.3)
        self.play(cur.animate.move_to(v(rows[0][0] + 60, rows[0][1] + 20)), run_time=0.4)
        self.play(FadeOut(page["content_group"]), run_time=0.4)
        self.play(FadeIn(conn), conn.animate.shift(_np(10)), run_time=0.5)
        self.beat(0.9)

        p = click_pulse(rows[0][0] + 60, rows[0][1] + 20, t, r=15)
        self.play(FadeIn(p), run_time=0.13)
        self.play(FadeOut(p), run_time=0.2)
        self.play(cur.animate.move_to(v(rows[1][0] + 60, rows[1][1] + 20)), run_time=0.45)
        self.beat(0.3)

        self.play(FadeOut(Group(shell, cur, conn)), run_time=0.7)
        self.finish()
