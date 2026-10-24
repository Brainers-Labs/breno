"""Memory → Graph tab (/memory?tab=graph) for Act 5.

From apps/web/app/(dashboard)/memory/page.tsx (GraphTab): page header with
"Remember" action, underline tabs with Graph active, the intro caption,
GraphToolbar (search / type select / confidence slider), the knowledge-map
canvas and the details panel a node click reveals.
`mem_shell(theme)` returns (group, anchors) like the other screens.
"""
from __future__ import annotations

from manim import Group

from breno_demo import data
from breno_demo.geom import place, px, rounded_rect, sw, v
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

# node: (key, label, kind, cx, cy) inside canvas coords
NODES = (
    ("pricing", "Pricing update", "topic", 420, 110),
    ("dana", "dana.r", "person", 200, 210),
    ("maria", "maria.k", "person", 630, 250),
    ("pro", "Pro plan", "product", 320, 320),
    ("adr", "ADR-048", "doc", 620, 120),
    ("bill", "BILL-212", "doc", 720, 330),
    ("outage", "March outage", "event", 120, 100),
    ("eu", "EU-2", "org", 520, 340),
)

EDGES = (
    ("pricing", "dana"), ("pricing", "maria"), ("pricing", "pro"),
    ("pricing", "adr"), ("pricing", "bill"), ("pro", "eu"),
    ("outage", "bill"), ("dana", "adr"), ("maria", "bill"),
)

KIND_COLOR = {"topic": "chart-3", "person": "chart-1", "product": "chart-2",
              "doc": "cat-5", "event": "cat-3", "org": "cat-4"}

CAPTION = "Everything your knowledge mentions, connected. Select a node to see the passages it came from."

CCARD_Y = 208.0
CCARD_H = 360.0
DET_Y = CCARD_Y + CCARD_H + 14.0
DET_H = 172.0


def mem_page(t):
    g = Group()
    ax_ = {}

    # header -------------------------------------------------------------------
    ttl = T("Memory", 22, weight="MEDIUM", color=a(t, "text-primary"), tracking=-0.02)
    apply_tracking(ttl, -0.02 * 22)
    place(ttl, PBODY_X, CHROME_H + 22, ax="l", ay="t")
    g.add(ttl)
    rem_ic = icon("plus", 14, color=a(t, "text-inverted"))
    rem_tx = T("Remember", 13, weight="MEDIUM", color=a(t, "text-inverted"))
    bw = 28 + rem_ic.width / px(1) + 8 + rem_tx.width / px(1)
    btn = rounded_rect(bw, 32, 16, fill=a(t, "action-primary"))
    place(btn, PBODY_X + PBODY_W, CHROME_H + 22 + (22 * 1.2 - 32) / 2, ax="r", ay="t")
    cxx = PBODY_X + PBODY_W - bw / 2
    rem_ic.move_to(v(cxx - (8 + rem_tx.width / px(1)) / 2, CHROME_H + 22 + 22 * 1.2 / 2))
    rem_tx.move_to(v(cxx + (rem_ic.width / px(1) + 8) / 2, CHROME_H + 22 + 22 * 1.2 / 2))
    g.add(btn, rem_ic, rem_tx)
    ax_["remember"] = (PBODY_X + PBODY_W - bw, CHROME_H + 20, bw, 32)

    # tabs (Graph active) --------------------------------------------------------
    tabs_y = CHROME_H + 22 + 22 * 1.2 + 16
    tx = PBODY_X
    for label, act_ in (("Memory", False), ("Timeline", False), ("Decisions", False),
                        ("Graph", True), ("Review", False)):
        tt = T(label, 13, weight="MEDIUM" if act_ else "NORMAL",
               color=a(t, "text-primary" if act_ else "text-secondary"))
        place(tt, tx, tabs_y, ax="l", ay="t")
        g.add(tt)
        tw = tt.width / px(1)
        if act_:
            under = rounded_rect(tw, 2, 1, fill=a(t, "text-primary"))
            place(under, tx, tabs_y + 19, ax="l", ay="t")
            under.set_stroke(width=0)
            g.add(under)
        ax_["tabs"] = ax_.get("tabs", {})
        ax_["tabs"][label] = (tx, tw)
        tx += tw + 30

    # caption ----------------------------------------------------------------
    cy = tabs_y + 19 + 18
    cap = T(CAPTION, 13, color=a(t, "text-secondary"))
    place(cap, PBODY_X, cy, ax="l", ay="t")
    g.add(cap)

    # toolbar -----------------------------------------------------------------
    ty = cy + 13 * 1.4 + 14
    # search pill
    sw_ = 420.0
    sfield = rounded_rect(sw_, 36, 18, fill=a(t, "bg-surface"), stroke=a(t, "border-default"))
    place(sfield, PBODY_X, ty, ax="l", ay="t")
    sic = icon("search", 14, color=a(t, "text-secondary"))
    place(sic, PBODY_X + 14, ty + 18, ax="c", ay="c")
    sph = T("Search people, projects, policies…", 12.5, color=a(t, "text-muted"))
    place(sph, PBODY_X + 28, ty + 18, ay="c")
    g.add(sfield, sic, sph)
    # type select
    selw = 176.0
    sel = rounded_rect(selw, 36, 10, fill=a(t, "bg-surface"), stroke=a(t, "border-default"))
    place(sel, PBODY_X + sw_ + 10, ty, ax="l", ay="t")
    selv = T("All types", 12.5, color=a(t, "text-primary"))
    place(selv, PBODY_X + sw_ + 24, ty + 18, ay="c")
    se_c = icon("chevron-down", 13, color=a(t, "text-secondary"))
    place(se_c, PBODY_X + sw_ + 10 + selw - 14, ty + 18, ax="c", ay="c")
    g.add(sel, selv, se_c)
    # confidence slider pill
    plw = 216.0
    plx = PBODY_X + PBODY_W - plw
    pill = rounded_rect(plw, 36, 10, fill=a(t, "bg-surface"), stroke=a(t, "border-default"))
    place(pill, plx, ty, ax="l", ay="t")
    plab = T("Confidence ≥ 70%", 12, color=a(t, "text-secondary"))
    place(plab, plx + 12, ty + 11, ax="l", ay="t")
    track = rounded_rect(88, 4, 2, fill=a(t, "border-hover"))
    place(track, plx + 12, ty + 26, ax="l", ay="t")
    track.set_stroke(width=0)
    knob = rounded_rect(4, 12, 2, fill=a(t, "action-primary"))
    kx = plx + 12 + 88 * 0.7
    knob.move_to(v(kx, ty + 28))
    knob.set_stroke(width=0)
    g.add(pill, plab, track, knob)
    ax_["toolbar"] = (PBODY_X, ty, PBODY_W, 36)

    # canvas card ---------------------------------------------------------------
    card = rounded_rect(PBODY_W, CCARD_H, 14, fill=a(t, "bg-surface-subtle"),
                        stroke=a(t, "border-default"))
    place(card, PBODY_X, CCARD_Y, ax="l", ay="t")
    g.add(card)

    canvas_ox, canvas_oy = PBODY_X, CCARD_Y
    nodes_idx = {nd[0]: nd for nd in NODES}
    edges_g = Group()
    from manim import Line

    from breno_demo.geom import mrgb
    for a_k, b_k in EDGES:
        n1, n2 = nodes_idx[a_k], nodes_idx[b_k]
        ln = Line(v(canvas_ox + n1[3], canvas_oy + n1[4]),
                  v(canvas_ox + n2[3], canvas_oy + n2[4]),
                  stroke_color=mrgb(a(t, "border-hover")), stroke_width=sw(1.2))
        edges_g.add(ln)
    g.add(edges_g)
    node_mobs = {}
    for key, label, kind, ncx, ncy in NODES:
        col = a(t, KIND_COLOR[kind])
        d = 26 if kind != "topic" else 34
        node = rounded_rect(d, d, d / 2, fill=col)
        place(node, canvas_ox + ncx - d / 2, canvas_oy + ncy - d / 2, ax="l", ay="t")
        node.set_stroke(width=0)
        lab = T(label, 10.5, weight="MEDIUM" if kind == "topic" else "NORMAL",
                color=a(t, "text-primary"))
        lab.move_to(v(canvas_ox + ncx, canvas_oy + ncy + d / 2 + 9))
        g.add(node, lab)
        node_mobs[key] = (node, lab, d, ncx, ncy)
    ax_["nodes"] = node_mobs
    ax_["edges"] = edges_g
    ax_["canvas_rect"] = (PBODY_X, CCARD_Y, PBODY_W, CCARD_H)
    ax_["canvas_off"] = (canvas_ox, canvas_oy)

    # details panel (hidden until a node is picked) ------------------------------
    det_bg = rounded_rect(PBODY_W, DET_H, 14, fill=a(t, "bg-surface"),
                          stroke=a(t, "border-default"))
    place(det_bg, PBODY_X, DET_Y, ax="l", ay="t")
    g.add(det_bg)
    name_t = T("Pricing update", 16, weight="SEMIBOLD", color=a(t, "text-primary"))
    place(name_t, PBODY_X + 20, DET_Y + 16, ax="l", ay="t")
    tchip = rounded_rect(46, 18, 9, fill=None, stroke=None)
    tchip.set_fill(mrgb(a(t, "chart-3")), 0.12)
    tchip.set_stroke(width=0)
    place(tchip, PBODY_X + 20 + name_t.width / px(1) + 10, DET_Y + 18, ax="l", ay="t")
    st = T("TOPIC", 9.5, weight="SEMIBOLD", color=a(t, "chart-3"), tracking=0.06)
    apply_tracking(st, 0.06 * 9.5)
    st.move_to(tchip.get_center())
    g.add(name_t, tchip, st)
    drow = T("Price change for the Pro plan, effective 9 October 2026.", 12.5,
             color=a(t, "text-secondary"))
    place(drow, PBODY_X + 20, DET_Y + 40, ax="l", ay="t")
    g.add(drow)
    conf_lb = T("Confidence", 11, color=a(t, "text-muted"))
    conf_v = T("92%", 16, weight="SEMIBOLD", color=a(t, "text-primary"))
    place(conf_lb, PBODY_X + 20, DET_Y + 66, ax="l", ay="t")
    place(conf_v, PBODY_X + 100, DET_Y + 63, ax="l", ay="t")
    bar_w = 180.0
    bar_bg = rounded_rect(bar_w, 6, 3, fill=a(t, "border-default"))
    place(bar_bg, PBODY_X + 20, DET_Y + 92, ax="l", ay="t")
    bar_bg.set_stroke(width=0)
    bar_fg = rounded_rect(bar_w * 0.92, 6, 3, fill=a(t, "chart-3"))
    place(bar_fg, PBODY_X + 20, DET_Y + 92, ax="l", ay="t")
    bar_fg.set_stroke(width=0)
    docs_lb = T("Documents", 11, color=a(t, "text-muted"))
    docs_v = T("4", 16, weight="SEMIBOLD", color=a(t, "text-primary"))
    place(docs_lb, PBODY_X + 240, DET_Y + 66, ax="l", ay="t")
    place(docs_v, PBODY_X + 240, DET_Y + 84, ax="l", ay="t")
    g.add(conf_lb, conf_v, bar_bg, bar_fg, docs_lb, docs_v)

    # evidence strip right side
    ev_x = PBODY_X + 420
    tabsx = ev_x
    for lb, act_ in (("Info", False), ("Evidence", True)):
        ett = T(lb, 12, weight="MEDIUM" if act_ else "NORMAL",
                color=a(t, "text-primary" if act_ else "text-secondary"))
        place(ett, tabsx, DET_Y + 16, ax="l", ay="t")
        if act_:
            evu = rounded_rect(ett.width / px(1), 2, 1, fill=a(t, "action-primary"))
            place(evu, tabsx, DET_Y + 17, ax="l", ay="t")
            evu.set_stroke(width=0)
            g.add(evu)
        tabsx += ett.width / px(1) + 24
        g.add(ett)
    qy = DET_Y + 16 + 15 + 10
    evs = (
        ("“From 9 October, Pro moves from $29 to $39 a month.”",
         "Customer announcement · 96%"),
        ("“Pro plan — $29 → $39, existing customers 90 days.”",
         "ADR-048 · 91%"),
    )
    for quote, meta in evs:
        qbar = rounded_rect(2, 24, 1, fill=a(t, "border-hover"))
        place(qbar, ev_x, qy, ax="l", ay="t")
        qbar.set_stroke(width=0)
        qt = T(quote, 12, color=a(t, "text-secondary"))
        place(qt, ev_x + 10, qy, ax="l", ay="t")
        mt = T(meta, 10.5, color=a(t, "text-muted"))
        place(mt, ev_x + 10, qy + 15, ax="l", ay="t")
        g.add(qbar, qt, mt)
        qy += 32
    ax_["det_rect"] = (PBODY_X, DET_Y, PBODY_W, DET_H)
    ax_["conf_bar_fg"] = bar_fg
    ax_["conf_val"] = conf_v

    return g, ax_


def mem_shell(t):
    g = Group()
    g.add(window_shadow())
    g.add(window_backdrop(t))
    g.add(aurora_canvas(t)[0])
    grid = hairline_grid(t)
    place_img(grid, 264, 42, w=1656, h=440)
    g.add(grid)
    g.add(titlebar(t, data.URLS["app"]))
    sb = Sidebar(t, active="memory")
    g.add(sb.as_group())
    page, page_ax = mem_page(t)
    g.add(page)
    return g, {"sidebar": sb, "page": page_ax, "shell": g}
