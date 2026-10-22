"""Lucide icons at exact stroke weight and CSS-px size.

Path data comes from the product's own lucide-react copy (extracted by
scripts/extract-icons.mjs into icons.json), so glyphs are identical to the UI.
SVGMobject renders each icon from a generated .svg in the cache dir.
"""
from __future__ import annotations

import hashlib
import json
import textwrap
from pathlib import Path

from manim import VMobject
from manim.mobject.svg.svg_mobject import SVGMobject

from breno_demo.geom import IMG_CACHE, SVG_CACHE, ensure_dirs, mrgb, px, sw

DATA_FILE = Path(__file__).with_name("icons.json")
_RAW: dict = json.loads(DATA_FILE.read_text())


def _to_path(tag: str, a: dict) -> str:
    """Reduce every lucide node kind to a path d string on the 24x24 grid."""
    if tag == "path":
        return a["d"]
    if tag == "line":
        return f"M {a['x1']} {a['y1']} L {a['x2']} {a['y2']}"
    if tag == "circle":
        cx, cy, r = a["cx"], a["cy"], a["r"]
        return f"M {float(cx) - float(r)} {cy} A {r} {r} 0 1 1 {float(cx) + float(r)} {cy} A {r} {r} 0 1 1 {float(cx) - float(r)} {cy}"
    if tag == "rect":
        x, y, w, h = a["x"], a["y"], a["width"], a["height"]
        rx = a.get("rx", 0)
        return f"M {float(x) + float(rx)} {y} L {float(x) + float(w) - float(rx)} {y} A {rx} {rx} 0 0 1 {float(x) + float(w)} {float(y) + float(rx)} L {float(x) + float(w)} {float(y) + float(h) - float(rx)} A {rx} {rx} 0 0 1 {float(x) + float(w) - float(rx)} {float(y) + float(h)} L {float(x) + float(rx)} {float(y) + float(h)} A {rx} {rx} 0 0 1 {float(x)} {float(y) + float(h) - float(rx)} L {float(x)} {float(y) + float(rx)} A {rx} {rx} 0 0 1 {float(x) + float(rx)} {float(y)} Z"
    raise ValueError(f"unhandled lucide tag {tag}: {a}")


def icon_svg(name: str, color_hex: str, stroke: float) -> Path:
    ensure_dirs()
    h = hashlib.sha1(f"{name}|{color_hex}|{stroke}".encode()).hexdigest()[:10]
    out = SVG_CACHE / f"i_{h}.svg"
    if out.exists():
        return out
    nodes = _RAW[name]
    paths = "".join(
        f'<path d="{_to_path(tag, attrs)}"/>' for tag, attrs in nodes
    )
    svg = (
        f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" '
        f'stroke="{color_hex}" stroke-width="{stroke:g}" stroke-linecap="round" '
        f'stroke-linejoin="round">{paths}</svg>'
    )
    out.write_text(svg)
    return out


def icon(name: str, size: int = 16, color=None, stroke: float = 1.75, opacity: float = 1.0) -> VMobject:
    """One lucide glyph, sized `size` CSS px, stroke `stroke` px."""
    if color is None:
        raise ValueError("icon() needs a colour")
    from breno_demo.palette import manim_hex

    m = SVGMobject(str(icon_svg(name, manim_hex(color), stroke)))
    # svg viewBox is 24; final physical width must be size px
    m.scale(px(size) / m.width)
    m.set_stroke(width=sw(stroke))
    m.set_stroke(mrgb(color))
    m.set_fill(opacity=0)
    m.set_stroke(opacity=opacity)
    return m


def icon_light(name: str, size: int, color, stroke: float = 1.75) -> VMobject:
    return icon(name, size, color, stroke)
