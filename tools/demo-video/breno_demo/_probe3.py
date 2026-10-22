"""Tooltip-only probe: growth hover components at 1080p for exact inspection."""
from __future__ import annotations

from manim import Scene

from breno_demo import charts, data
from breno_demo.geom import place, rounded_rect, v
from breno_demo.palette import LIGHT


class Tip(Scene):
    def construct(self):
        th = LIGHT
        self.camera.background_color = th.rgb("bg-canvas")
        totals = [p[2] for p in data.daily_points()]
        pts = charts._growth_px(526, 120, totals, *charts._growth_ymn(totals))
        # draw the chart zone + hover kit only
        z = rounded_rect(526, 120, 0, fill=th.rgb("bg-surface-subtle"), stroke=None)
        place(z, 600, 400, ax="l", ay="t")
        self.add(z)
        hov = charts.growth_hover(th, 600, 400, 526, 120, pts, 28)
        self.add(hov)
        self.wait(0.1)
