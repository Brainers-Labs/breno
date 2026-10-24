"""Act 6 — connect sources once; Breno keeps pulling knowledge in.

Beats: the Sources → Connected tab rises -> the Notion card finishes a sync
(Syncing pill flips to Connected) while cue 0 plays -> cue 1 walks the
connection cards (Slack, Drive, Notion…) -> cue 2 opens Slack's sync-activity
drawer — what is connected, when it last synced -> fade to canvas.
"""
from __future__ import annotations

import numpy as np
from manim import FadeIn, FadeOut, Group, Rotate

from breno_demo.framework import BaseScene
from breno_demo.geom import mrgb, place, px, rounded_rect, sw, v
from breno_demo.srcscreen import _pill_conn, _pill_syncing, src_shell
from breno_demo.icons import icon
from breno_demo.typekit import T
from breno_demo.widgets import PBODY_W, PBODY_X, a
from breno_demo.fx import click_pulse, cursor, spotlight
from breno_demo.palette import LIGHT

DRAWER_W, DRAWER_H = 380.0, 320.0

ACTIVITY = (
    ("Full text ingest", "128 items · 2m ago", "Connected"),
    ("Permissions backfill", "54 items · 3h ago", "Connected"),
    ("Initial sync", "1,204 items · Oct 2", "Connected"),
)


def _np(n: float) -> np.ndarray:
    return np.array([0.0, n * px(1), 0.0])


def _drawer(t, ax_page):
    """The sync-activity drawer, anchored to the window's right edge."""
    from breno_demo.images import soft_shadow

    # inside the browser window, right of the cards column
    dx = 1240.0
    dy = 150.0
    g = Group()
    shd = soft_shadow(DRAWER_W, DRAWER_H, 14, blur=4.0, alpha=0.05)
    shd.move_to(v(dx + DRAWER_W / 2, dy + DRAWER_H / 2 + 2))
    g.add(shd)
    bg = rounded_rect(DRAWER_W, DRAWER_H, 14, fill=t.rgb("bg-surface-elevated"),
                      stroke=t.rgb("border-default"))
    place(bg, dx, dy, ax="l", ay="t")
    g.add(bg)
    head = T("Sync activity — Slack", 13.5, weight="SEMIBOLD", color=t.rgb("text-primary"))
    place(head, dx + 16, dy + 16, ax="l", ay="t")
    xi = icon("x", 13, color=t.rgb("text-secondary"))
    xi.move_to(v(dx + DRAWER_W - 26, dy + 16 + 10))
    g.add(head, xi)
    y = dy + 16 + 20 + 14
    for name, meta, state in ACTIVITY:
        dot = rounded_rect(6, 6, 3, fill=a(t, "success"))
        dot.move_to(v(dx + 22, y + 9))
        nt = T(name, 12, weight="MEDIUM", color=t.rgb("text-primary"))
        place(nt, dx + 34, y, ax="l", ay="t")
        mt = T(f"{meta} · {state}", 11, color=t.rgb("text-muted"))
        place(mt, dx + 34, y + 15, ax="l", ay="t")
        g.add(dot, nt, mt)
        y += 42
    foot = T("Each run keeps your knowledge current — nothing is stale.",
             11.5, color=t.rgb("text-secondary"))
    place(foot, dx + 16, dy + DRAWER_H - 22, ax="l", ay="t")
    return g


class Act6(BaseScene):
    def construct(self):
        t = LIGHT
        self.TTS = "act6"
        self.camera.background_color = t.rgb("bg-canvas")

        shell, sh = src_shell(t)
        page = sh["page"]
        shell.shift(_np(-22.0))
        self.add(shell)
        self.beat(0.3)
        self.anim(lambda run_time: shell.animate.shift(_np(22.0)), 0.9)

        cur = cursor()
        cur.move_to(v(1740, 1120))
        self.play(FadeIn(cur), run_time=0.3)

        # -- cue 0: connect once, Breno keeps pulling -----------------------------
        self.say(0, hold_after=0.0)

        ncard = page["card2"]
        px_right, pcy = ncard["pill_xy"]
        bg, ic, tx = ncard["pill"]
        target = v(px_right + 4, pcy + 10)
        self.play(cur.animate.move_to(target), run_time=0.7)
        p = click_pulse(target[0], target[1], t, r=13)
        self.play(FadeIn(p), run_time=0.13)
        self.play(FadeOut(p), run_time=0.2)
        # spinner turns for a moment
        self.play(Rotate(ic, angle=-2 * np.pi), run_time=1.1)
        # flip: Syncing -> Connected
        cbg, cic, ctx, _w = _pill_conn(t, pcy)
        cbg.move_to(v(px_right + _w / 2, pcy + 10))
        cic.move_to(v(px_right + 10 + 5.5, pcy + 20))
        ctx.move_to(v(px_right + 10 + 11 + 5 + ctx.width / px(1) / 2, pcy + 20))
        self.play(FadeOut(bg), FadeOut(tx), FadeOut(ic), run_time=0.25)
        self.play(FadeIn(cbg), FadeIn(cic), FadeIn(ctx), run_time=0.35)
        self.beat(0.4)

        # -- cue 1: the connected apps --------------------------------------------
        self.say(1, hold_after=0.0)
        for key in ("card0", "card1", "card2"):
            r = page[key]["rect"]
            self.play(cur.animate.move_to(v(r[0] + 30, r[1] + 28)), run_time=0.55)
        self.beat(0.3)

        # -- cue 2: you always know what is connected ------------------------------
        self.say(2, hold_after=0.0)
        r0 = page["card0"]["rect"]
        ax_x, ax_y = r0[0] + r0[2] - 150, r0[1] + 28
        self.play(cur.animate.move_to(v(ax_x, ax_y)), run_time=0.6)
        p = click_pulse(ax_x, ax_y, t, r=14)
        self.play(FadeIn(p), run_time=0.14)
        self.play(FadeOut(p), run_time=0.2)
        drawer = _drawer(t, page)
        drawer.shift(np.array([(DRAWER_W + 20) * px(1), 0.0, 0.0]))
        self.play(drawer.animate.shift(np.array([-(DRAWER_W + 20) * px(1), 0.0, 0.0])),
                  run_time=0.55)
        self.beat(1.1)
        self.play(FadeOut(drawer), run_time=0.4)

        self.play(FadeOut(Group(shell, cur, cbg, cic, ctx)), run_time=0.7)
        self.finish()
