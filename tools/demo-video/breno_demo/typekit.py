"""Text rendering in CSS pixels with the app's fonts.

Fonts: Inter (body/UI) and Inter Tight (wordmark + display). Pango resolves
them (probe verified: INTER_RESOLVED=True, INTERTIGHT_RESOLVED=True).
"""
from __future__ import annotations

import numpy as np
from manim import Text

from breno_demo.geom import PX, mrgb

SANS = "Inter"
TIGHT = "Inter Tight"
MONO = "Cascadia Mono"

# Calibration: manim units of rendered glyph height per point of font_size,
# measured once for a descender-bearing string. Keeps every Text linearly
# proportional to its CSS px size.
UNITS_PER_PT = Text("Hxg", font=SANS, font_size=1000).height / 1000.0

# For CSS font-size n px, the ascender+descender box of a typical latin string
# is ~1.15em tall in Pango terms (Inter: asc 0.969 / desc 0.241 plus the extra
# room Pango reserves). Calibrated against Inter's metrics; nudge only if a
# recorded frame visibly disagrees with a browser screenshot.
_EM = 1.15


def font_size_pt(size_px: float) -> float:
    """Pango point size that renders like `size_px` CSS px on the 1080p plane."""
    return size_px * PX / (UNITS_PER_PT * _EM)


def T(
    s: str,
    size: float = 13,
    *,
    font: str = SANS,
    weight: str = "NORMAL",
    color=None,
    alpha: float | None = None,
    tracking: float = 0.0,
    line_spacing: float | None = None,
    mono: bool = False,
) -> Text:
    """Text sized in CSS px; `weight` is a Pango name (LIGHT, NORMAL, MEDIUM, SEMIBOLD, BOLD).

    `mono=True` switches to the app's mono face (Geist Mono in the product;
    rendered here with Cascadia Mono, the closest face shipped on Windows).
    """
    kwargs = {}
    if line_spacing is not None:
        kwargs["line_spacing"] = line_spacing
    if mono:
        font = MONO
    t = Text(s, font=font, weight=weight, font_size=font_size_pt(size), **kwargs)
    if color is not None:
        t.set_color(mrgb(color))
    if alpha is not None:
        t.set_opacity(alpha)
    if tracking:
        apply_tracking(t, tracking * size)
    return t


def tracking_shift(t: Text, size_px: float, em: float) -> Text:
    glyphs = list(t.family_members_with_points())
    if len(glyphs) < 2:
        return t
    delta = em * size_px * PX
    for i, g in enumerate(glyphs):
        if i:
            g.shift(np.array([i * delta, 0.0, 0.0]))
    return t


def apply_tracking(t: Text, delta_px: float) -> Text:
    """delta_px in css px applied cumulatively per glyph."""
    glyphs = list(t.family_members_with_points())
    if len(glyphs) < 2:
        return t
    for i, g in enumerate(glyphs):
        if i:
            g.shift(np.array([i * delta_px * PX, 0.0, 0.0]))
    return t
