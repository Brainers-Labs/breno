"""Act 5 — organizational memory: the knowledge graph grows and connects.

Beats: the Memory/Graph tab rises -> two new nodes attach with drawn-in
edges while cue 0 plays (recall getting smarter) -> cue 1 clicks the topic
node: the ring highlights and its edges pulse, the details panel is already
showing the passages it came from -> cue 2 nudges the confidence meter and
document count upward -> fade to canvas.
"""
from __future__ import annotations

import numpy as np
from manim import Create, FadeIn, FadeOut, Group, LaggedStart, Line

from breno_demo.framework import BaseScene
from breno_demo.geom import mrgb, place, px, rounded_rect, sw, v
from breno_demo.memscreen import KIND_COLOR, mem_shell
from breno_demo.typekit import T
from breno_demo.widgets import a
from breno_demo.fx import click_pulse, cursor, spotlight
from breno_demo.palette import LIGHT


def _np(n: float) -> np.ndarray:
    return np.array([0.0, n * px(1), 0.0])


class Act5(BaseScene):
    def construct(self):
        t = LIGHT
        self.TTS = "act5"
        self.camera.background_color = t.rgb("bg-canvas")

        shell, sh = mem_shell(t)
        page = sh["page"]
        ox, oy = page["canvas_off"]
        nodes = page["nodes"]
        edges = page["edges"]

        shell.shift(_np(-22.0))
        self.add(shell)
        self.beat(0.3)
        self.anim(lambda run_time: shell.animate.shift(_np(22.0)), 0.9)

        cur = cursor()
        cur.move_to(v(1740, 1120))
        self.play(FadeIn(cur), run_time=0.3)

        def spawn_node(key, label, kind, ncx, ncy, links):
            """A new node + drawn-in edges, built hidden for cue 0."""
            gadd = Group()
            col = a(t, KIND_COLOR[kind])
            d = 26 if kind != "topic" else 34
            node = rounded_rect(d, d, d / 2, fill=col)
            place(node, ox + ncx - d / 2, oy + ncy - d / 2, ax="l", ay="t")
            node.set_stroke(width=0)
            lab = T(label, 10.5, color=t.rgb("text-primary"))
            lab.move_to(v(ox + ncx, oy + ncy + d / 2 + 9))
            node.set_opacity(0.0)
            lab.set_opacity(0.0)
            gadd.add(node, lab)
            lines = []
            for lkey in links:
                lnd = nodes[lkey]
                ln = Line(v(ox + ncx, oy + ncy), v(ox + lnd[3], oy + lnd[4]),
                          stroke_color=mrgb(t.rgb("border-hover")), stroke_width=sw(1.2))
                ln.set_stroke(opacity=0.0)
                lines.append(ln)
            return gadd, lines

        nfaq, lfaq = spawn_node("faq", "FAQ — billing", "doc", 150, 160, ["pricing"])
        nleo, lleo = spawn_node("leo", "leo.m", "person", 440, 40, ["pricing", "adr"])

        # -- cue 0: recall gets smarter ------------------------------------------
        self.say(0, hold_after=0.0)
        self.add(nfaq, nleo)
        self.play(Create(lfaq[0]), run_time=0.6)
        nfaq[0].set_opacity(1.0)
        nfaq[1].set_opacity(1.0)
        nleo[0].set_opacity(1.0)
        nleo[1].set_opacity(1.0)
        self.play(Create(lleo[0]), Create(lleo[1]), run_time=0.9)
        self.beat(0.3)

        # -- cue 1: the graph is the organizational memory ------------------------
        self.say(1, hold_after=0.0)
        npr = nodes["pricing"]
        cx, cyy = ox + npr[3], oy + npr[4]
        ring = rounded_rect(npr[2] + 14, npr[2] + 14, (npr[2] + 14) / 2,
                            fill=None, stroke=t.rgb("accent"))
        ring.move_to(v(cx, cyy))
        self.play(cur.animate.move_to(v(cx, cyy)), run_time=0.7)
        p = click_pulse(cx, cyy, t, r=20)
        self.play(FadeIn(p), run_time=0.14)
        self.play(FadeOut(p), run_time=0.2)
        self.play(FadeIn(ring), run_time=0.3)
        from_pricing = [ln for ln in edges if
                        abs(ln.get_start()[0] - v(ox + 420, oy + 110)[0]) < 1]
        flash = LaggedStart(*[ln.animate.set_stroke(color=mrgb(t.rgb("chart-3")),
                                                    width=sw(2.4)) for ln in from_pricing],
                            lag_ratio=0.25, run_time=1.0)
        self.play(flash, run_time=1.0)
        self.beat(0.4)
        spa = spotlight(t, *page["canvas_rect"], pad=8)
        self.play(FadeIn(spa), run_time=0.4)
        self.beat(0.6)
        self.play(FadeOut(spa), run_time=0.35)
        self.play(FadeOut(ring), run_time=0.3)

        # -- cue 2: retrieval keeps improving -------------------------------------
        self.say(2, hold_after=0.35)
        bar = page["conf_bar_fg"]
        val = page["conf_val"]

        self.play(bar.animate.stretch(0.97 / 0.92, 0, about_point=bar.get_left()),
                  run_time=0.7)
        from manim import ReplacementTransform

        newval = T("97%", 16, weight="SEMIBOLD", color=t.rgb("text-primary"))
        newval.move_to(val.get_center())
        self.play(ReplacementTransform(val, newval), run_time=0.4)
        self.beat(0.5)

        self.play(FadeOut(Group(shell, cur, nfaq, nleo, *lfaq, *lleo, newval)),
                  run_time=0.7)
        self.finish()
