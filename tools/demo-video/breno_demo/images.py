"""PIL-generated textures: aurora glows, hairline grids, soft shadows,
gradient ramps used by the charts, and spotlight masks. All cached outputs.

Orientation note: manim's ImageMobject maps pixel row 0 to the top of the
frame, so PIL images are passed through unchanged.
"""
from __future__ import annotations

import hashlib
from pathlib import Path

import numpy as np
from PIL import Image, ImageDraw, ImageFilter
from manim import ImageMobject

from breno_demo.geom import GW, GH, IMG_CACHE, PX, ensure_dirs, px, v


def _cache_path(kind: str, data: bytes) -> Path:
    ensure_dirs()
    h = hashlib.sha1(data).hexdigest()[:12]
    return IMG_CACHE / f"{kind}_{h}.png"


def pil_to_manim(img: Image.Image) -> ImageMobject:
    arr = np.asarray(img.convert("RGBA"), dtype=np.uint8)
    return ImageMobject(arr)


def place_img(m: ImageMobject, left: float, top: float, *, w: float, h: float) -> ImageMobject:
    """Stretch texture to fit the CSS px box (left, top, w, h)."""
    m.scale_to_fit_width(px(w))
    m.stretch(px(h) / m.height, 1)
    m.move_to(v(left + w / 2, top + h / 2))
    return m


def raw_to_box(m: ImageMobject, left: float, top: float, *, w: float, h: float) -> ImageMobject:
    """For already-exact-resolution textures (no stretching): just position."""
    m.scale_to_fit_width(px(w))
    m.stretch(px(h) / m.height, 1)
    m.move_to(v(left + w / 2, top + h / 2))
    return m


# --- radial aurora glows -----------------------------------------------------


def _radial_arr(w: float, h: float, rgb, stop: float = 0.62) -> np.ndarray:
    """RGBA array (uint8) of an elliptical glow of exact size w x h css px."""
    s = 256  # texture resolution along the longest axis; glows are smooth
    sc = max(w, h) / s
    yy, xx = np.mgrid[0:int(h / sc) + 1, 0:int(w / sc) + 1]
    cx, cy = (w - 1) / 2 / sc, (h - 1) / 2 / sc
    r = np.sqrt(((xx - cx) * sc / (w / 2)) ** 2 + ((yy - cy) * sc / (h / 2)) ** 2)
    t = 1.0 - np.clip(r / stop, 0, 1)
    a = (t ** 1.6) * rgb[3] * 255
    arr = np.zeros((yy.shape[0], xx.shape[1], 4), np.uint8)
    arr[..., 0] = int(rgb[0] * 255)
    arr[..., 1] = int(rgb[1] * 255)
    arr[..., 2] = int(rgb[2] * 255)
    arr[..., 3] = a.astype(np.uint8)
    return arr


def radial_glow(w: float, h: float, rgb, stop: float = 0.62) -> ImageMobject:
    """An exact w x h css-px radial gradient fading out at `stop` of the radius,
    centred on its own origin."""
    return _glow_mobj(w, h, _radial_arr(w, h, rgb, stop))


def _glow_mobj(w: float, h: float, arr: np.ndarray) -> ImageMobject:
    m = pil_to_manim(Image.fromarray(arr))
    m.scale_to_fit_width(px(w))
    m.stretch(px(h) / m.height, 1)
    return m


def aurora_canvas(theme, hud_left: float = 0.0, hud_top: float = 0.0, hud_w: float = 1920.0, hud_h: float = 1080.0) -> list[ImageMobject]:
    """App backdrop: violet glow top-left edge, warm glow top-right edge,
    pre-masked to the window's rounded rect so it can never bleed outside."""
    half = 2  # render at half css resolution
    W, H = int(hud_w) // half, int(hud_h) // half
    arr = np.zeros((H, W, 4), np.uint8)

    def paint(rgb, cx, cy, rx, ry):
        yy, xx = np.mgrid[0:H, 0:W]
        X, Y = xx * half + hud_left, yy * half + hud_top
        r = np.sqrt(((X - cx) / rx) ** 2 + ((Y - cy) / ry) ** 2)
        t = 1.0 - np.clip(r / 0.62, 0, 1)
        na = (t ** 1.6) * rgb[3]
        sa = arr[..., 3] / 255.0
        out = na + sa * (1 - na)
        out_safe = np.maximum(out, 1e-6)
        for c in range(3):
            res = (rgb[c] * na + (arr[..., c] / 255.0) * sa * (1 - na)) / out_safe
            arr[..., c] = (res * 255).astype(np.uint8)
        arr[..., 3] = (out * 255).astype(np.uint8)

    violet = theme.rgb("aurora-violet")
    warm = theme.rgb("aurora-warm")
    paint(violet, hud_left, hud_top + hud_h * 0.10, 352, 240)
    paint(warm, hud_left + hud_w, hud_top + hud_h * 0.10, 384, 256)

    # rounded-rect window mask so nothing bleeds past the window rim
    mask = Image.new("L", (int(hud_w), int(hud_h)), 0)
    d = ImageDraw.Draw(mask)
    d.rounded_rectangle((0, 0, hud_w - 1, hud_h - 1), radius=16, fill=255)
    mask = mask.resize((W, H), Image.BILINEAR)
    arr[..., 3] = (arr[..., 3].astype(float) * (np.asarray(mask) / 255.0)).astype(np.uint8)

    m = pil_to_manim(Image.fromarray(arr))
    m.scale_to_fit_width(px(hud_w))
    m.move_to(v(hud_left + hud_w / 2, hud_top + hud_h / 2))
    return [m]


def hairline_grid(theme, w: float = 1920, h: float = 440, cell: int = 56) -> ImageMobject:
    """56px hairline grid, alpha = grid token, fading out toward the bottom."""
    ink = theme.rgb("text-primary")
    a = int(round(0.06 * 255))
    im = np.zeros((int(h), int(w), 4), np.uint8)
    ink255 = [int(round(c * 255)) for c in ink[:3]]
    im[..., 0:3] = ink255
    for gx in range(0, int(w) + 1, cell):
        im[:, gx, 3] = a
    for gy in range(0, int(h) + 1, cell):
        im[gy, :, 3] = a
    yy = np.linspace(0, 1, int(h))[:, None]
    mask = np.clip((1 - yy) / 0.8, 0, 1)
    im[..., 3] = (im[..., 3] * mask).astype(np.uint8)
    return pil_to_manim(Image.fromarray(im))


# --- soft shadows ------------------------------------------------------------


def soft_shadow(w: float, h: float, radius: float, blur: float, alpha: float, spread: float = 0,
                ramp=(1.0, 1.0)) -> ImageMobject:
    pad = int(blur * 2.5 + spread)
    W, H = int(w) + 2 * pad, int(h) + 2 * pad
    im = Image.new("L", (W, H), 0)
    d = ImageDraw.Draw(im)
    d.rounded_rectangle((spread, spread, spread + w, spread + h), radius=radius, fill=int(alpha * 255))
    im = im.filter(ImageFilter.GaussianBlur(blur))
    a = np.asarray(im).astype(float)
    if ramp != (1.0, 1.0):
        yy = np.linspace(0.0, 1.0, a.shape[0])[:, None]
        a *= (ramp[0] + (ramp[1] - ramp[0]) * yy)
    a = np.clip(a, 0, 255).astype(np.uint8)
    rgb = 9  # near-black ink
    arr = np.zeros((H, W, 4), np.uint8)
    arr[..., 0:3] = rgb
    arr[..., 3] = a
    return pil_to_manim(Image.fromarray(arr))


# --- gradient ramps for the charts -------------------------------------------


def _ramp_arr(stops, n: int = 256) -> np.ndarray:
    col = np.zeros((n, 4))
    seg = len(stops) - 1
    for i in range(n):
        p = (i / (n - 1)) * seg
        k = min(int(p), seg - 1)
        f = p - k
        for c in range(4):
            col[i, c] = stops[k][c] * (1 - f) + stops[k + 1][c] * f
    col[..., 3] = col[..., 3] * 255
    return np.repeat(col[:, None, :], 24, axis=1).astype(np.uint8)


def ramp_mobj(stops, w: float, h: float, horizontal: bool = False) -> ImageMobject:
    arr = _ramp_arr(stops)
    if horizontal:
        arr = np.swapaxes(arr, 0, 1)
    return place_img(pil_to_manim(Image.fromarray(arr)), 0, 0, w=w, h=h)


# --- spotlight mask ----------------------------------------------------------


def spotlight_mask(x: float, y: float, w: float, h: float, r: float, alpha: float = 0.45) -> ImageMobject:
    """Fullscreen dark mask with a rounded hole over (x,y,w,h)."""
    im = Image.new("L", (int(GW), int(GH)), int(alpha * 255))
    d = ImageDraw.Draw(im)
    d.rounded_rectangle((x, y, x + w, y + h), radius=r, fill=0)
    arr = np.zeros((int(GH), int(GW), 4), np.uint8)
    a = np.asarray(im)
    arr[..., 0:3] = 9
    arr[..., 3] = a
    return pil_to_manim(Image.fromarray(arr))


# --- brand logo --------------------------------------------------------------


def logo_mob(size: float = 30, dark: bool = False) -> ImageMobject:
    from breno_demo.geom import ASSETS

    src = ASSETS / "web-logo-icon.png"
    imgp = Image.open(src).convert("RGBA")
    if dark:
        # the mockup inverts the mark on dark (`filter: invert(1)`)
        imgp = Image.eval(imgp, lambda ch: 255 - ch)
    m = pil_to_manim(imgp)
    m.scale_to_fit_width(px(size))
    return m
