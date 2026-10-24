"""Act 2 — capture: "Add link" dialog, then Sources -> Knowledge -> Ask.

Beats: modal rises over a dimmed canvas -> URL gets typed -> voiceover ->
"Detailed summary" chip clicked -> dialog fades, the ingestion preview
(.ip panes) rises -> cursor lights the chain from the Slack source to its
item to the evidence entry -> fade to canvas.
"""
from __future__ import annotations

import numpy as np
from manim import FadeIn, FadeOut, Group, rate_functions

from breno_demo.framework import BaseScene
from breno_demo.geom import GH, place, px, rounded_rect, v
from breno_demo.icons import icon
from breno_demo.ingestion import ingest_scene
from breno_demo.palette import LIGHT
from breno_demo.typekit import T
from breno_demo.fx import click_pulse, cursor, typed_reveal

CARD_W = 420.0
CARD_H = 404.0
CARD_PAD = 24.0
CARD_Y0 = 268.0
URL_DEFAULT = "https://company.wiki/pricing-update"
CHIPS = (("Concise summary", False), ("Detailed summary", True), ("Full text", False))


def _np(n: float) -> np.ndarray:
    return np.array([0.0, n * px(1), 0.0])


def add_link_modal(t):
    """The knowledge page's "Add link" dialog, recreated from page.tsx."""
    g = Group()
    x, y = (1920.0 - CARD_W) / 2.0, CARD_Y0

    card = rounded_rect(CARD_W, CARD_H, 18, fill=t.rgb("bg-surface-elevated"),
                        stroke=t.rgb("border-default"))
    place(card, x, y, ax="l", ay="t")
    g.add(card)

    title = T("Add link", 15, weight="MEDIUM", color=t.rgb("text-primary"))
    place(title, x + CARD_PAD, y + 24, ax="l", ay="t")
    close = icon("x", 14, color=t.rgb("text-secondary"))
    place(close, x + CARD_W - CARD_PAD - 14 / 2, y + 24 + 15 / 2, ax="c", ay="c")
    g.add(title, close)

    # URL field
    iy = y + 75.0
    lb1 = T("URL", 12, color=t.rgb("text-muted"))
    place(lb1, x + CARD_PAD, y + 55.0, ax="l", ay="t")
    inp = rounded_rect(CARD_W - 2 * CARD_PAD, 38.0, 10, fill=t.rgb("bg-canvas"),
                       stroke=t.rgb("border-default"))
    place(inp, x + CARD_PAD, iy, ax="l", ay="t")
    g.add(lb1, inp)

    # depth chips
    chips_y = iy + 38 + 16 + 14 + 6
    lb2 = T("How much to keep", 12, color=t.rgb("text-muted"))
    place(lb2, x + CARD_PAD, chips_y - 20.0, ax="l", ay="t")
    g.add(lb2)
    chips = []
    cx = x + CARD_PAD
    for label, active in CHIPS:
        color = t.rgb("text-inverted") if active else t.rgb("text-primary")
        ct = T(label, 12, weight="MEDIUM", color=color)
        cw = ct.width / px(1) + 20
        ch = (rounded_rect(cw, 26, 13, fill=t.rgb("action-primary")) if active
              else rounded_rect(cw, 26, 13, fill=None, stroke=t.rgb("border-default")))
        place(ch, cx, chips_y, ax="l", ay="t")
        ct.move_to(ch.get_center())
        g.add(ch, ct)
        chips.append((cx, chips_y, cw, 26))
        cx += cw + 8

    # visibility radio
    ry = chips_y + 26 + 16 + 14 + 6
    lb3 = T("Who can find it", 12, color=t.rgb("text-muted"))
    place(lb3, x + CARD_PAD, ry - 20.0, ax="l", ay="t")
    g.add(lb3)
    opt_x = x + CARD_PAD
    u_opt = rounded_rect(84.0, 28.0, 14, fill=t.rgb("text-primary"))
    place(u_opt, opt_x, ry, ax="l", ay="t")
    g.add(u_opt)
    u_lb = T("Workspace", 12, weight="MEDIUM", color=t.rgb("text-inverted"))
    lw1 = u_lb.width / px(1)
    block1 = 12 + 5 + lw1
    u_ic = icon("users", 12, color=t.rgb("text-inverted"))
    place(u_ic, opt_x + 42 - block1 / 2 + 6, ry + 14, ax="c", ay="c")
    place(u_lb, opt_x + 42 - block1 / 2 + 12 + 5 + lw1 / 2, ry + 14, ax="c", ay="c")
    o_ic = icon("lock", 12, color=t.rgb("text-primary"))
    place(o_ic, opt_x + 84 + 10 + 6, ry + 14, ax="c", ay="c")
    o_lb = T("Only me", 12, weight="MEDIUM", color=t.rgb("text-primary"))
    place(o_lb, opt_x + 84 + 10 + 12 + 5 + o_lb.width / px(1) / 2, ry + 14, ax="c", ay="c")
    g.add(u_ic, u_lb, o_ic, o_lb)

    hy = ry + 34 + 6
    help1 = T("Anyone in the workspace who can read its space and", 12, color=t.rgb("text-secondary"))
    place(help1, x + CARD_PAD, hy, ax="l", ay="t")
    help2 = T("sensitivity can find it.", 12, color=t.rgb("text-secondary"))
    place(help2, x + CARD_PAD, hy + 16.0, ax="l", ay="t")
    g.add(help1, help2)

    # footer
    fy = y + CARD_H - 20 - 36
    cancel = T("Cancel", 13, weight="MEDIUM", color=t.rgb("text-primary"))
    place(cancel, 875.0, fy + 18, ay="c")
    addbtn = rounded_rect(118.0, 36.0, 10, fill=t.rgb("action-primary"))
    place(addbtn, 968.0, fy, ax="l", ay="t")
    addlb = T("Add link", 13, weight="MEDIUM", color=t.rgb("text-inverted"))
    addlb.move_to(addbtn.get_center())
    g.add(cancel, addbtn, addlb)

    g.card_rect = (x, y, CARD_W, CARD_H)
    g.detailed_chip = chips[1]
    return g


class Act2(BaseScene):
    def construct(self):
        t = LIGHT
        self.TTS = "act2"
        self.camera.background_color = t.rgb("bg-canvas")

        cur = cursor()
        cur.move_to(v(1720, GH + 40))
        self.add(cur)

        dim = rounded_rect(1920, 1080, 0)
        dim.set_fill("#0A0A0C", 0.22)
        dim.set_stroke(width=0)
        dim.move_to(v(960, 540))
        modal = add_link_modal(t)
        modal.shift(_np(-10))
        self.play(FadeIn(dim), run_time=0.45)
        self.play(FadeIn(modal), modal.animate.shift(_np(10)), run_time=0.6)

        # URL gets typed
        mx, my, _mw, _mh = modal.card_rect
        ix, iy = mx + CARD_PAD, my + 75.0 + 19.0
        url = T(URL_DEFAULT, 13, color=t.rgb("text-primary"))
        url.move_to(v(ix + 12, iy))
        self.add(url)
        self.play(cur.animate.move_to(v(ix + 260, iy)), run_time=0.5)
        p = click_pulse(ix + 260, iy, t, r=14)
        self.play(FadeIn(p), run_time=0.12)
        self.play(FadeOut(p), run_time=0.14)
        self.play(typed_reveal(url, 1.15), rate_func=rate_functions.linear, run_time=1.15)

        self.say(0, hold_after=0.3)

        # click the "Detailed summary" chip
        cx, cyc, cw, chh = modal.detailed_chip
        self.play(cur.animate.move_to(v(cx + cw / 2, cyc + chh / 2)), run_time=0.5)
        p = click_pulse(cx + cw / 2, cyc + chh / 2, t, r=16)
        self.play(FadeIn(p), run_time=0.14)
        self.play(FadeOut(p), run_time=0.2)
        self.beat(0.35)

        # modal out, ingestion preview in
        self.play(
            FadeOut(Group(modal, dim), run_time=0.5),
            cur.animate.move_to(v(560, 420)), run_time=0.5,
        )
        panes, ing = ingest_scene(t, 428.0, 270.0)
        panes.shift(_np(-14))
        self.play(FadeIn(panes), panes.animate.shift(_np(14)), run_time=0.7)
        self.beat(0.3)

        # -- cue 1: filed automatically ----------------------------------------
        self.say(1, hold_after=0.25)

        # cursor visits the Slack source row: the chain lights up
        row = ing.src["slack"]["row"]
        self.play(cur.animate.move_to(v(*_center(row))), run_time=0.55)
        p = click_pulse(*_center(row), t, r=16)
        self.play(FadeIn(p), run_time=0.14)
        self.play(FadeOut(p), run_time=0.22)
        ing.focus_src("slack")
        self.beat(0.85)

        # then to the item row: chains-light its evidence entry
        irow = ing.item["a"]["row"]
        self.play(cur.animate.move_to(v(*_center(irow))), run_time=0.6)
        p = click_pulse(*_center(irow), t, r=16)
        self.play(FadeIn(p), run_time=0.14)
        self.play(FadeOut(p), run_time=0.22)
        ing.focus_item("a")
        self.beat(0.7)
        ing.clear_focus()

        # -- cue 2: nothing lost ------------------------------------------------
        self.say(2, hold_after=0.3)

        self.play(FadeOut(Group(panes, cur)), run_time=0.6)
        self.finish()


def _center(row):
    return row[0] + row[2] / 2, row[1] + row[3] / 2
