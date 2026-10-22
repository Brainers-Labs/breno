"""Home screen probe: full shell + page at normal geometry."""
from __future__ import annotations

from manim import Scene

from breno_demo.palette import LIGHT
from breno_demo.screens import home_shell


class Home(Scene):
    def construct(self):
        t = LIGHT
        self.camera.background_color = t.rgb("bg-canvas")
        shell, anchors = home_shell(t)
        self.add(shell)
        self.wait(0.1)
