"""Act 9 — permissions and the audit trail (landing SecurityPreview).

Beats: the two cards rise -> cue 0 switches Visibility to "Only me" and the
change is recorded as a new top row of the audit list (rows shift down, the
card already reserves the row) -> cue 1 opens that row: the detail panel with
action / outcome / resource / IP and the before-after diff slides in while
the card grows behind it -> cue 2 walks the evidence and the answers-can-only-
read footer -> fade to canvas.
"""
from __future__ import annotations

import numpy as np
from manim import FadeIn, FadeOut, Group, LaggedStart

from breno_demo.framework import BaseScene
from breno_demo.geom import place, px, rounded_rect, v
from breno_demo.secscreen import (
    GY,
    HELP_PRIV,
    NEW_EVENT,
    ROWS_Y,
    ROW_H,
    RW,
    RX,
    sec_card,
)
from breno_demo.typekit import T
from breno_demo.widgets import a
from breno_demo.fx import click_pulse, cursor, spotlight
from breno_demo.palette import LIGHT

DET_H = 132.0


def _np(n: float) -> np.ndarray:
    return np.array([0.0, n * px(1), 0.0])


def _detail(t, ax_) -> Group:
    """The expanded row: meta grid + before/after diff."""
    g = Group()
    y = GY + ROWS_Y + ROW_H
    bg = rounded_rect(RW, DET_H, 0, fill=a(t, "bg-surface-subtle"))
    place(bg, RX, y, ax="l", ay="t")
    bg.set_stroke(width=0)
    bdv = rounded_rect(RW, 1, 0.5, fill=a(t, "border-default"))
    place(bdv, RX, y - 0.5, ax="l", ay="t")
    g.add(bg, bdv)

    def kv(x, yy, k, val, mono=False):
        kt = T(k, 11, weight="MEDIUM", color=a(t, "text-muted"))
        place(kt, x, yy, ax="l", ay="t")
        vt = T(val, 11, color=a(t, "text-primary"), mono=mono)
        place(vt, x + kt.width / px(1) + 8, yy, ax="l", ay="t")
        g.add(kt, vt)

    col2 = RX + RW / 2
    y0 = y + 12
    kv(RX + 16, y0, "Action", "PATCH /api/v1/documents/4d1e…", mono=True)
    kv(col2, y0, "Outcome", "success")
    kv(RX + 16, y0 + 17, "Resource", "document · 4d1e…")
    kv(col2, y0 + 17, "Actor", "You")
    kv(RX + 16, y0 + 34, "IP address", "203.0.113.10")

    dy = y0 + 51
    for i, (lbl, val) in enumerate((("Before", 'visibility: "workspace"'),
                                    ("After", 'visibility: "private"'))):
        bx = RX + 16 + i * 206
        box = rounded_rect(194, 52, 8, fill=a(t, "bg-surface"), stroke=a(t, "border-default"))
        place(box, bx, dy, ax="l", ay="t")
        lt = T(lbl, 10.5, weight="MEDIUM", color=a(t, "text-muted"))
        place(lt, bx + 10, dy + 8, ax="l", ay="t")
        pre = T(val, 10.5, color=a(t, "text-primary"), mono=True)
        place(pre, bx + 10, dy + 26, ax="l", ay="t")
        g.add(box, lt, pre)
    ax_["det_rect"] = (RX, y, RW, DET_H)
    return g


class Act9(BaseScene):
    def construct(self):
        t = LIGHT
        self.TTS = "act9"
        self.camera.background_color = t.rgb("bg-canvas")

        card_g, ax = sec_card(t)
        card_g.shift(_np(-16.0))
        self.add(card_g)
        self.beat(0.25)
        self.anim(lambda run_time: card_g.animate.shift(_np(16.0)), 0.8)

        cur = cursor()
        cur.move_to(v(1740, 1120))
        self.play(FadeIn(cur), run_time=0.3)

        # -- cue 0: a permission change becomes a permanent audit row -------------
        self.say(0, hold_after=0.0)

        seg_y = ax["seg_y"]
        ws_on = ax["ws_on"]
        pr_off = ax["pr_off"]
        prw = (305.0 - 32 - 6) / 2
        pr_cx = 580.0 + 16 + prw + 6 + prw / 2
        self.play(cur.animate.move_to(v(pr_cx, seg_y + 15)), run_time=0.7)
        p = click_pulse(pr_cx, seg_y + 15, t, r=14)
        self.play(FadeIn(p), run_time=0.14)
        self.play(FadeOut(p), run_time=0.2)
        ws_off = ax["ws_off"]
        pr_on = ax["pr_on"]
        self.play(
            *[m.animate.set_opacity(0.0) for m in ws_on],
            LaggedStart(*[m.animate.set_opacity(1.0) for m in ws_off], lag_ratio=0.3),
            LaggedStart(*[m.animate.set_opacity(1.0) for m in pr_on], lag_ratio=0.3),
            lag_ratio=0.0, run_time=0.35,
        )
        # help text swap
        hw, hp = ax["help_pair"]
        hp.set_opacity(0.0)
        hp.move_to(hw.get_center())
        self.play(hw.animate.set_opacity(0.0), hp.animate.set_opacity(1.0), run_time=0.3)
        # new audit row on top; the four rows shift down one slot
        row_g = ax["ev_row"](t, RX, GY + ROWS_Y, *NEW_EVENT)
        rows_g = ax["rows_g"]
        self.play(FadeIn(row_g), rows_g.animate.shift(_np(-ROW_H)), run_time=0.45)
        self.beat(0.4)

        # -- cue 1: the trail shows the whole change -------------------------------
        self.say(1, hold_after=0.0)

        ny = ax["rows_top"]
        self.play(cur.animate.move_to(v(RX + RW / 2, ny + ROW_H / 2)), run_time=0.6)
        p = click_pulse(RX + RW / 2, ny + ROW_H / 2, t, r=15)
        self.play(FadeIn(p), run_time=0.14)
        self.play(FadeOut(p), run_time=0.2)
        det = _detail(t, ax)
        sp = spotlight(t, *(RX, GY, RW, 380.0 + DET_H), pad=8)
        self.play(ax["bg_ext"].animate.set_opacity(1.0), FadeOut(ax["bg_main"]),
                  FadeIn(det),
                  rows_g.animate.shift(_np(-DET_H)),
                  run_time=0.55)
        self.play(FadeIn(sp), run_time=0.4)
        self.beat(0.7)
        self.play(FadeOut(sp), run_time=0.35)

        # -- cue 2: volume and receipts --------------------------------------------
        self.say(2, hold_after=0.35)
        r4 = v(RX + RW / 2, ny + ROW_H + DET_H + 3 * ROW_H / 2)
        self.play(cur.animate.move_to(r4), run_time=0.55)
        self.beat(0.3)
        ftx = ax["foot_rect"]
        self.play(cur.animate.move_to(v(ftx[0] + ftx[2] / 2, ftx[1] + ftx[3] / 2)), run_time=0.6)
        self.beat(0.6)

        self.play(FadeOut(Group(card_g, cur, det)), run_time=0.7)
        self.finish()
