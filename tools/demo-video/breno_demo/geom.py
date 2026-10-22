"""Virtual 1920x1080 CSS-pixel plane mapped onto the Manim frame.

Everything in this package positions widgets in virtual pixels, coordinates
like the web app's own (y down from the top-left of the viewport). The mapping
is exact: the full frame covers exactly 1920x1080 px.
"""
from __future__ import annotations

from pathlib import Path

import numpy as np
from manim import Mobject, VMobject, config

GW = 1920.0
GH = 1080.0

config.frame_width = 8.0
config.frame_height = 4.5
PX: float = 8.0 / GW  # manim units per CSS px

# --- manim 0.18.1 on numpy>=2 fix --------------------------------------------
# Camera.display_image_mobject builds its paste canvas with np.zeros((h, w)),
# which is float64 on numpy 2 and PIL rejects it ("Invalid mode for data
# type"). Patch with a proper RGBA build so textures (shadows/glows) render.
from PIL import Image as _PILImage  # noqa: E402


def _patched_display_image_mobject(self, image_mobject, pixel_array):  # noqa: ANN001
    import numpy as _np
    from manim.camera.camera import Camera as _Cam
    from scipy.spatial.distance import pdist as _pdist
    from manim.utils.space_ops import angle_of_vector as _angle_of_vector
    from manim.constants import TAU as _TAU

    corner_coords = self.points_to_pixel_coords(image_mobject, image_mobject.points)
    ul_coords, ur_coords, dl_coords, _ = corner_coords
    right_vect = ur_coords - ul_coords
    down_vect = dl_coords - ul_coords
    center_coords = ul_coords + (right_vect + down_vect) / 2

    sub_image = _PILImage.fromarray(image_mobject.get_pixel_array(), mode="RGBA")
    pixel_width = max(int(_pdist([ul_coords, ur_coords]).item()), 1)
    pixel_height = max(int(_pdist([ul_coords, dl_coords]).item()), 1)
    sub_image = sub_image.resize(
        (pixel_width, pixel_height), resample=image_mobject.resampling_algorithm
    )
    angle = _angle_of_vector(right_vect)
    adjusted_angle = -int(360 * angle / _TAU)
    if adjusted_angle != 0:
        sub_image = sub_image.rotate(
            adjusted_angle, resample=image_mobject.resampling_algorithm, expand=1
        )
    full_image = _PILImage.new("RGBA", (self.pixel_width, self.pixel_height), 0)
    new_ul_coords = center_coords - _np.array(sub_image.size) / 2
    new_ul_coords = new_ul_coords.astype(int)
    full_image.paste(
        sub_image,
        box=(
            new_ul_coords[0],
            new_ul_coords[1],
            new_ul_coords[0] + sub_image.size[0],
            new_ul_coords[1] + sub_image.size[1],
        ),
    )
    self.overlay_PIL_image(pixel_array, full_image)


from manim.camera.camera import Camera as _Camera  # noqa: E402

_Camera.display_image_mobject = _patched_display_image_mobject


def v(x: float, y: float) -> np.ndarray:
    """Virtual pixel coords (top-left origin, y down) -> manim point, z ignored."""
    return np.array([(x - GW / 2) * PX, (GH / 2 - y) * PX, 0.0])


def px(n: float) -> float:
    return n * PX


# Stroke bridge: cairo renders a manim stroke width W at thickness
# W * 0.01 * pixel_height / frame_height px. For the 16:9 1080p plane that is
# W * 1080/450 px, i.e. exactly 2.4 manim stroke units per CSS px —
# independently of render resolution (it scales with pixel height).
STROKE_UNIT = 2.4


def sw(css_px: float) -> float:
    """Manim stroke-width units for a stroke of `css_px` CSS px thickness."""
    return css_px / STROKE_UNIT


def intify(s: str) -> str:
    return "".join(ch if ch.isalnum() else "-" for ch in s)


# --- paths -------------------------------------------------------------------

HERE = Path(__file__).resolve().parents[1]
MEDIA = HERE / "media"
ASSETS = HERE / "assets"
SVG_CACHE = MEDIA / "svgcache"
IMG_CACHE = MEDIA / "imgcache"


def ensure_dirs() -> None:
    for d in (MEDIA, SVG_CACHE, ASSETS, IMG_CACHE):
        d.mkdir(parents=True, exist_ok=True)


# --- colour bridge -----------------------------------------------------------

def mrgb(t):
    """A hex string or (r,g,b[,a]) 0..1 tuple as a ManimColor."""
    from manim import ManimColor

    if isinstance(t, str):
        return ManimColor(t)
    if hasattr(t, "to_rgb"):
        return ManimColor(t)
    r, g, b, a = (t if len(t) == 4 else (*t, 1.0))
    return ManimColor((r, g, b, a))


# --- primitives --------------------------------------------------------------

_KAPPA = 0.552_284_749_8  # cubic-bezier constant for a quarter circle


def style(
    vm: VMobject,
    fill=None,
    fill_opacity: float = 1.0,
    stroke=None,
    stroke_width: float | None = None,
    stroke_dasharchive: float | None = None,
    stroke_opacity: float | None = None,
) -> VMobject:
    if fill is not None:
        vm.set_fill(mrgb(fill), opacity=fill_opacity)
    if stroke is not None:
        csw = sw(stroke_width if stroke_width is not None else 1)
        vm.set_stroke(mrgb(stroke), width=csw)
        if stroke_opacity is not None:
            vm.set_stroke(opacity=stroke_opacity)
        if stroke_dasharchive:
            from manim import DashedVMobject

            return DashedVMobject(vm, num_dashes=int(vm.width / px(stroke_dasharchive * 2.2)), dashed_ratio=0.6)
    else:
        vm.set_stroke(width=0)
    return vm


def rounded_rect(
    w: float,
    h: float,
    r: float = 0,
    *,
    fill=None,
    fill_opacity: float = 1.0,
    stroke=None,
    stroke_width: float | None = None,
    stroke_dash: float | None = None,
    stroke_opacity: float | None = None,
) -> VMobject:
    """Rounded rectangle at final size (radius baked in), centred on origin."""
    r = max(0.0, min(r, w / 2, h / 2))
    vm = VMobject()
    k = _KAPPA * r * PX
    hw, hh = w / 2 * PX, h / 2 * PX
    rr = r * PX
    # walk clockwise starting after the TL corner
    P = [
        (-hw + rr, -hh, 0),  # start on the top edge
        (hw - rr, -hh, 0),
        (hw - rr + k, -hh, 0),
        (hw, -hh + rr - k, 0),
        (hw, -hh + rr, 0),  # TR done
        (hw, hh - rr, 0),  # right edge
        (hw, hh - rr + k, 0),
        (hw - rr + k, hh, 0),
        (hw - rr, hh, 0),  # BR done
        (-hw + rr, hh, 0),  # bottom edge
        (-hw + rr - k, hh, 0),
        (-hw, hh - rr + k, 0),
        (-hw, hh - rr, 0),  # BL done
        (-hw, -hh + rr, 0),  # left edge
        (-hw, -hh + rr - k, 0),
        (-hw + rr - k, -hh, 0),
    ]
    vm.start_new_path(list(P[0]))
    vm.add_cubic_bezier_curve_to(list(P[1]), list(P[1]), list(P[1]))  # straight top edge
    vm.add_cubic_bezier_curve_to(list(P[2]), list(P[3]), list(P[4]))
    vm.add_cubic_bezier_curve_to(list(P[5]), list(P[5]), list(P[5]))  # right edge
    vm.add_cubic_bezier_curve_to(list(P[6]), list(P[7]), list(P[8]))
    vm.add_cubic_bezier_curve_to(list(P[9]), list(P[9]), list(P[9]))  # bottom edge
    vm.add_cubic_bezier_curve_to(list(P[10]), list(P[11]), list(P[12]))
    vm.add_cubic_bezier_curve_to(list(P[13]), list(P[13]), list(P[13]))  # left edge
    vm.add_cubic_bezier_curve_to(list(P[14]), list(P[15]), list(P[0]))   # last corner, close on P0
    vm.close_path()
    return style(vm, fill, fill_opacity, stroke, stroke_width, stroke_dash, stroke_opacity)


def rect(w, h, **kw) -> VMobject:
    return rounded_rect(w, h, 0, **kw)


def hline(x1, x2, y, *, stroke, width=1) -> VMobject:
    from manim import Line

    ln = Line(v(x1, y), v(x2, y), buff=0)
    return style(ln, stroke=stroke, stroke_width=width)


def vline(x, y1, y2, *, stroke, width=1) -> VMobject:
    from manim import Line

    ln = Line(v(x, y1), v(x, y2), buff=0)
    return style(ln, stroke=stroke, stroke_width=width)


def place(m: Mobject, x: float, y: float, *, ax: str = "l", ay: str = "t") -> Mobject:
    """Position a mobject by its bounding box at virtual coords."""
    if ax == "l":
        m.set_x(v(x, 0)[0] + m.width / 2)
    elif ax == "c":
        m.set_x(v(x, 0)[0])
    elif ax == "r":
        m.set_x(v(x, 0)[0] - m.width / 2)
    if ay == "t":
        m.set_y(v(0, y)[1] - m.height / 2)
    elif ay == "c":
        m.set_y(v(0, y)[1])
    elif ay == "b":
        m.set_y(v(0, y)[1] + m.height / 2)
    return m


def anchor(m: Mobject, x: float, y: float, *, ax: str = "l", ay: str = "t") -> np.ndarray:
    """Virtual coordinate of a placed mobject's anchor (ignores current pos)."""
    pos = {"l": x, "c": x, "r": x}, {"t": y, "c": y, "b": y}
    return v(pos[0][ax], pos[1][ay])
