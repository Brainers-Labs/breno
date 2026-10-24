"""Connect AI page (/connect-ai) for Act 7.

From apps/web/app/(dashboard)/connect-ai/page.tsx: narrow page with the MCP
endpoint card, the "Set up your tool" card (client pill tabs, steps, remote
URL code block), authorized-apps grants and access-token rows.
`ca_shell(theme)` returns (group, anchors).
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

CARD_W = 576.0
CARD_X = 642.0 + (900.0 - CARD_W) / 2          # narrow container inside the page
MCP_Y = 104.0
MCP_H = 90.0
SETUP_Y = MCP_Y + MCP_H + 16.0                  # 210
SETUP_H = 244.0
GRANTS_Y = SETUP_Y + SETUP_H + 16.0             # 470
GRANTS_H = 82.0
TOKENS_Y = GRANTS_Y + GRANTS_H + 12.0           # 564

MCP_URL = f"{data.URLS['app']}/api/v1/mcp/external"
REMOTE_URL = f"{data.URLS['app']}/mcp"


def _card(t, g, x, y, w, h):
    c = rounded_rect(w, h, 14, fill=a(t, "bg-surface"), stroke=a(t, "border-default"))
    place(c, x, y, ax="l", ay="t")
    g.add(c)
    return c


def _shead(t, g, x, y, icname, title, desc=None, right=None):
    """SectionCard header: icon bubble + title (+ description / action)."""
    bub = rounded_rect(28, 28, 14, fill=a(t, "bg-surface-subtle"))
    place(bub, x, y, ax="l", ay="t")
    bub.set_stroke(mrgb(a(t, "bg-surface-subtle")), width=0)
    ic = icon(icname, 14, color=a(t, "text-primary"))
    ic.move_to(bub.get_center())
    tt = T(title, 14, weight="SEMIBOLD", color=a(t, "text-primary"))
    place(tt, x + 38, y + 7, ax="l", ay="t")
    g.add(bub, ic, tt)
    ry = y + 28
    if desc:
        dt = T(desc, 12, color=a(t, "text-secondary"))
        place(dt, x, ry + 6, ax="l", ay="t")
        g.add(dt)
        ry += 12 * 1.4 + 6
    if right is not None:
        g.add(right)
    return ry


def _codeblock(t, g, x, y, w, label, code):
    head = rounded_rect(w, 24, 10, fill=a(t, "bg-surface-subtle"), stroke=a(t, "border-default"))
    place(head, x, y, ax="l", ay="t")
    lb = T(label, 11, weight="MEDIUM", color=a(t, "text-secondary"))
    place(lb, x + 12, y + 12, ax="l", ay="c")
    cpic = icon("copy", 12, color=a(t, "text-primary"))
    cpt = T("Copy", 11, weight="SEMIBOLD", color=a(t, "text-primary"))
    cw = 12 + 4 + cpt.width / px(1)
    place(cpic, x + w - 12 - cw + 6, y + 12, ax="l", ay="c")
    place(cpt, x + w - 12 - cpt.width / px(1), y + 12, ax="l", ay="c")
    body = rounded_rect(w, 26, 0, fill=a(t, "bg-surface"), stroke=a(t, "border-default"))
    body.set_stroke(mrgb(a(t, "border-default")), width=1)
    place(body, x, y + 24, ax="l", ay="t")
    cd = T(code, 11.5, color=a(t, "text-primary"), mono=True)
    place(cd, x + 12, y + 24 + 13, ax="l", ay="c")
    g.add(head, lb, cpic, cpt, body, cd)
    return y + 24 + 26


def ca_page(t):
    g = Group()
    ax_ = {}

    ttl = T("Connect AI", 22, weight="MEDIUM", color=a(t, "text-primary"), tracking=-0.02)
    apply_tracking(ttl, -0.02 * 22)
    ttl_y = CHROME_H + 22
    place(ttl, CARD_X, ttl_y, ax="l", ay="t")
    g.add(ttl)
    from breno_demo.widgets import H3_H

    nic = icon("plus", 14, color=a(t, "text-inverted"))
    nt = T("New token", 13, weight="MEDIUM", color=a(t, "text-inverted"))
    bw = 28 + nic.width / px(1) + 8 + nt.width / px(1)
    btn = rounded_rect(bw, 32, 16, fill=a(t, "action-primary"))
    place(btn, CARD_X + CARD_W, ttl_y + (H3_H - 32) / 2, ax="r", ay="t")
    nic.move_to(v(CARD_X + CARD_W - bw + 14 + nic.width / px(1) / 2, ttl_y + H3_H / 2))
    nt.move_to(v(CARD_X + CARD_W - bw + 14 + nic.width / px(1) + 8 + nt.width / px(1) / 2,
                 ttl_y + H3_H / 2))
    g.add(btn, nic, nt)
    ax_["new_token"] = (CARD_X + CARD_W - bw, ttl_y, bw, 32)

    # --- MCP endpoint card ------------------------------------------------------
    _card(t, g, CARD_X, MCP_Y, CARD_W, MCP_H)
    ry = _shead(t, g, CARD_X + 16, MCP_Y + 12, "cable", "Your Breno MCP server")
    row = rounded_rect(CARD_W - 32, 30, 10, fill=a(t, "bg-surface-subtle"),
                       stroke=a(t, "border-default"))
    place(row, CARD_X + 16, MCP_Y + 48, ax="l", ay="t")
    roq = T(MCP_URL, 11.5, color=a(t, "text-primary"), mono=True)
    place(roq, CARD_X + 28, MCP_Y + 63, ax="l", ay="c")
    cpy = icon("copy", 13, color=a(t, "text-secondary"))
    place(cpy, CARD_X + CARD_W - 28, MCP_Y + 63, ax="r", ay="c")
    g.add(row, roq, cpy)
    ax_["endpoint"] = (CARD_X + 16, MCP_Y + 22, CARD_W - 32, 30)

    # --- Set up your tool ---------------------------------------------------------
    _card(t, g, CARD_X, SETUP_Y, CARD_W, SETUP_H)
    ry = _shead(t, g, CARD_X + 16, SETUP_Y + 12, "shield-check", "Set up your tool",
                desc="Paste one URL and sign in with Breno. No token to copy.")
    # client pill tabs (Claude active)
    tabs_y = ry + 6
    tabs = (("Claude", True), ("ChatGPT", False), ("Claude Code", False), ("Cursor", False), ("HTTP", False))
    txp = CARD_X + 16
    for label, act_ in tabs:
        txt = T(label, 11.5, weight="MEDIUM" if act_ else "NORMAL",
                color=a(t, "action-primary-text" if act_ else "text-secondary"))
        pw = txt.width / px(1) + 2 * 10
        bg = rounded_rect(pw, 24, 12, fill=a(t, "action-primary") if act_ else None,
                          stroke=None if act_ else a(t, "border-default"))
        place(bg, txp, tabs_y, ax="l", ay="t")
        txt.move_to(v(txp + pw / 2, tabs_y + 12))
        g.add(bg, txt)
        ax_.setdefault("client_tabs", []).append((txp, pw))
        txp += pw + 6
    ax_["tabs_y"] = tabs_y
    steps_y = tabs_y + 24 + 10
    for i, s in enumerate((
            "In Claude, open Settings → Connectors and choose Add custom connector.",
            "Name it Breno and paste this URL as the remote MCP server URL:",
            "Select Connect. Sign in to Breno, pick the workspace, then approve.",
    )):
        num = T(f"{i + 1}.", 12, color=a(t, "text-secondary"))
        place(num, CARD_X + 16, steps_y + i * 20, ax="l", ay="t")
        st = T(s, 12, color=a(t, "text-primary"))
        place(st, CARD_X + 36, steps_y + i * 20, ax="l", ay="t")
        g.add(num, st)
    _codeblock(t, g, CARD_X + 16, steps_y + 3 * 20 + 8, CARD_W - 32,
               "Remote MCP server URL", REMOTE_URL)
    ax_["setup_rect"] = (CARD_X, SETUP_Y, CARD_W, SETUP_H)
    ax_["url_code"] = (CARD_X + 16, steps_y + 3 * 20 + 8, CARD_W - 32, 50)

    # --- Apps you've authorized -----------------------------------------------------
    _card(t, g, CARD_X, GRANTS_Y, CARD_W, GRANTS_H)
    _shead(t, g, CARD_X + 16, GRANTS_Y + 12, "link-2", "Apps you've authorized")
    gy = GRANTS_Y + 46
    bub = rounded_rect(28, 28, 14, fill=a(t, "bg-surface-subtle"))
    place(bub, CARD_X + 16, gy, ax="l", ay="t")
    bub.set_stroke(mrgb(a(t, "bg-surface-subtle")), width=0)
    gic = icon("sparkles", 13, color=a(t, "text-primary"))
    gic.move_to(bub.get_center())
    gn = T("Claude", 12, weight="SEMIBOLD", color=a(t, "text-primary"))
    place(gn, CARD_X + 52, gy + 2, ax="l", ay="t")
    pill_x = CARD_X + 52 + gn.width / px(1) + 8
    for sl in ("Search and read", "Ask questions"):
        pt = T(sl, 10.5, color=a(t, "text-secondary"))
        pw = pt.width / px(1) + 2 * 10
        pb = rounded_rect(pw, 20, 10, fill=None, stroke=a(t, "border-default"))
        place(pb, pill_x, gy + 1, ax="l", ay="t")
        pt.move_to(v(pill_x + pw / 2, gy + 11))
        g.add(pb, pt)
        pill_x += pw + 6
    gm = T("Meridian Studio · claude.ai · authorized Oct 12, 2026 · last used Oct 21, 2026",
           11.5, color=a(t, "text-secondary"))
    place(gm, CARD_X + 52, gy + 24, ax="l", ay="t")
    rvic = icon("trash-2", 12, color=a(t, "danger"))
    rvt = T("Revoke", 12, weight="MEDIUM", color=a(t, "danger"))
    rvw = 12 + 6 + rvt.width / px(1) + 2 * 12
    rvb = rounded_rect(rvw, 30, 15, fill=None, stroke=a(t, "danger-border"))
    place(rvb, CARD_X + CARD_W - 16, gy + 4, ax="r", ay="t")
    rvic.move_to(v(CARD_X + CARD_W - 16 - rvw / 2 - rvt.width / px(1) / 2 - 3, gy + 19))
    rvt.move_to(v(CARD_X + CARD_W - 16 - rvw / 2 + 9, gy + 19))
    g.add(bub, gic, gn, gm, rvb, rvic, rvt)
    ax_["grant_rect"] = (CARD_X, GRANTS_Y, CARD_W, GRANTS_H)

    # --- Your access tokens ------------------------------------------------------------
    _card(t, g, CARD_X, TOKENS_Y, CARD_W, GRANTS_H)
    _shead(t, g, CARD_X + 16, TOKENS_Y + 12, "key-round", "Your access tokens",
           right=None)
    ty_ = TOKENS_Y + 46
    kn = T("Assistant key", 12, weight="SEMIBOLD", color=a(t, "text-primary"))
    place(kn, CARD_X + 16, ty_, ax="l", ay="t")
    spx = CARD_X + 16 + kn.width / px(1) + 8
    for s in ("read", "ask"):
        stt = T(s, 10.5, color=a(t, "text-secondary"))
        pw = stt.width / px(1) + 2 * 10
        pb = rounded_rect(pw, 18, 9, fill=None, stroke=a(t, "border-default"))
        place(pb, spx, ty_ - 0.5, ax="l", ay="t")
        stt.move_to(v(spx + pw / 2, ty_ + 9))
        g.add(pb, stt)
        spx += pw + 6
    km = T("Created Sep 30, 2026 · expires Jan 28, 2027 · last used Oct 21, 2026",
           11.5, color=a(t, "text-secondary"))
    place(km, CARD_X + 16, ty_ + 20, ax="l", ay="t")
    g.add(kn, km)
    ax_["token_rect"] = (CARD_X, TOKENS_Y, CARD_W, GRANTS_H)
    ax_["page_bottom"] = TOKENS_Y + GRANTS_H

    return g, ax_


def ca_shell(t):
    g = Group()
    g.add(window_shadow())
    g.add(window_backdrop(t))
    g.add(aurora_canvas(t)[0])
    grid = hairline_grid(t)
    place_img(grid, 264, 42, w=1656, h=440)
    g.add(grid)
    g.add(titlebar(t, data.URLS["app"]))
    sb = Sidebar(t, active="connect")
    g.add(sb.as_group())
    page, page_ax = ca_page(t)
    g.add(page)
    return g, {"sidebar": sb, "page": page_ax, "shell": g}
