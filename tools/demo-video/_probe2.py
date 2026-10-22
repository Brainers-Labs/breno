# _probe2.py — smoke test: palette + geom + typekit + icons build together
import sys

sys.path.insert(0, "tools/demo-video")

from breno_demo.palette import DARK, LIGHT, current, T as LoginBlock  # noqa: F401
from breno_demo import palette, geom, typekit, icons

theme = LIGHT
t = theme.rgb("text-primary")

rr = geom.rounded_rect(420, 92, 48, fill=theme.rgb("bg-surface"), stroke=theme.rgb("border-default"), stroke_width=1)
txt = typekit.T("What did we decide about pricing?", size=13, color=t)
ic = icons.icon("search", 16, color=t)
print("rounded rect width (expect 420px):", round(rr.width / geom.PX, 2))
print("text height px:", round(txt.height / geom.PX, 2))
print("icon size px:", round(ic.width / geom.PX, 2))
print("icon nodes:", len(ic.family_members_with_points()))
# dark variant of icon
ic2 = icons.icon("brain", 16, color=DARK.rgb("text-secondary"))
print("dark icon ok, size:", round(ic2.width / geom.PX, 2))
# multi weight text
w = {name: round(typekit.T("Ax", size=13, weight=name).width / geom.PX, 3) for name in ("LIGHT", "NORMAL", "MEDIUM", "SEMIBOLD", "BOLD")}
print("weights:", w)
# tracking
t2 = typekit.T("Breno", size=21.6, font=typekit.TIGHT, weight="SEMIBOLD", color=t)
n0 = t2.width / geom.PX
typekit.apply_tracking(t2, -0.045 * 21.6)
print("wordmark width before/after tracking:", round(n0, 2), round(t2.width / geom.PX, 2))
