"""The four Home charts, rebuilt in Manim exactly as charts.tsx renders them.

Every geometry constant is copied from charts.tsx / dashboard-preview.css.
Colours resolve from tokens.css via palette.Theme (chart-1..3, track, muted...).

Components return anchors dicts with everything the scene animator needs:
- growth:      {'statics','area','line','hover','points',...}
- daily_bars : {'statics','pairs','full',...}   clip-grow pairs (flat -> full)
- origin_bars: {'statics','pairs','full',...}
- readable_ring:{'track','segs','big','cap',...}
"""
from __future__ import annotations

import numpy as np
from PIL import Image, ImageDraw
from manim import Group, VGroup

from breno_demo import data
from breno_demo.geom import place, px, rounded_rect, sw, v, mrgb
from breno_demo.images import pil_to_manim
from breno_demo.typekit import T, apply_tracking

CHART_H = 120.0            # charts.tsx CHART_H
BAR_GAP = 3.0              # .dp-bars gap
BAR_R = 4.0                # bar radius top
TICKS_H = 18.0             # .dp-ticks height
TICKS_TOP = 2.0
ORIGIN_LABEL_W = 84.0      # .dp-origin grid columns
ORIGIN_COUNT_W = 34.0
ORIGIN_GAP = 10.0
ORIGIN_ROW_GAP = 7.0
ORIGIN_TOP_PAD = 6.0       # .dp-origins padding-top
TRACK_H = 12.0             # .dp-origin-track height
RING_BOX = 124.0           # .dp-ring size
RING_R = 41.0
RING_STROKE = 9.0
TIP_PAD = (6.0, 10.0)      # .dp-tip padding 6px 10px
TIP_R = 12.0               # .dp-tip radius

MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"]


def lerp_stops(stops, p: float):
    """Stops [(pos, rgba), ...] interpolated at p in 0..1."""
    if p <= stops[0][0]:
        return stops[0][1]
    for (p0, c0), (p1, c1) in zip(stops, stops[1:]):
        if p <= p1:
            f = (p - p0) / (p1 - p0)
            return tuple(c0[k] + (c1[k] - c0[k]) * f for k in range(4))
    return stops[-1][1]


def _fmt_day(d) -> str:
    return f"{MONTHS[d.month - 1]} {d.day}"


def _fmt_num(n) -> str:
    return f"{n:,}"


# --- growth chart -------------------------------------------------------------


def _growth_ymn(totals):
    return min(totals) - 1, max(totals) + 1


def _growth_px(w, h, totals, min_v, max_v):
    """x, y css px of every polyline vertex (charts.tsx x()/y() formulas)."""
    n = len(totals)
    y_of = lambda val: (100 - ((val - min_v) / (max_v - min_v)) * 86 - 6) / 100.0 * h
    xs = [i / (n - 1) * w for i in range(n)]
    return [(xs[i], y_of(val)) for i, val in enumerate(totals)]


def _growth_area_img(theme, w, h, totals, min_v, max_v, sup=4) -> Image:
    """Gradient fill under the line: chart-3 @0.32 top -> chart-1 @0 bottom."""
    pts = [(x_ * sup, y_ * sup) for x_, y_ in _growth_px(w, h, totals, min_v, max_v)]
    poly = pts + [(w * sup, h * sup), (0, h * sup)]
    mask = Image.new("L", (int(w * sup), int(h * sup)), 0)
    ImageDraw.Draw(mask).polygon(poly, fill=255)
    mask = mask.resize((int(w * 2), int(h * 2)), Image.LANCZOS)
    a = np.asarray(mask, float) / 255.0
    c3, c1 = theme.rgb("chart-3"), theme.rgb("chart-1")
    yy = np.linspace(0, 1, a.shape[0])[:, None]
    arr = np.zeros((*a.shape, 4), np.uint8)
    for c in range(3):
        arr[..., c] = ((c3[c] * (1 - yy) + c1[c] * yy) * 255).astype(np.uint8)
    arr[..., 3] = (0.32 * (1 - yy) * a * 255).astype(np.uint8)
    return Image.fromarray(arr)


def _growth_stops(theme):
    return [(0.0, theme.rgb("chart-1")), (0.55, theme.rgb("chart-2")), (1.0, theme.rgb("chart-3"))]


def _polyline(theme, x, y, w, pts):
    """One Line per segment, stroke 2.5 css, gradient colour by segment centre."""
    from manim import Line

    stops = _growth_stops(theme)
    line = VGroup()
    for i in range(len(pts) - 1):
        (x0, y0), (x1, y1) = pts[i], pts[i + 1]
        ln = Line(v(x + x0, y + y0), v(x + x1, y + y1), buff=0)
        ln.set_stroke(mrgb(lerp_stops(stops, ((x0 + x1) / 2) / w)), width=sw(2.5))
        line.add(ln)
    return line


def growth(theme, x, y, w, *, hover_i: int | None = 28):
    """Items kept over 30 days: gradient area + polyline + ticks + hover kit."""
    totals = [pt[2] for pt in data.daily_points()]
    min_v, max_v = _growth_ymn(totals)
    pts = _growth_px(w, CHART_H, totals, min_v, max_v)

    area = pil_to_manim(_growth_area_img(theme, w, CHART_H, totals, min_v, max_v))
    area.scale_to_fit_width(px(w))
    area.stretch(px(CHART_H) / area.height, 1)
    area.move_to(v(x + w / 2, y + CHART_H / 2))

    line = _polyline(theme, x, y, w, pts)
    hover = growth_hover(theme, x, y, w, CHART_H, pts, hover_i) if hover_i is not None else None
    ticks = growth_ticks(theme, x, y + CHART_H + TICKS_TOP, w)
    return {
        "statics": VGroup(),                       # nothing static; both fade in
        "area": area, "line": line, "hover": hover, "ticks": ticks,
        "points": pts, "x": x, "y": y, "w": w, "h": CHART_H,
    }


def growth_ticks(theme, x, y, w):
    """Tick row: days 0/7/14/21/28 at x(i)%, first left-aligned (CSS rule)."""
    g = VGroup()
    dates = [d[0] for d in data.daily_points()]
    for j, i in enumerate([0, 7, 14, 21, 28]):
        t = T(_fmt_day(dates[i]), 11, color=theme.rgb("text-muted"))
        left = i / 29.0 * w
        if j == 0:
            place(t, x + left, y, ax="l", ay="t")
        else:
            place(t, x + left, y, ax="c", ay="t")
        g.add(t)
    return g


def growth_hover(theme, x, y, w, h, pts, hover_i: int):
    """Crosshair + dot + tooltip at the hovered day, as charts.tsx renders it."""
    from manim import DashedVMobject, Line

    group = VGroup()
    hx, hy = pts[hover_i]

    seg = Line(v(x + hx, y), v(x + hx, y + h), buff=0)
    seg.set_stroke(mrgb(theme.rgb("text-muted")), width=sw(1))
    cross = DashedVMobject(seg, num_dashes=16, dashed_ratio=0.5)
    cross.set_stroke(mrgb(theme.rgb("text-muted")), width=sw(1))
    group.add(cross)

    from manim import Circle
    halo = Circle(radius=px(8)).move_to(v(x + hx, y + hy))
    halo.set_stroke(width=0)
    halo.set_fill(mrgb(theme.rgb("chart-2")[:3] + (0.30,)), 1)
    dot = Circle(radius=px(5)).move_to(v(x + hx, y + hy))
    dot.set_stroke(width=0)
    dot.set_fill(mrgb(theme.rgb("chart-2")), 1)
    group.add(halo, dot)

    date, _added, total = data.daily_points()[hover_i]
    tipb = T(_fmt_day(date), 12, weight="MEDIUM", color=theme.rgb("text-primary"))
    tips = T(f"{_fmt_num(total)} items kept", 12, color=theme.rgb("text-secondary"))
    tw = max(tipb.width / px(1), tips.width / px(1)) + 2 * TIP_PAD[1]
    th = 2 * TIP_PAD[0] + (tipb.height + tips.height) / px(1) + 1.0
    # charts.tsx: left = clamp(centre, 12..88)% then translateX(-50%);
    #             top = clamp(y_px - 56, >= 0)
    left = (min(88.0, max(12.0, hx / w * 100)) / 100.0) * w
    top = max(0.0, hy - 56.0)
    tip_bg = rounded_rect(tw, th, TIP_R, fill=theme.rgb("bg-surface-elevated"), stroke=theme.rgb("border-default"))
    tip_bg.move_to(v(x + left, y + top + th / 2))
    tipb_l = x + left - tw / 2 + TIP_PAD[1]
    tipb_t = y + top + TIP_PAD[0]
    place(tipb, tipb_l, tipb_t, ax="l", ay="t")
    place(tips, tipb_l, tipb_t + tipb.height / px(1) + 1.0, ax="l", ay="t")
    group.add(tip_bg, tipb, tips)
    return group


def hover_tooltip(theme, b: str, span: str, *, center_x=0.0, top_css=0.0):
    """Standard .dp-tip (bg + texts); the group is placed by the scene via v()."""
    tipb = T(b, 12, weight="MEDIUM", color=theme.rgb("text-primary"))
    tips = T(span, 12, color=theme.rgb("text-secondary"))
    tw = max(tipb.width / px(1), tips.width / px(1)) + 2 * TIP_PAD[1]
    th = 2 * TIP_PAD[0] + (tipb.height + tips.height) / px(1) + 1.0
    bg = rounded_rect(tw, th, TIP_R, fill=theme.rgb("bg-surface-elevated"), stroke=theme.rgb("border-default"))
    bg.move_to(v(center_x, top_css + th / 2))
    place(tipb, center_x - tw / 2 + TIP_PAD[1], top_css + TIP_PAD[0], ax="l", ay="t")
    place(tips, center_x - tw / 2 + TIP_PAD[1], top_css + TIP_PAD[0] + tipb.height / px(1) + 1.0, ax="l", ay="t")
    g = VGroup(bg, tipb, tips)
    return g, {"bg": bg, "big": tipb, "span": tips, "w": tw, "h": th}


# --- daily bars ---------------------------------------------------------------


def _v_ramp(h: float, stops):
    """Vertical gradient texture used per bar, alpha 1, exact css height."""
    n = max(int(h * 2), 8)
    col = np.zeros((n, 4))
    for i in range(n):
        col[i] = lerp_stops(stops, i / (n - 1))
    col *= 255
    col[:, 3] = 255
    arr = np.repeat(col[:, None, :], 1, axis=1).astype(np.uint8)
    return pil_to_manim(Image.fromarray(arr))


def daily_bars(theme, x, y, w):
    """30 gradient bars (.dp-bar): R4 top corners, per-bar vertical gradient.

    Returns anchors with clip-grow pairs; zero days have no bar (as in the app).
    """
    stops = [(0.0, theme.rgb("chart-3")), (0.55, theme.rgb("chart-2")), (1.0, theme.rgb("chart-1"))]
    pts = data.daily_points()
    n = len(pts)
    slot = (w - (n - 1) * BAR_GAP) / n
    maxv = max(3, *[p[1] for p in pts])
    statics = Group()
    pairs = []
    full = Group()
    for i, p in enumerate(pts):
        if p[1] <= 0:
            continue
        hbar = p[1] / maxv * CHART_H
        slot_l = x + i * (slot + BAR_GAP)
        bar = _v_ramp(hbar, stops)
        bar.scale_to_fit_width(px(slot))
        bar.stretch(px(hbar) / bar.height, 1)
        bar.move_to(v(slot_l + slot / 2, y + CHART_H - hbar / 2))
        flat = bar.copy()
        flat.stretch_to_fit_height(px(0.001))
        flat.move_to(v(slot_l + slot / 2, y + CHART_H))
        pairs.append((flat, bar))
        full.add(bar)
    ticks = bars_ticks(theme, x, y + CHART_H + TICKS_TOP, w)
    statics.add(ticks)
    full.add(ticks)
    return {"statics": statics, "pairs": pairs, "full": full,
            "x": x, "y": y, "w": w, "slot": slot, "maxv": maxv}


def bars_ticks(theme, x, y, w):
    """Bar ticks sit at slot centres; day-0 tick stays left-aligned."""
    g = VGroup()
    dates = [d[0] for d in data.daily_points()]
    for j, i in enumerate([0, 7, 14, 21, 28]):
        t = T(_fmt_day(dates[i]), 11, color=theme.rgb("text-muted"))
        left = (i + 0.5) / 30.0 * w
        if j == 0:
            place(t, x + left, y, ax="l", ay="t")
        else:
            place(t, x + left, y, ax="c", ay="t")
        g.add(t)
    return g


def _h_ramp(w: float, stops):
    """Horizontal gradient texture exact-width w css px, alpha 1."""
    n = max(int(w * 2), 8)
    arr = np.zeros((1, n, 4), np.uint8)
    for i in range(n):
        r, g_, b_, a_ = lerp_stops(stops, i / (n - 1))
        arr[:, i] = (int(r * 255), int(g_ * 255), int(b_ * 255), int(a_ * 255))
    return pil_to_manim(Image.fromarray(arr))


# --- origins ------------------------------------------------------------------


def origin_bars(theme, x, y, w):
    """Where items come from: 84px label | 12px track fill | 34px count."""
    stops = _growth_stops(theme)
    track_w = w - ORIGIN_LABEL_W - ORIGIN_COUNT_W - 2 * ORIGIN_GAP
    maxv = max(count for _, count in data.ORIGINS)
    statics = VGroup()
    pairs = []
    for i, (label, count) in enumerate(data.ORIGINS):
        ry = y + ORIGIN_TOP_PAD + i * (TRACK_H + ORIGIN_ROW_GAP)
        lab = T(label, 12, color=theme.rgb("text-secondary"))
        place(lab, x, ry + TRACK_H / 2, ay="c")
        track_l = x + ORIGIN_LABEL_W + ORIGIN_GAP
        track = rounded_rect(track_w, TRACK_H, 4, fill=theme.mix("text-primary", 7), stroke=None)
        place(track, track_l, ry)
        cnt = T(_fmt_num(count), 12, color=theme.rgb("text-secondary"))
        place(cnt, x + w, ry + TRACK_H / 2, ax="r", ay="c")
        statics.add(lab, track, cnt)
        if count > 0:
            fw = count / maxv * track_w
            fill = _h_ramp(fw, stops)
            fill.scale_to_fit_width(px(fw))
            fill.stretch(px(TRACK_H) / fill.height, 1)
            fill.move_to(v(track_l + fw / 2, ry + TRACK_H / 2))
            flat = fill.copy()
            flat.scale_to_fit_width(px(0.001))
            flat.stretch(px(TRACK_H) / flat.height, 1)
            flat.move_to(v(track_l, ry + TRACK_H / 2))
            pairs.append((flat, fill))
    from manim import Group
    full = Group()
    for m in statics.submobjects + [b for _, b in pairs]:
        full.add(m)
    return {"statics": statics, "pairs": pairs, "full": full,
            "x": x, "y": y, "w": w, "track_w": track_w}


# --- readable ring ------------------------------------------------------------


def readable_ring(theme, x, y):
    """98% ring: full track + gradient arc from the top, centre 22px pct."""
    from manim import Arc, Circle

    cx = x + RING_BOX / 2
    cy = y + RING_BOX / 2
    track = Arc(radius=px(RING_R), angle=2 * np.pi, arc_center=v(cx, cy), start_angle=-np.pi / 2)
    track.set_stroke(mrgb(theme.mix("text-primary", 7)), width=sw(RING_STROKE))

    pct = round(data.READABLE / data.TOTAL_ITEMS * 100)
    frac = pct / 100
    stops = _growth_stops(theme)

    seg_n = 96
    seg_angle = frac * 2 * np.pi / seg_n
    segs = VGroup()
    for s in range(seg_n):
        a0 = -np.pi / 2 + s * seg_angle
        arc = Arc(radius=px(RING_R), angle=seg_angle + 0.012, start_angle=a0, arc_center=v(cx, cy))
        arc.set_stroke(width=sw(RING_STROKE))
        mid = a0 + seg_angle / 2
        mx, my = cx + RING_R * np.cos(mid), cy + RING_R * np.sin(mid)
        gp = (mx - (cx - RING_BOX / 2)) / RING_BOX
        gy = (my - (cy - RING_BOX / 2)) / RING_BOX
        t = min(1.0, max(0.0, (gp + (1 - gy)) / 2))
        arc.set_stroke(mrgb(lerp_stops(stops, t)))
        segs.add(arc)
    caps = VGroup()
    for ang in (-np.pi / 2, -np.pi / 2 + frac * 2 * np.pi):
        cap = Circle(radius=px(RING_STROKE / 2)).move_to(
            v(cx + RING_R * np.cos(ang), cy + RING_R * np.sin(ang)))
        mx = ((RING_R * np.cos(ang)) / RING_BOX + 0.5)
        gy = ((RING_R * np.sin(ang)) / RING_BOX + 0.5)
        t = min(1.0, max(0.0, (mx + (1 - gy)) / 2))
        cap.set_fill(mrgb(lerp_stops(stops, t)), 1)
        cap.set_stroke(width=0)
        caps.add(cap)

    big = T(f"{pct}%", 22, weight="MEDIUM", color=theme.rgb("text-primary"), tracking=-0.02)
    apply_tracking(big, -0.02 * 22)
    cap_t = T("read", 11.5, color=theme.rgb("text-secondary"))
    big.move_to(v(cx, cy - 7))
    cap_t.move_to(v(cx, cy + 10))

    note = ring_note(theme, cx, y + RING_BOX + 6)
    return {
        "track": track, "segs": segs, "caps": caps, "big": big, "cap": cap_t, "note": note,
        "frac": frac, "cx": cx, "cy": cy, "x": x, "y": y,
        "full": VGroup(track, segs, caps, big, cap_t, note),
        "counts_big": _fmt_num(data.READABLE), "counts_cap": f"of {_fmt_num(data.TOTAL_ITEMS)} read",
    }


def ring_note(theme, cx, y):
    tp = T(f"{data.PROCESSING} processing · {data.FAILED} failed", 11.5, color=theme.rgb("text-secondary"))
    place(tp, cx, y, ax="c", ay="t")
    return tp
