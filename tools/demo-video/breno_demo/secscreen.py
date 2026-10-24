"""Security preview (.sp) for Act 9: item Access panel + Audit trail.

From apps/landing/components/landing/security/SecurityPreview.tsx +
security-preview.css: two cards on a 0.82/1.18 grid — Access (visibility
segment, sensitivity and space selects, the "answers only draw on what each
person can read" footer) and Audit (search, severity rows, "+ N earlier").
`sec_card(theme)` returns (group, anchors). The Only-me switch and the new
audit row are played by the scene with fresh mobs (never pre-hidden).
"""
from __future__ import annotations

from manim import Group

from breno_demo.geom import mrgb, place, px, rounded_rect, v
from breno_demo.icons import icon
from breno_demo.typekit import T
from breno_demo.widgets import a

GX, GY = 580.0, 288.0
LW = 305.0                     # access card width (0.82fr)
RW = 441.0                     # audit card width  (1.18fr)
GAP = 14.0
RX = GX + LW + GAP
ROW_H = 52.0
ROWS_Y = 104.0                 # rows top, inside the audit card
NROWS0 = 4                     # rows before the demo adds its own
ACARD_H = 414.0
BCARD_H = ROWS_Y + (NROWS0 + 1) * ROW_H + 16.0

EVENTS = (
    ("Invited a member", "Ada L. · /team/invitations", "12 min ago"),
    ("Signed in", "Leo M. · /auth/session", "1 h ago"),
    ("Created a token", "You · /connect-ai/tokens", "3 h ago"),
    ("Exported knowledge", "Ada L. · /export", "Yesterday"),
)

NEW_EVENT = ("Updated · document", "You · /documents/4d1e…/visibility", "Just now")

HELP_WS = "Anyone in the workspace who can read its space and sensitivity can find it."
HELP_PRIV = "Only you can find, open or get answers from it. Workspace admins included."


def _seg_btn(t, x, y, w, label, on, lock=False):
    """Segmented-control button; returns (bg, [mobs]). Both states pre-built."""
    bg = rounded_rect(w, 30, 8, fill=a(t, "action-primary") if on else a(t, "bg-surface"),
                      stroke=None if on else a(t, "border-default"))
    place(bg, x, y, ax="l", ay="t")
    mobs = [bg]
    tx = x + w / 2
    if lock and not on:
        lic = icon("lock", 12, color=a(t, "text-secondary"))
        mobs.append(lic)
        wt = T(label, 12, color=a(t, "text-secondary"))
        ts = 12 + 5 + wt.width / px(1)
        lic.move_to(v(tx - ts / 2 + 6, y + 15))
        wt.move_to(v(tx + ts / 2 - wt.width / px(1) / 2, y + 15))
        mobs.append(wt)
    else:
        wt = T(label, 12, weight="MEDIUM" if on else "NORMAL",
               color=a(t, "action-primary-text" if on else "text-secondary"))
        wt.move_to(v(tx, y + 15))
        mobs.append(wt)
    return mobs


def sec_card(t) -> tuple[Group, dict]:
    g = Group()
    ax_ = {}

    # ------------------------------------------------- access card (left)
    acard = rounded_rect(LW, ACARD_H, 14, fill=a(t, "bg-surface"), stroke=a(t, "border-default"))
    place(acard, GX, GY, ax="l", ay="t")
    g.add(acard)
    ahead = T("Access", 13, weight="MEDIUM", color=a(t, "text-primary"))
    place(ahead, GX + 16, GY + 12, ax="l", ay="t")
    adiv = rounded_rect(LW, 1, 0.5, fill=a(t, "border-default"))
    place(adiv, GX, GY + 41, ax="l", ay="t")
    g.add(ahead, adiv)

    y = GY + 55
    # visibility
    vl = T("Visibility", 12, weight="MEDIUM", color=a(t, "text-primary"))
    place(vl, GX + 16, y, ax="l", ay="t")
    g.add(vl)
    y += 21
    seg_w = (LW - 32 - 6) / 2
    ws_on = _seg_btn(t, GX + 16, y, seg_w, "Workspace", on=True)
    ws_off = _seg_btn(t, GX + 16, y, seg_w, "Workspace", on=False)
    pr_on = _seg_btn(t, GX + 16 + seg_w + 6, y, seg_w, "Only me", on=True, lock=True)
    pr_off = _seg_btn(t, GX + 16 + seg_w + 6, y, seg_w, "Only me", on=False, lock=True)
    for m in [*ws_off, *pr_on]:
        m.set_opacity(0.0)
    g.add(*ws_on, *pr_off, *ws_off, *pr_on)
    ax_["ws_on"], ax_["ws_off"] = ws_on, ws_off
    ax_["pr_on"], ax_["pr_off"] = pr_on, pr_off
    ax_["seg_y"] = y
    y += 30 + 6
    hw = T(HELP_WS, 11.5, color=a(t, "text-secondary"))
    place(hw, GX + 16, y, ax="l", ay="t")
    hp = T(HELP_PRIV, 11.5, color=a(t, "text-secondary"))
    place(hp, GX + 16, y, ax="l", ay="t")
    hp.set_opacity(0.0)
    g.add(hw, hp)
    ax_["help_pair"] = (hw, hp)
    y += 18 + 15 + 16

    # sensitivity
    sl = T("Sensitivity", 12, weight="MEDIUM", color=a(t, "text-primary"))
    place(sl, GX + 16, y, ax="l", ay="t")
    g.add(sl)
    y += 21
    sel = rounded_rect(LW - 32, 30, 10, fill=a(t, "bg-surface"), stroke=a(t, "border-default"))
    place(sel, GX + 16, y, ax="l", ay="t")
    sv = T("Internal", 12, color=a(t, "text-primary"))
    place(sv, GX + 28, y + 15, ax="l", ay="c")
    sch = icon("chevron-down", 14, color=a(t, "text-secondary"))
    sch.move_to(v(GX + LW - 28, y + 15))
    g.add(sel, sv, sch)
    y += 30 + 6
    sh_ = T("Anyone in the workspace who can see it. You can only pick labels you're cleared to read.",
            11.5, color=a(t, "text-secondary"))
    place(sh_, GX + 16, y, ax="l", ay="t")
    g.add(sh_)
    y += 18 + 15 + 16

    # space
    spl = T("Space", 12, weight="MEDIUM", color=a(t, "text-primary"))
    place(spl, GX + 16, y, ax="l", ay="t")
    g.add(spl)
    y += 21
    sel2 = rounded_rect(LW - 32, 30, 10, fill=a(t, "bg-surface"), stroke=a(t, "border-default"))
    place(sel2, GX + 16, y, ax="l", ay="t")
    sv2 = T("Not in a space", 12, color=a(t, "text-primary"))
    place(sv2, GX + 28, y + 15, ax="l", ay="c")
    sch2 = icon("chevron-down", 14, color=a(t, "text-secondary"))
    sch2.move_to(v(GX + LW - 28, y + 15))
    g.add(sel2, sv2, sch2)
    y += 30 + 6
    sh2 = T("Not in a space: anyone in the workspace who can see it.",
            11.5, color=a(t, "text-secondary"))
    place(sh2, GX + 16, y, ax="l", ay="t")
    g.add(sh2)
    ax_["access_rect"] = (GX, GY, LW, ACARD_H)

    # foot
    fy = GY + ACARD_H - 41
    fdiv = rounded_rect(LW, 1, 0.5, fill=a(t, "border-default"))
    place(fdiv, GX, fy, ax="l", ay="t")
    fic = icon("shield-check", 14, color=a(t, "text-secondary"))
    place(fic, GX + 23, fy + 20.5, ax="c", ay="c")
    ft = T("Answers only draw on what each person can read.", 11.5,
           color=a(t, "text-secondary"))
    place(ft, GX + 34, fy + 20.5, ax="l", ay="c")
    g.add(fdiv, fic, ft)
    ax_["foot_rect"] = (GX, fy, LW, 41)

    # ------------------------------------------------- audit card (right)
    bcard = rounded_rect(RW, BCARD_H, 14, fill=a(t, "bg-surface"), stroke=a(t, "border-default"))
    place(bcard, RX, GY, ax="l", ay="t")
    g.add(bcard)
    # taller background revealed behind the detail panel (act9 scene)
    bcard2 = rounded_rect(RW, BCARD_H + 132.0, 14, fill=a(t, "bg-surface"),
                          stroke=a(t, "border-default"))
    place(bcard2, RX, GY, ax="l", ay="t")
    bcard2.set_opacity(0.0)
    g.add(bcard2)
    bhead = T("Audit", 13, weight="MEDIUM", color=a(t, "text-primary"))
    place(bhead, RX + 16, GY + 12, ax="l", ay="t")
    chip_t = T("Last 7 days", 11, color=a(t, "text-secondary"))
    cw = chip_t.width / px(1) + 20
    chip = rounded_rect(cw, 20, 10, fill=None, stroke=a(t, "border-default"))
    place(chip, RX + RW - 16 - cw, GY + 10.5, ax="l", ay="t")
    chip_t.move_to(chip.get_center())
    bdiv = rounded_rect(RW, 1, 0.5, fill=a(t, "border-default"))
    place(bdiv, RX, GY + 41, ax="l", ay="t")
    g.add(bhead, chip_t, chip, bdiv)

    # search
    sy = GY + 53
    srch = rounded_rect(RW - 32, 34, 10, fill=None, stroke=a(t, "border-default"))
    place(srch, RX + 16, sy, ax="l", ay="t")
    sic = icon("search", 13, color=a(t, "text-muted"))
    place(sic, RX + 28, sy + 17, ax="c", ay="c")
    sph = T("Search events", 12, color=a(t, "text-muted"))
    place(sph, RX + 40, sy + 17, ax="l", ay="c")
    g.add(srch, sic, sph)

    def ev_row(t_, x_, y_, title, meta, when):
        """One audit row as a Group (rect + sev + main + time + chevron)."""
        rg = Group()
        sev_ic = icon("circle-check", 13, color=a(t_, "text-secondary"))
        place(sev_ic, x_ + 16, y_ + 26, ax="l", ay="c")
        sev_l = T("Info", 11.5, weight="MEDIUM", color=a(t_, "text-primary"))
        place(sev_l, x_ + 34, y_ + 26, ax="l", ay="c")
        bt = T(title, 12.5, color=a(t_, "text-primary"))
        place(bt, x_ + 16 + 74 + 12, y_ + 11, ax="l", ay="t")
        mt = T(meta, 11, color=a(t_, "text-secondary"))
        place(mt, x_ + 16 + 74 + 12, y_ + 28, ax="l", ay="t")
        tm = T(when, 11, color=a(t_, "text-secondary"))
        place(tm, x_ + RW - 58, y_ + 26, ax="r", ay="c")
        chv = icon("chevron-down", 14, color=a(t_, "text-secondary"))
        chv.move_to(v(x_ + RW - 24, y_ + 26))
        rg.add(sev_ic, sev_l, bt, mt, tm, chv)
        return rg

    rows_g = Group()
    ry = GY + ROWS_Y
    for i, (title, meta, when) in enumerate(EVENTS):
        if i:
            dv = rounded_rect(RW, 1, 0.5, fill=a(t, "border-default"))
            place(dv, RX, ry - 0.5, ax="l", ay="t")
            rows_g.add(dv)
        rows_g.add(ev_row(t, RX, ry, title, meta, when))
        ry += ROW_H
    g.add(rows_g)
    ax_["rows_g"] = rows_g
    ax_["rows_top"] = GY + ROWS_Y
    ax_["bg_main"] = bcard
    ax_["bg_ext"] = bcard2
    ax_["audit_rect"] = (RX, GY, RW, BCARD_H)
    ax_["row_template"] = NEW_EVENT
    ax_["ev_row"] = ev_row
    return g, ax_
