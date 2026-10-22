"""Chart probe: the four figures inside their cards at nominal home geometry."""
from __future__ import annotations

from manim import Scene

from breno_demo import charts
from breno_demo.geom import place, rounded_rect, v
from breno_demo.palette import LIGHT

PB_X, PB_W = 670.0, 844.0
COL_GAP = 14.0
COL_W = (PB_W - 2 * COL_GAP) / 3.0       # 272
SPAN2_W = 2 * COL_W + COL_GAP            # 558
CH = 188.0                               # card height probe


def card(theme, x, y, w, title):
    from breno_demo.geom import vline
    from breno_demo.typekit import T, apply_tracking
    g = []
    rect = rounded_rect(w, CH, 14, fill=theme.rgb("bg-surface"), stroke=theme.rgb("border-default"))
    place(rect, x, y, ax="l", ay="t")
    g.append(rect)
    t = T(title, 13, weight="MEDIUM", color=theme.rgb("text-primary"))
    place(t, x + 16, y + 11, ax="l", ay="t")
    g.append(t)
    from breno_demo.geom import place as _p
    ln = vline(x + 0.5, y + 38, y + CH, stroke=theme.rgb("border-default"), width=1)
    ln2 = charts.__dict__ and None
    g += _hline(theme, x, y + 38, w)
    return g


def _hline(theme, x, y, w):
    from manim import Line
    from breno_demo.geom import mrgb
    ln = Line(v(x, y), v(x + w, y), buff=0)
    ln.set_stroke(mrgb(theme.rgb("border-default")), width=charts.sw(1))
    return ln


class Charts(Scene):
    def construct(self):
        th = LIGHT
        self.camera.background_color = th.rgb("bg-canvas")
        y1, y2 = 180.0, 180.0 + CH + 14.0
        # card 1: growth (span2)
        c1x = PB_X
        base = card(th, c1x, y1, SPAN2_W, "Knowledge over time")
        for m in base:
            self.add(m)
        gr = charts.growth(th, c1x + 16, y1 + 44, SPAN2_W - 32)
        self.add(gr["area"], gr["line"], gr["ticks"], gr["hover"] if gr["hover"] is None else gr["hover"])

        # card 2: ring
        c2x = c1x + SPAN2_W + COL_GAP
        for m in card(th, c2x, y1, COL_W, "Read successfully"):
            self.add(m)
        ring = charts.readable_ring(th, c2x + 16, y1 + 44 + 6)
        self.add(ring["full"])

        # card 3: daily bars (span2)
        for m in card(th, c1x, y2, SPAN2_W, "Added per day"):
            self.add(m)
        bars = charts.daily_bars(th, c1x + 16, y2 + 44, SPAN2_W - 32)
        self.add(bars["full"])

        # card 4: origins
        for m in card(th, c2x, y2, COL_W, "Where it comes from"):
            self.add(m)
        orig = charts.origin_bars(th, c2x + 16, y2 + 44, COL_W - 32)
        self.add(orig["full"])

        self.wait(0.1)


# geometry constants stored on charts for reuse
charts.sw = charts.sw
