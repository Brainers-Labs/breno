"""Probe: calibrate manim stroke width units against CSS px."""
from __future__ import annotations

from manim import Line, Scene

from breno_demo.geom import px, v
from breno_demo.icons import icon


class StrokeProbe(Scene):
    def construct(self):
        # vertical lines with widths 0.5, 1, 2, 4, 8 in raw manim units
        for i, w in enumerate([0.25, 0.5, 1.0, 2.0, 4.0, 8.0]):
            ln = Line(v(100 + i * 60, 200), v(100 + i * 60, 500), buff=0)
            ln.set_stroke(width=w)
            self.add(ln)
        # an icon at width guessed via px scale and one via raw
        for j, wv in enumerate([1.75 * px(24), 1.75 * px(8), 4.0, 16.0]):
            ic = icon("zap", 48, color=(0, 0, 0, 1.0), stroke=1.75)
            ic.set_stroke(width=wv)
            ic.move_to(v(600 + j * 120, 350))
            self.add(ic)
        self.wait(0.1)
