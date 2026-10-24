"""Demo effects: cursor, spotlight ring, toasts, typewriter caret.

Cursor = the lucide `mouse-pointer-2` arrow drawn as a solid white vector
triangle with a thin dark outline (crisp at any zoom). Spotlights dim the
whole frame and draw a rounded-rect hole around a target (dark glass ring).
"""
from __future__ import annotations

import numpy as np
from manim import Circle, Group, VGroup, always_redraw

from breno_demo.geom import place, px, rounded_rect, sw, v, mrgb
from breno_demo.typekit import T


def cursor(size: float = 22.0):
    """Arrow pointer: tip at the mobject's origin-ish (manim centre ≈ tip/2)."""
    from manim import Polygon

    s = px(size)
    pts = [
        [0, 0, 0],
        [0, -0.82 * s, 0],
        [0.24 * s, -0.66 * s, 0],
        [0.44 * s, -0.22 * s, 0],
    ]
    # mirror classic pointer silhouette
    pts = [
        [0, 0, 0],
        [0, -0.86 * s, 0],
        [0.22 * s, -0.68 * s, 0],
        [0.46 * s, -0.18 * s, 0],
        [0.16 * s, -0.14 * s, 0],
        [0.30 * s, 0.10 * s, 0],
        [0.04 * s, 0.20 * s, 0],
        [-0.10 * s, -0.16 * s, 0],
    ]
    ar = Polygon(*pts)
    ar.set_fill("#FFFFFF", 1.0)
    ar.set_stroke("#0A0A0C", width=sw(1.4))
    return ar


def move_cursor_to(cur, x, y):
    """Shift amount that places the cursor's tip (its centre) at (x, y) css."""
    return np.array([v(x, y)[0] - cur.get_center()[0], v(x, y)[1] - cur.get_center()[1], 0.0])


def spotlight(theme, x, y, w, h, pad: float = 10.0, alpha: float = 0.42):
    """Dim the frame except a rounded hole around the (x, y, w, h) css rect.

    The hole is cut by four semi-transparent bars so everything outside it
    reads dimmed; a soft outline marks the focus. Returns the whole Group;
    scenes fade it in/out.
    """
    hx, hy = x - pad, y - pad
    hw, hh = w + 2 * pad, h + 2 * pad
    dim = "#0A0A0C"
    g = Group()
    bars = [
        (0.0, 0.0, 1920.0, hy),                       # above
        (0.0, hy + hh, 1920.0, 1080 - hy - hh),       # below
        (0.0, hy, hx, hh),                            # left
        (hx + hw, hy, 1920 - hx - hw, hh),            # right
    ]
    for bx_, by_, bw_, bh_ in bars:
        if bw_ <= 0 or bh_ <= 0:
            continue
        r = rounded_rect(bw_, bh_, 0)
        r.set_fill(dim, alpha)
        r.set_stroke(width=0)
        r.move_to(v(bx_ + bw_ / 2, by_ + bh_ / 2))
        g.add(r)
    ring = rounded_rect(hw, hh, 16, fill=None, stroke=mrgb(theme.rgb("chart-2")), stroke_width=sw(1.5))
    ring.move_to(v(hx + hw / 2, hy + hh / 2))
    g.add(ring)
    g.hole = (hx, hy, hw, hh)
    return g


def click_pulse(x, y, theme, r: float = 18.0):
    """A small round flash used to sell a pointer click."""
    c = Circle(radius=px(r))
    c.set_fill(mrgb(theme.rgb("text-primary")), 0.12)
    c.set_stroke(width=0)
    c.move_to(v(x, y))
    return c


class Toast:
    """Bottom-right iOS-like toast: icon + title + note, slides in."""

    WIDTH = 340.0
    PAD = 14.0
    H = 58.0

    def __init__(self, theme, title: str, note: str, icon_name: str = "check"):
        x, y = 1920 - 32 - self.WIDTH, 1080 - 32 - self.H
        g = Group()
        bg = rounded_rect(self.WIDTH, self.H, 14, fill=theme.rgb("bg-surface-elevated"),
                          stroke=theme.rgb("border-default"))
        place(bg, x, y, ax="l", ay="t")
        g.add(bg)
        ic = Circle(radius=px(9)).move_to(v(x + self.PAD + 9, y + self.H / 2))
        ic.set_fill(mrgb(theme.rgb("success")), 1)
        ic.set_stroke(width=0)
        g.add(ic)
        from breno_demo.icons import icon
        mark = icon("check", 10, color=theme.rgb("text-inverted"))
        mark.move_to(ic.get_center())
        g.add(mark)
        t1 = T(title, 12.5, weight="MEDIUM", color=theme.rgb("text-primary"))
        place(t1, x + self.PAD + 28, y + self.PAD - 1, ax="l", ay="t")
        t2 = T(note, 11.5, color=theme.rgb("text-secondary"))
        place(t2, x + self.PAD + 28, y + self.PAD + 15, ax="l", ay="t")
        g.add(t1, t2)
        self.g = g
        self.x, self.y = x, y


def typed_in(text, total: float = 1.0):
    """Typewriter: per-character FadeIn via LaggedStart over the Text glyph
    submobjects (manim Text splits one submobject per character)."""
    from manim import FadeIn, LaggedStart

    glyphs = list(text)
    n = max(len(glyphs), 1)
    return LaggedStart(*[FadeIn(gl, run_time=total / n) for gl in glyphs], lag_ratio=1.0)


def typed_reveal(text, total: float = 1.0):
    """Reliable typewriter: each glyph starts at opacity 0 and animates to 1.

    (FadeIn-based typed_in keeps the end state of a family-hidden Text, so a
    text whose own opacity is 0 stays invisible.) The scene must `add` the
    text mobject itself before playing the returned animation.
    """
    from manim import LaggedStart

    glyphs = list(text)
    for gl in glyphs:
        gl.set_opacity(0.0)
    return LaggedStart(*[gl.animate.set_opacity(1.0) for gl in glyphs],
                       lag_ratio=1.0, run_time=total)


def type_into(target, text, cps: float = 28.0):
    """Overlap-safe shortcut used by scenes: returns typed_in(text)."""
    return typed_in(text, len(text) / cps)
