from manim import *

config.frame_width = 8
config.frame_height = 4.5

def sig(font):
    t = Text("Breno Panda 1932", font=font, font_size=100)
    return (round(t.width, 6), round(t.height, 6), len(t.family_members_with_points()))

for f in ["Inter", "ZZZbogus", "Segoe UI", "Inter Tight", "Inter Medium"]:
    print("FONT", f, sig(f))

# Selected a real font? Inter/InterTight points should differ from bogus+Segoe fallbacks.
i = sig("Inter"); b = sig("ZZZbogus"); s = sig("Segoe UI"); it = sig("Inter Tight")
print("INTER_RESOLVED:", i[0] != b[0] and i[0] != s[0])
print("INTERTIGHT_RESOLVED:", it[0] != b[0] and it[0] != s[0])

# Icon path API
try:
    from manim.mobject.svg.svg_path import SVGPathMobject
    print("SVGPathMobject ok:", SVGPathMobject)
except Exception as e:
    print("SVGPathMobject missing:", e)
try:
    from manim.mobject.text.text_mobject import PangoText
    print("PangoText ok")
except Exception as e:
    print("PangoText missing:", e)
# Weights available?
from manim.utils.color import FOUR_COLOR
w = Text("400", font="Inter", weight=NORMAL, font_size=48)
wb = Text("700", font="Inter", weight=BOLD, font_size=48)
wm = Text("500", font="Inter", weight=MEDIUM, font_size=48)
print("w normal/med/bold widths:", round(w.width, 4), round(wm.width, 4), round(wb.width, 4))
