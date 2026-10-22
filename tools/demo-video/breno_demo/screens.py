"""Screen builders. Each returns (group, anchors) where anchors maps scene
beats to the mobjects they animate. Coordinates come from the mockup's CSS.

home: the landing dashboard (Home title, ask bar, stat cards, four charts).
"""
from __future__ import annotations

from manim import Group

from breno_demo import charts, data
from breno_demo.geom import place, px, rounded_rect, sw, v, mrgb
from breno_demo.icons import icon
from breno_demo.images import aurora_canvas
from breno_demo.typekit import T, apply_tracking
from breno_demo.images import hairline_grid, place_img, soft_shadow

from breno_demo.widgets import (
    ASK_H,
    ASKBAR_Y,
    CHARTS_Y,
    COL_W,
    GAP14,
    HEADER_Y,
    H3_H,
    PBODY_X,
    PBODY_W,
    ROW1_H,
    ROW2_H,
    ROW2_Y,
    SPAN2_W,
    Sidebar,
    STATS_GAP,
    STATS_Y,
    STAT_H,
    STAT_W,
    a,
    titlebar,
    window_backdrop,
    window_shadow,
)

CARD_R = 14.0     # .dp-card radius
HEAD_H = 38.0     # .dp-card-head: 11 + 13*1.2 + 11 + 1 border
RING_BOX = charts.RING_BOX


def card_shadow(theme, w, h, x, y):
    """--dp-shadow-card approximated with one soft diffuse shadow."""
    s = soft_shadow(w, h, CARD_R, blur=4.0, alpha=0.045)
    s.move_to(v(x + w / 2, y + h / 2 + 2))
    return s


def chart_card(theme, x, y, w, h, title):
    """.dp-card: fill + head title + hairline; body handled by the caller."""
    from manim import Line

    g = Group()
    g.add(card_shadow(theme, w, h, x, y))
    body = rounded_rect(w, h, CARD_R, fill=a(theme, "bg-surface"), stroke=a(theme, "border-default"))
    place(body, x, y, ax="l", ay="t")
    g.add(body)
    t = T(title, 13, weight="MEDIUM", color=a(theme, "text-primary"))
    place(t, x + 16, y + 11, ax="l", ay="t")
    g.add(t)
    ln = Line(v(x, y + HEAD_H - 0.5), v(x + w, y + HEAD_H - 0.5), buff=0)
    ln.set_stroke(mrgb(a(theme, "border-default")), width=sw(1))
    g.add(ln)
    anchors = {"head_title": t, "card": body,
               "body_x": x + 16, "body_y": y + HEAD_H + 6, "body_w": w - 32}
    return g, anchors


def stat_card(theme, x, y, w, label, value, note):
    """.dp-stat: label / 22px value (mt2) / note, padding 11 16."""
    g = Group()
    g.add(card_shadow(theme, w, STAT_H, x, y))
    body = rounded_rect(w, STAT_H, CARD_R, fill=a(theme, "bg-surface"), stroke=a(theme, "border-default"))
    place(body, x, y, ax="l", ay="t")
    g.add(body)
    lab = T(label, 11.5, weight="MEDIUM", color=a(theme, "text-secondary"))
    lab_top = y + 11
    place(lab, x + 16, lab_top, ax="l", ay="t")
    val = T(value, 22, weight="MEDIUM", color=a(theme, "text-primary"), tracking=-0.02)
    apply_tracking(val, -0.02 * 22)
    val_top = lab_top + lab.height / px(1) + 2
    place(val, x + 16, val_top, ax="l", ay="t")
    note_t = T(note, 11.5, color=a(theme, "text-secondary"))
    place(note_t, x + 16, val_top + val.height / px(1) + 2, ax="l", ay="t")
    g.add(lab, val, note_t)
    anchors = {"value": val, "label": lab, "note": note_t, "card": body}
    return g, val, anchors


def ask_bar(theme):
    """.dp-ask: border box; muted placeholder + caret; round send (arrow-up)."""
    g = Group()
    x, y, w = PBODY_X, ASKBAR_Y, PBODY_W
    box = rounded_rect(w, ASK_H, 14, fill=a(theme, "bg-surface"), stroke=a(theme, "border-default"))
    place(box, x, y, ax="l", ay="t")
    g.add(box)
    ph = T("Ask your knowledge", 13, color=a(theme, "text-muted"))
    place(ph, x + 12, y + ASK_H / 2, ay="c")   # box pad 6 + text pad 6
    caret = rounded_rect(1.5, 14, 0, fill=a(theme, "text-primary"))
    place(caret, x + 12 + ph.width / px(1) + 1.0, y + ASK_H / 2 + 1.0, ay="c")
    send = rounded_rect(32, 32, 16, fill=a(theme, "action-primary"))
    place(send, x + w - 6 - 32, y + 6, ax="l", ay="t")
    ar = icon("arrow-up", 16, color=a(theme, "action-primary-text"), stroke=2.0)
    ar.move_to(send.get_center())
    g.add(ph, caret, send, ar)
    anchors = {"placeholder": ph, "caret": caret, "send": send, "arrow": ar,
               "caret_home_x": x + 12 + ph.width / px(1) + 1.0}
    return g, anchors


def home(theme):
    """Home screen page content (identical layout to the landing mockup)."""
    g = Group()
    anchors = {}
    # header
    title = T("Home", 22, weight="MEDIUM", color=a(theme, "text-primary"), tracking=-0.02)
    apply_tracking(title, -0.02 * 22)
    place(title, PBODY_X, HEADER_Y, ax="l", ay="t")
    g.add(title)
    exl = T("Export everything", 12, weight="MEDIUM", color=a(theme, "text-primary"))
    icd = icon("download", 14, color=a(theme, "text-primary"))
    bw = 28 + icd.width / px(1) + 8 + exl.width / px(1)
    btn = rounded_rect(bw, 32, 16, fill=a(theme, "bg-surface"), stroke=a(theme, "border-default"))
    bx = PBODY_X + PBODY_W
    place(btn, bx, HEADER_Y + (H3_H - 32) / 2, ax="r", ay="t")
    icx = bx - bw + 14
    icd.move_to(v(icx + icd.width / px(1) / 2, HEADER_Y + H3_H / 2))
    exl.move_to(v(icx + icd.width / px(1) + 8 + exl.width / px(1) / 2, HEADER_Y + H3_H / 2))
    g.add(btn, icd, exl)
    anchors["export_btn"] = (btn, icd, exl)

    ask, ask_anchors = ask_bar(theme)
    g.add(ask)
    anchors["ask"] = ask_anchors

    notes1 = f"{data.ADDED_THIS_WEEK} added this week · {data.PROCESSING} processing"
    stats = [
        ("Items kept", f"{data.TOTAL_ITEMS:,}", notes1),
        ("Sources", f"{data.SOURCES_TOTAL}", f"Last synced {data.SOURCES_LAST_SYNC}"),
        ("Last export", data.LAST_EXPORT[0], f"{data.LAST_EXPORT[1]:,} items"),
    ]
    stat_vals = []
    for i, (lab, val, note) in enumerate(stats):
        sx = PBODY_X + i * (STAT_W + STATS_GAP)
        sg, val_t, sa = stat_card(theme, sx, STATS_Y, STAT_W, lab, val, note)
        g.add(sg)
        stat_vals.append((val_t, sa))
    anchors["stats"] = stat_vals

    # charts row 1: growth (span2) + ring
    row1_y = CHARTS_Y
    card1, card1a = chart_card(theme, PBODY_X, row1_y, SPAN2_W, ROW1_H, "Knowledge over time")
    g.add(card1)
    grw = charts.growth(theme, card1a["body_x"], card1a["body_y"], card1a["body_w"])
    card2, card2a = chart_card(theme, PBODY_X + SPAN2_W + GAP14, row1_y, COL_W, ROW1_H, "Read successfully")
    g.add(card2)
    ring = charts.readable_ring(theme, card2a["body_x"] + (COL_W - 32 - RING_BOX) / 2, card2a["body_y"] + 6)
    g.add(ring["full"])
    anchors["growth"] = grw
    anchors["ring"] = ring
    anchors["row1_cards"] = (card1a, card2a)
    for key in ("area", "line", "ticks"):
        g.add(grw[key])
    if grw["hover"] is not None:
        g.add(grw["hover"])

    # charts row 2: daily bars (span2) + origins
    card3, card3a = chart_card(theme, PBODY_X, ROW2_Y, SPAN2_W, ROW2_H, "Added per day")
    g.add(card3)
    bars = charts.daily_bars(theme, card3a["body_x"], card3a["body_y"], card3a["body_w"])
    g.add(bars["full"])
    card4, card4a = chart_card(theme, PBODY_X + SPAN2_W + GAP14, ROW2_Y, COL_W, ROW2_H, "Where it comes from")
    g.add(card4)
    orig = charts.origin_bars(theme, card4a["body_x"], card4a["body_y"], card4a["body_w"])
    g.add(orig["full"])
    anchors["bars"] = bars
    anchors["origins"] = orig
    anchors["row2_cards"] = (card3a, card4a)
    return g, anchors


def home_shell(theme):
    """Whole window: chrome + grid + sidebar + page (used by Act 1 & finale)."""
    g = Group()
    g.add(window_shadow())
    g.add(window_backdrop(theme))
    g.add(aurora_canvas(theme)[0])
    grid = hairline_grid(theme)
    place_img(grid, 264, 42, w=1656, h=440)
    g.add(grid)
    g.add(titlebar(theme, data.URLS["app"]))
    sb = Sidebar(theme, active="home")
    g.add(sb.as_group())
    page, page_anchors = home(theme)
    g.add(page)
    return g, {"sidebar": sb, "page": page_anchors, "shell": g}
