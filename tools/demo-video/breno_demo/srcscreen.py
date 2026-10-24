"""Sources → Connected tab (/integrations?tab=installed) for Act 6.

From apps/web/app/(dashboard)/integrations/page.tsx: header with the sources
search, Browse|Connected pill tabs, the logo banner, connection cards (logo,
name, Connected pill, connected-since line, View activity / Disconnect), the
per-connection sync row ("Syncs into knowledge…", last sync, Sync now) and
the "Knowledge sync sources" footer card.
`src_shell(theme)` returns (group, anchors).
"""
from __future__ import annotations

from manim import Group

from breno_demo import data
from breno_demo.geom import mrgb, place, px, rounded_rect, v
from breno_demo.images import aurora_canvas, hairline_grid, place_img
from breno_demo.icons import icon
from breno_demo.typekit import T, apply_tracking
from breno_demo.widgets import (
    CHROME_H,
    PBODY_W,
    PBODY_X,
    Sidebar,
    a,
    titlebar,
    window_backdrop,
    window_shadow,
)

BANNER = ("S", "D", "N", "C", "M", "L", "J", "Z")

CONNS = (
    ("Slack", "#c0", "Oct 2, 2026", "Full text", "2m ago", "128 items synced",
     "Breno workspace"),
    ("Google Drive", "#d0", "Sep 28, 2026", "Detailed summary", "1h ago", "54 items synced",
     "Company drive"),
    ("Notion", "#n0", "Sep 14, 2026", "Full text", "just now", "12 items synced",
     "Company wiki"),
)

CARD_X = PBODY_X
CARD_W = PBODY_W
CARD_H = 96.0
CARD_PITCH = CARD_H + 14.0
CARDS_Y = 178.0


def _pill_conn(t, cy):
    """Connected status pill: bg, icon, text, width (placed by the caller)."""
    icw, gap = 11.0, 5.0
    ic = icon("circle-check", 11, color=a(t, "success"))
    tx = T("Connected", 11, weight="SEMIBOLD", color=a(t, "success"))
    tw = tx.width / px(1)
    inner = icw + gap + tw
    w = inner + 2 * 10
    bg = rounded_rect(w, 20, 10, fill=mrgb(a(t, "success-soft")), stroke=None)
    bg.set_stroke(mrgb(a(t, "success-border")), width=1)
    return bg, ic, tx, w


def _pill_syncing(t, cy):
    """Syncing status pill: bg, icon, text, width (placed by the caller)."""
    icw, gap = 11.0, 5.0
    icbg = icon("loader-circle", 11, color=a(t, "text-secondary"))
    tx = T("Syncing", 11, weight="SEMIBOLD", color=a(t, "text-secondary"))
    tw = tx.width / px(1)
    inner = icw + gap + tw
    w = inner + 2 * 10
    bg = rounded_rect(w, 20, 10, fill=a(t, "bg-surface-subtle"), stroke=None)
    bg.set_stroke(mrgb(a(t, "border-default")), width=1)
    return bg, icbg, tx, w


def _gbtn(t, label, icname, right_x, cy):
    """Small ghost button: icon + label, plain (no border). Right-anchored."""
    ic = icon(icname, 12, color=a(t, "text-secondary"))
    tx = T(label, 12, weight="MEDIUM", color=a(t, "text-secondary"))
    w = 8 + ic.width / px(1) + 6 + tx.width / px(1) + 8
    left = right_x - w
    ic.move_to(v(left + 8 + ic.width / px(1) / 2, cy + 15))
    tx.move_to(v(left + 8 + ic.width / px(1) + 6 + tx.width / px(1) / 2, cy + 15))
    return ic, tx, w


def _sbtn(t, label, icname, right_x, cy):
    """Small secondary button with border. Right-anchored."""
    ic = icon(icname, 12, color=a(t, "text-primary")) if icname else None
    tx = T(label, 12, weight="MEDIUM", color=a(t, "text-primary"))
    inner = (ic.width / px(1) + 6 + tx.width / px(1)) if ic else tx.width / px(1)
    w = inner + 2 * 12
    b = rounded_rect(w, 30, 15, fill=a(t, "bg-surface"), stroke=a(t, "border-default"))
    place(b, right_x, cy, ax="r", ay="t")
    left = right_x - w
    if ic:
        ic.move_to(v(left + 12 + ic.width / px(1) / 2, cy + 15))
        tx.move_to(v(left + 12 + ic.width / px(1) + 6 + tx.width / px(1) / 2, cy + 15))
    else:
        tx.move_to(v(left + w / 2, cy + 15))
    return b, ic, tx, w


def src_page(t):
    g = Group()
    ax_ = {}

    # header -------------------------------------------------------------------
    ttl = T("Sources", 22, weight="MEDIUM", color=a(t, "text-primary"), tracking=-0.02)
    apply_tracking(ttl, -0.02 * 22)
    ttl_y = CHROME_H + 22
    place(ttl, PBODY_X, ttl_y, ax="l", ay="t")
    g.add(ttl)

    from breno_demo.widgets import HEADER_Y, H3_H

    srw = 300.0
    srh = 34.0
    sr = rounded_rect(srw, srh, 12, fill=a(t, "bg-surface"), stroke=a(t, "border-default"))
    place(sr, PBODY_X + PBODY_W, ttl_y + (H3_H - srh) / 2, ax="r", ay="t")
    sic = icon("search", 14, color=a(t, "text-secondary"))
    sic.move_to(v(PBODY_X + PBODY_W - srw + 16, ttl_y + H3_H / 2))
    sph = T("Search 1,000 sources…", 12.5, color=a(t, "text-muted"))
    place(sph, PBODY_X + PBODY_W - srw + 30, ttl_y + H3_H / 2, ax="l", ay="c")
    g.add(sr, sic, sph)

    # pill tabs ----------------------------------------------------------------
    tabs_y = ttl_y + H3_H + 18
    pills = []
    px_ = PBODY_X
    for label, act_ in (("Browse", False), ("Connected", True)):
        txt = T(label, 12.5, weight="MEDIUM" if act_ else "NORMAL",
                color=a(t, "action-primary-text" if act_ else "text-secondary"))
        pw = txt.width / px(1) + 2 * 12
        bg = rounded_rect(pw, 26, 13, fill=a(t, "action-primary") if act_ else None,
                          stroke=None if act_ else a(t, "border-default"))
        place(bg, px_, tabs_y, ax="l", ay="t")
        txt.move_to(v(px_ + pw / 2, tabs_y + 13))
        g.add(bg, txt)
        pills.append((px_, pw))
        px_ += pw + 8
    ax_["tabs"] = pills

    # logo banner ----------------------------------------------------------------
    by = tabs_y + 26 + 16
    tile = 30.0
    bxx = PBODY_X
    for init in BANNER:
        bt = rounded_rect(tile, tile, 8, fill=a(t, "bg-surface"), stroke=a(t, "border-default"))
        place(bt, bxx, by, ax="l", ay="t")
        initn = T(init, 12, weight="SEMIBOLD", color=a(t, "text-muted"))
        initn.move_to(bt.get_center())
        g.add(bt, initn)
        bxx = bxx + tile + 8
    ax_["banner_rect"] = (PBODY_X, by, 8 * tile + 7 * 8, tile)

    # connection cards ------------------------------------------------------------
    cy = CARDS_Y
    for i, (name, _k, since, policy, ago_s, count, space) in enumerate(CONNS):
        ax_[f"card{i}"] = _conn_card(t, g, cy, name, since, policy, ago_s, count, space,
                                     syncing=(name == "Notion"))
        cy += CARD_PITCH
    ax_["cards_top"] = CARDS_Y
    ax_["cards_bottom"] = CARDS_Y + 3 * CARD_PITCH - 14

    # footer card -----------------------------------------------------------------
    fy = cy + 4.0
    fh = 64.0
    bgc = rounded_rect(CARD_W, fh, 14, fill=a(t, "bg-surface"), stroke=a(t, "border-default"))
    place(bgc, CARD_X, fy, ax="l", ay="t")
    bub = rounded_rect(32, 32, 16, fill=a(t, "bg-surface-subtle"))
    place(bub, CARD_X + 16, fy + 16, ax="l", ay="t")
    bub.set_stroke(width=0)
    bic = icon("link", 15, color=a(t, "text-primary"))
    bic.move_to(bub.get_center())
    ft = T("Knowledge sync sources", 13, weight="SEMIBOLD", color=a(t, "text-primary"))
    place(ft, CARD_X + 60, fy + 14, ax="l", ay="t")
    fs = T("Native connectors that keep documents from Drive, Notion, Confluence and more in your knowledge.",
           12, color=a(t, "text-secondary"))
    place(fs, CARD_X + 60, fy + 32, ax="l", ay="t")
    fl = T("Manage sources ›", 12, weight="SEMIBOLD", color=a(t, "text-primary"))
    place(fl, CARD_X + CARD_W - 16, fy + 24, ax="r", ay="t")
    g.add(bgc, bub, bic, ft, fs, fl)

    ax_["page_rect"] = (PBODY_X, CARDS_Y, PBODY_W, cy + 4.0 + fh - CARDS_Y)
    return g, ax_


def _conn_card(t, g, cy, name, since, policy, ago_s, count, space, *, syncing=False):
    ax = {}
    card = rounded_rect(CARD_W, CARD_H, 14, fill=a(t, "bg-surface"), stroke=a(t, "border-default"))
    place(card, CARD_X, cy, ax="l", ay="t")
    g.add(card)
    # logo tile
    lt = rounded_rect(36, 36, 9, fill=a(t, "bg-surface-subtle"))
    place(lt, CARD_X + 16, cy + 16, ax="l", ay="t")
    lt.set_stroke(mrgb(a(t, "border-default")), width=1)
    initn = T(name[0], 14, weight="SEMIBOLD", color=a(t, "text-primary"))
    initn.move_to(lt.get_center())
    g.add(lt, initn)
    name_t = T(name, 14, weight="SEMIBOLD", color=a(t, "text-primary"))
    nx = CARD_X + 62
    place(name_t, nx, cy + 16, ax="l", ay="t")
    pill_right = nx + name_t.width / px(1) + 10
    pw = _pill_syncing(t, cy + 14) if syncing else _pill_conn(t, cy + 14)
    bg, ic, tx, pw_w = pw
    place(bg, pill_right + pw_w / 2, cy + 14, ax="c", ay="t")
    ic.move_to(v(pill_right + 10 + 5.5, cy + 24))
    tx.move_to(v(pill_right + 10 + 11 + 5 + tx.width / px(1) / 2, cy + 24))
    g.add(bg, ic, tx)
    ax["pill"] = (bg, ic, tx)
    ax["pill_xy"] = (pill_right, cy + 14)
    sub = T(f"Connected since {since}", 12, color=a(t, "text-secondary"))
    place(sub, nx, cy + 39, ax="l", ay="t")
    g.add(sub)
    # right buttons: View activity (ghost) + Disconnect (secondary)
    b, ic, tx, w = _sbtn(t, "Disconnect", "unplug", CARD_X + CARD_W - 16, cy + 12)
    g.add(b, tx)
    if ic:
        g.add(ic)
    gi, gt, gw = _gbtn(t, "View activity", "history", CARD_X + CARD_W - 16 - w - 8, cy + 13.5)
    g.add(gi, gt)
    # divider + sync row
    div = rounded_rect(CARD_W - 32, 1.0, 0.5, fill=a(t, "border-default"))
    place(div, CARD_X + 16, cy + 66, ax="l", ay="t")
    div.set_stroke(width=0)
    div.set_opacity(0.7)
    g.add(div)
    sy = cy + 66 + 12
    s1 = T(f"Syncs into knowledge: {policy}", 11, color=a(t, "text-secondary"))
    place(s1, CARD_X + 16, sy, ax="l", ay="t")
    dot = rounded_rect(5, 5, 2.5, fill=a(t, "success"))
    place(dot, CARD_X + 16 + s1.width / px(1) + 10, sy + 7.5, ax="c", ay="c")
    s2 = T(f"{ago_s} · {count}", 11, color=a(t, "text-secondary"))
    place(s2, CARD_X + 16 + s1.width / px(1) + 18, sy, ax="l", ay="t")
    g.add(s1, s2)
    ax["rect"] = (CARD_X, cy, CARD_W, CARD_H)
    ax["sub"] = sub
    ax["sub_y"] = (nx, sy)
    return ax


def src_shell(t):
    g = Group()
    g.add(window_shadow())
    g.add(window_backdrop(t))
    g.add(aurora_canvas(t)[0])
    grid = hairline_grid(t)
    place_img(grid, 264, 42, w=1656, h=440)
    g.add(grid)
    g.add(titlebar(t, data.URLS["app"]))
    sb = Sidebar(t, active="sources")
    g.add(sb.as_group())
    page, page_ax = src_page(t)
    g.add(page)
    return g, {"sidebar": sb, "page": page_ax, "shell": g}
