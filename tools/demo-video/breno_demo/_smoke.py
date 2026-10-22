"""Smoke test: render the shell + primitives at 480p and eyeball it.

Run:  python -m breno_demo._smoke  (from tools/demo-video)
"""
from __future__ import annotations

from manim import Scene

from breno_demo import widgets
from breno_demo.geom import GW, ensure_dirs, place, v
from breno_demo.images import aurora_canvas, hairline_grid, place_img
from breno_demo.palette import LIGHT
from breno_demo.typekit import T, apply_tracking
from breno_demo.widgets import (
    Sidebar,
    chip_item,
    ghost_button,
    ink_button,
    pill_at,
    search_box,
    titlebar,
    window_backdrop,
    window_shadow,
)


class Smoke(Scene):
    def construct(self):
        ensure_dirs()
        t = LIGHT
        self.camera.background_color = t.rgb("bg-canvas")

        self.add(window_shadow())
        self.add(window_backdrop(t))
        self.add(aurora_canvas(t)[0])
        self.add(place_img(hairline_grid(t), 0, 0, w=GW, h=440))
        self.add(titlebar(t, "app.breno.ng"))
        self.add(Sidebar(t, active="home").as_group())

        # primitives probe across the top of the main column
        p1, _ = pill_at(t, "Both light & dark", widgets.PAGE_X, 60, icon_name="sparkles", icon_size=11)
        self.add(p1)
        p2, _ = pill_at(t, "data-token tint", widgets.PAGE_X + 200, 60)
        self.add(p2)

        ing, _ = ink_button(t, "Capture knowledge", x=widgets.PAGE_X, y=100, icon_name="plus", icon_size=14)
        self.add(ing)
        gh, _ = ghost_button(t, "Set up a source", x=widgets.PAGE_X + 240, y=100, icon_name="settings")
        self.add(gh)

        c1, _ = chip_item(t, "All", count=1248, x=widgets.PAGE_X, y=150, active=True)
        c2, _ = chip_item(t, "Notes", count=312, x=widgets.PAGE_X + 130, y=150)
        self.add(c1, c2)

        self.add(search_box(t, placeholder="Search knowledge", x=widgets.PAGE_X, y=200))

        # icon sheet
        names = ["house", "library", "hash", "brain", "cable", "package-open", "search", "bell", "moon",
                 "pencil-line", "chevrons-up-down", "chevron-down", "zap", "panel-left", "plus", "settings",
                 "sparkles", "sticky-note", "file-text", "link", "mic", "x", "check", "upload"]
        for i, n in enumerate(names):
            ic = widgets.icon(n, 16, color=t.rgb("text-primary"))
            place(ic, widgets.PAGE_X + (i % 12) * 40, 260 + (i // 12) * 40, ax="c", ay="c")
            self.add(ic)

        # typekit probes
        big = T("Organizational Intelligence", 34, weight="SEMIBOLD", color=t.rgb("text-primary"), tracking=-0.02)
        apply_tracking(big, -0.02 * 34)
        place(big, widgets.PAGE_X, 360, ax="l", ay="t")
        self.add(big)
        small = T("1248 items · 98% readable · 1,035 sources", 13, color=t.rgb("text-secondary"))
        place(small, widgets.PAGE_X, 410, ax="l", ay="t")
        self.add(small)

        self.wait(0.1)
