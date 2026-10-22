"""Static probe of the Ingestion preview panes."""
from manim import Scene

from breno_demo.palette import LIGHT
from breno_demo.ingestion import ingest_scene
from breno_demo.geom import rounded_rect


class Ip(Scene):
    def construct(self):
        self.camera.background_color = LIGHT.rgb("bg-canvas")
        g, ing = ingest_scene(LIGHT, 430, 250)
        self.add(g)
        self.wait(0.05)


class AOnly(Scene):
    def construct(self):
        self.camera.background_color = LIGHT.rgb("bg-canvas")
        ing = Ingestion(LIGHT, 430.0, 250.0)
        rr = rounded_rect(360, 100, 10, fill=None, stroke=LIGHT.rgb("border-default"))
        self.add(rr, ing.group)
        self.wait(0.05)


from breno_demo.ingestion import Ingestion  # noqa: E402

