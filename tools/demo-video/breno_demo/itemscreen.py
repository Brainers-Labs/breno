"""Knowledge item detail page (/knowledge/[id]) for Act 3.

Recreation of the real page: breadcrumb + actions, doc header, underline
tabs, the Content card (markdown reader with one entity term), Access +
"Where it came from" panels, and a Connections list of related items.
`item_shell(theme)` returns (group, anchors) — same shape as home_shell.
"""
from __future__ import annotations

from manim import Group

from breno_demo import data
from breno_demo.geom import place, px, rect, rounded_rect, v
from breno_demo.icons import icon
from breno_demo.images import aurora_canvas, hairline_grid, place_img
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

TITLE = "Customer announcement: pricing update"
MAIN_W = 520.0
ASIDE_W = 300.0
ASIDE_X = PBODY_X + MAIN_W + 24    # 1214

DOC = {
    "kind": "Notion", "from": "Notion · Company wiki",
    "author": "dana.r", "added": "9 Oct 2026",
    "updated": "9 Oct 2026", "sync": "Kept in sync with the original",
}


def _card(t, x, y, w, h):
    c = rounded_rect(w, h, 14, fill=a(t, "bg-surface"), stroke=a(t, "border-default"))
    place(c, x, y, ax="l", ay="t")
    return c


def _btn(t, label, icname=None, danger=False):
    it = icon(icname, 12, color=a(t, "danger" if danger else "text-primary")) if icname else None
    txt = T(label, 12, weight="MEDIUM", color=a(t, "danger" if danger else "text-primary"))
    inner = (12 + 6 + txt.width / px(1)) if icname else txt.width / px(1)
    w = inner + 2 * 12
    b = rounded_rect(w, 30, 15, fill=a(t, "bg-surface"), stroke=a(t, "danger-border" if danger else "border-default"))
    return b, it, txt, w


def _row_dl(t, g, x, y, k, val, w, underline=False):
    dt = T(k, 12, color=a(t, "text-secondary"))
    place(dt, x, y, ax="l", ay="t")
    dd = T(val, 12, weight="MEDIUM" if underline else "NORMAL", color=a(t, "text-primary"))
    place(dd, x + 96, y, ax="l", ay="t")
    if underline:
        ln = rounded_rect((dd.width / px(1)) + 2, 1.0, 0.5, fill=a(t, "text-primary"))
        place(ln, x + 96, y + 16, ax="l", ay="t")
        ln.set_stroke(width=0)
        g.add(ln)
    g.add(dt, dd)


def item_page(t):
    g = Group()
    ax_ = {}

    # breadcrumb + actions ----------------------------------------------------
    crumb1 = T("Knowledge", 12, weight="MEDIUM", color=a(t, "text-primary"))
    place(crumb1, PBODY_X, 64, ax="l", ay="t")
    chev = icon("chevron-right", 12, color=a(t, "text-secondary"))
    place(chev, PBODY_X + 66 + 6, 64 + 9, ax="c", ay="c")
    crumb2 = T(TITLE, 12, color=a(t, "text-secondary"))
    crumb2.set_opacity(1.0)
    place(crumb2, PBODY_X + 66 + 18, 64, ax="l", ay="t")
    g.add(crumb1, chev, crumb2)

    bx = PBODY_X + PBODY_W
    by = 61
    # (three action buttons, right-aligned)
    xcursor = bx
    buttons = []
    for name, icname, danger in (("Move to trash", "trash-2", True), ("Copy link", "link", False), ("Share", "share-2", False)):
        b, it, txt, w = _btn(t, name, icname, danger)
        place(b, xcursor, by, ax="r", ay="t")
        cxx = xcursor - w / 2
        if it:
            inner = 12 + 6 + txt.width / px(1)
            txt.move_to(v(cxx - inner / 2 + 12 + 6 + txt.width / px(1) / 2, by + 15))
            it.move_to(v(cxx - inner / 2 + 6, by + 15))
        else:
            txt.move_to(v(cxx, by + 15))
        xcursor -= (w + 8)
        buttons.append((b, it, txt))
        g.add(b, txt)
        if it:
            g.add(it)
    ax_["actions"] = [b for b, _i, _tx in buttons]

    # header ------------------------------------------------------------------
    tile = rounded_rect(44, 44, 12, fill=a(t, "bg-surface-subtle"))
    place(tile, PBODY_X, 98, ax="l", ay="t")
    tle = T("N", 15, weight="SEMIBOLD", color=a(t, "text-primary"))
    tle.move_to(tile.get_center())
    g.add(tile, tle)
    h1 = T(TITLE, 24, weight="SEMIBOLD", color=a(t, "text-primary"), tracking=-0.02)
    apply_tracking(h1, -0.02 * 24)
    place(h1, PBODY_X, 98 + 10, ax="l", ay="t")
    meta = T(f"Notion · Added by {DOC['author']} · Added 9 Oct 2026, 2:41 PM · Updated {DOC['updated']}", 12,
             color=a(t, "text-secondary"))
    place(meta, PBODY_X, 98 + 10 + 29 + 8, ax="l", ay="t")
    g.add(h1, meta)
    ax_["title"] = (PBODY_X, 98, 320, 44)

    # tabs --------------------------------------------------------------------
    tabs_y = 186
    tabs = [("Content", True), ("Ask", False), ("Quiz", False), ("Connections", False), ("Graph", False)]
    tx = PBODY_X
    under = None
    tab_xs = {}
    for label, actives in tabs:
        tt = T(label, 13, weight="MEDIUM" if actives else "NORMAL",
               color=a(t, "text-primary" if actives else "text-secondary"))
        place(tt, tx, tabs_y, ax="l", ay="t")
        g.add(tt)
        tw = tt.width / px(1)
        if actives:
            under = rounded_rect(tw, 2, 1, fill=a(t, "text-primary"))
            place(under, tx, tabs_y + 19, ax="l", ay="t")
            under.set_stroke(width=0)
            g.add(under)
        tab_xs[label] = (tx, tw)
        tx += tw + 28
    ax_["tabs"] = tab_xs
    ax_["tab_underline"] = under

    # ---- content card (reader) ----------------------------------------------
    cy = 222
    ch = 310.0
    body = Group()          # the Content card and its children: one fade-unit
    body.add(_card(t, PBODY_X, cy, MAIN_W, ch))
    pad = 20.0
    bx2 = PBODY_X + pad
    bw = MAIN_W - 2 * pad
    yy = cy + 20

    p1a = T("From 9 October,", 14, color=a(t, "text-primary"))
    p1b = T("Pro", 14, weight="MEDIUM", color=a(t, "text-primary"))
    p1c = T("moves from $29 to $39 a month. Existing", 14, color=a(t, "text-primary"))
    place(p1a, bx2, yy, ax="l", ay="t")
    body.add(p1a)
    p1a_w = p1a.width / px(1)
    place(p1b, bx2 + p1a_w + 4, yy, ax="l", ay="t")
    ax_["term"] = (bx2 + p1a_w + 4, yy, p1b.width / px(1), 16)
    termk = rounded_rect(p1b.width / px(1) + 4, 1.4, 0.7, fill=a(t, "border-default"))
    place(termk, bx2 + p1a_w + 4 - 2, yy + 18, ax="l", ay="t")
    termk.set_stroke(width=0)
    body.add(p1b, termk)
    place(p1c, bx2 + p1a_w + 4 + p1b.width / px(1) + 6, yy, ax="l", ay="t")
    body.add(p1c)

    # wrap remainder of sentence line 2
    p2 = T("customers keep their rate for 90 days.", 14, color=a(t, "text-primary"))
    place(p2, bx2, yy + 21, ax="l", ay="t")
    body.add(p2)
    yy += 21 + 28

    for bullet in ("New prices are live in billing today.",
                   "Sales deck and FAQ are updated to match."):
        dot = rounded_rect(4.5, 4.5, 2.25, fill=a(t, "text-secondary"))
        place(dot, bx2 + 4, yy + 7.5, ax="c", ay="c")
        bt = T(bullet, 13.5, color=a(t, "text-primary"))
        place(bt, bx2 + 16, yy, ax="l", ay="t")
        body.add(dot, bt)
        yy += 21
    yy += 8

    qt_bar = rounded_rect(3, 22, 1.5, fill=a(t, "text-primary"))
    place(qt_bar, bx2, yy + 2, ax="l", ay="t")
    qt_bar.set_stroke(width=0)
    qt = T("“The old tier was costing more in support than it earned.”", 13.5,
           color=a(t, "text-secondary"))
    place(qt, bx2 + 14, yy, ax="l", ay="t")
    body.add(qt_bar, qt)
    yy += 22 + 16

    foot = T("Last edited 9 Oct 2026 · version 3", 12, color=a(t, "text-muted"))
    place(foot, bx2, yy, ax="l", ay="t")
    body.add(foot)
    g.add(body)

    ax_["content_rect"] = (PBODY_X, cy, MAIN_W, ch)
    ax_["content_group"] = body

    # ---- aside: Access -------------------------------------------------------
    acy = cy
    g.add(_card(t, ASIDE_X, acy, ASIDE_W, 196.0))
    at = T("Access", 13, weight="SEMIBOLD", color=a(t, "text-primary"))
    place(at, ASIDE_X + 16, acy + 16, ax="l", ay="t")
    g.add(at)
    ay = acy + 16 + 15 + 12
    lb = T("Visibility", 12, color=a(t, "text-muted"))
    place(lb, ASIDE_X + 16, ay, ax="l", ay="t")
    g.add(lb)
    # radio: Workspace active / Only me
    radio_y = ay + 14 + 6
    rbg = rounded_rect(160.0, 28.0, 14, fill=a(t, "bg-canvas"), stroke=a(t, "border-default"))
    place(rbg, ASIDE_X + 16, radio_y, ax="l", ay="t")
    ract = rounded_rect(86.0, 24.0, 12, fill=a(t, "text-primary"))
    place(ract, ASIDE_X + 18, radio_y + 2, ax="l", ay="t")
    r1 = T("Workspace", 12, weight="MEDIUM", color=a(t, "text-inverted"))
    place(r1, ASIDE_X + 18 + 43, radio_y + 14, ax="c", ay="c")
    r2 = T("Only me", 12, weight="MEDIUM", color=a(t, "text-primary"))
    place(r2, ASIDE_X + 16 + 104 + 25, radio_y + 14, ax="c", ay="c")
    g.add(rbg, ract, r1, r2)
    helpl = T("Anyone in the workspace who can", 11.5, color=a(t, "text-secondary"))
    helpl2 = T("read its space and sensitivity.", 11.5, color=a(t, "text-secondary"))
    place(helpl, ASIDE_X + 16, radio_y + 28 + 5, ax="l", ay="t")
    place(helpl2, ASIDE_X + 16, radio_y + 28 + 5 + 15, ax="l", ay="t")
    g.add(helpl, helpl2)

    sey = radio_y + 28 + 5 + 30 + 16 + 14 + 4
    lb2 = T("Sensitivity", 12, color=a(t, "text-muted"))
    place(lb2, ASIDE_X + 16, sey, ax="l", ay="t")
    sel = rounded_rect(ASIDE_W - 32, 32, 10, fill=a(t, "bg-surface"), stroke=a(t, "border-default"))
    place(sel, ASIDE_X + 16, sey + 18, ax="l", ay="t")
    selv = T("Internal", 12, color=a(t, "text-primary"))
    place(selv, ASIDE_X + 28, sey + 18 + 16, ay="c")
    schev = icon("chevron-down", 12, color=a(t, "text-secondary"))
    place(schev, ASIDE_X + ASIDE_W - 16 - 14, sey + 18 + 16, ax="c", ay="c")
    g.add(lb2, sel, selv, schev)
    ax_["access_rect"] = (ASIDE_X, acy, ASIDE_W, 196.0)

    # ---- aside: where it came from -------------------------------------------
    pcy = acy + 196.0 + 14.0
    prh = 142.0
    g.add(_card(t, ASIDE_X, pcy, ASIDE_W, prh))
    pt = T("Where it came from", 13, weight="SEMIBOLD", color=a(t, "text-primary"))
    place(pt, ASIDE_X + 16, pcy + 16, ax="l", ay="t")
    g.add(pt)
    ry = pcy + 16 + 15 + 12
    for k_, v_ in (("Source", DOC["kind"]), ("Original", None), ("Author", DOC["author"]),
                   ("Last updated", DOC["updated"])):
        if v_ is None:
            _row_dl(t, g, ASIDE_X + 16, ry, "Original", "Open in Notion", ASIDE_W, underline=True)
        else:
            _row_dl(t, g, ASIDE_X + 16, ry, k_, v_, ASIDE_W)
        ry += 18
    sync_t = T("Sync", 12, color=a(t, "text-secondary"))
    sync_v = T(DOC["sync"], 12, color=a(t, "text-primary"))
    place(sync_t, ASIDE_X + 16, ry, ax="l", ay="t")
    place(sync_v, ASIDE_X + 96, ry, ax="l", ay="t")
    g.add(sync_t, sync_v)
    ax_["prov_rect"] = (ASIDE_X, pcy, ASIDE_W, prh)

    # ---- aside: what Breno found ---------------------------------------------
    ecy = pcy + prh + 14.0
    g.add(_card(t, ASIDE_X, ecy, ASIDE_W, 118.0))
    et = T("What Breno found in it", 13, weight="SEMIBOLD", color=a(t, "text-primary"))
    place(et, ASIDE_X + 16, ecy + 16, ax="l", ay="t")
    g.add(et)
    ntl = T("Pricing update", 12, weight="MEDIUM", color=a(t, "text-primary"))
    nty = T("· topic", 11.5, color=a(t, "text-secondary"))
    place(ntl, ASIDE_X + 16, ecy + 16 + 15 + 10, ax="l", ay="t")
    place(nty, ASIDE_X + 16 + ntl.width / px(1) + 4, ecy + 16 + 15 + 10 + 0.5, ax="l", ay="t")
    nq = T("“Existing customers keep their rate for 90 days.”", 11.5, color=a(t, "text-secondary"))
    place(nq, ASIDE_X + 16, ecy + 16 + 15 + 10 + 15, ax="l", ay="t")
    g.add(ntl, nty, nq)
    ax_["entity_rect"] = (ASIDE_X, ecy, ASIDE_W, 118.0)

    return g, ax_


def item_shell(t):
    """Window chrome + sidebar (knowledge active) + the item page."""
    g = Group()
    g.add(window_shadow())
    g.add(window_backdrop(t))
    g.add(aurora_canvas(t)[0])
    grid = hairline_grid(t)
    place_img(grid, 264, 42, w=1656, h=440)
    g.add(grid)
    g.add(titlebar(t, data.URLS["app"]))
    sb = Sidebar(t, active="knowledge")
    g.add(sb.as_group())
    page, page_ax = item_page(t)
    g.add(page)
    return g, {"sidebar": sb, "page": page_ax, "shell": g}


# ---- connections view (clicked Connections tab) -------------------------------

RELATED = (
    ("Pro plan pricing: decision thread", "Slack · @maria.k · Oct 2", 0.94),
    ("FY26 margin model", "Google Drive · @finance · Sep 28", 0.88),
    ("SUP-1190: refund requests after the price change", "Jira · @support · Oct 11", 0.81),
)


def connections_card(t):
    g = Group()
    cy = 222
    ch = 260.0
    g.add(_card(t, PBODY_X, cy, MAIN_W, ch))
    head = T("Related in your knowledge", 15, weight="SEMIBOLD", color=a(t, "text-primary"))
    place(head, PBODY_X + 20, cy + 20, ax="l", ay="t")
    note = T("Ranked by how much they match this item", 12, color=a(t, "text-muted"))
    place(note, PBODY_X + 20, cy + 20 + 15 + 4, ax="l", ay="t")
    g.add(head, note)
    ry = cy + 20 + 15 + 4 + 15 + 12
    anchors = []
    for i, (name, sub, match) in enumerate(RELATED):
        if i:
            div = rect(MAIN_W - 40, 1.0, fill=a(t, "border-default"))
            div.set_opacity(0.6)
            place(div, PBODY_X + 20, ry - 6, ax="l", ay="t")
            div.set_stroke(width=0)
            g.add(div)
        name_t = T(name, 13, weight="MEDIUM", color=a(t, "text-primary"))
        place(name_t, PBODY_X + 20, ry, ax="l", ay="t")
        sub_t = T(sub, 11.5, color=a(t, "text-secondary"))
        place(sub_t, PBODY_X + 20, ry + 17, ax="l", ay="t")
        pill_bg = rounded_rect(64.0, 22.0, 11, fill=a(t, "bg-surface-subtle"),
                               stroke=a(t, "border-default"))
        place(pill_bg, PBODY_X + MAIN_W - 20 - 64, ry + 8, ax="l", ay="t")
        pill_t = T(f"{round(match * 100)}%", 11, weight="MEDIUM", color=a(t, "text-primary"))
        pill_t.move_to(pill_bg.get_center())
        g.add(name_t, sub_t, pill_bg, pill_t)
        anchors.append((PBODY_X + 20, ry, MAIN_W - 40, 40))
        ry += 52
    return g, anchors
