"""Export screen (.xp / .xs-card) for Act 8.

From apps/landing/components/landing/portability/PortabilityPreview.tsx +
app-screens.css: "Export everything" rows with the build-then-ready Start
export buttons, "Quick downloads" (Markdown archive, Breno bundle) and
"Bring knowledge in" with the format select.
`port_card(theme)` returns (group, anchors).
"""
from __future__ import annotations

from manim import Group

from breno_demo.geom import mrgb, place, px, rounded_rect, v
from breno_demo.icons import icon
from breno_demo.typekit import T
from breno_demo.widgets import a

CARD_W = 620.0
CARD_X = (1920.0 - CARD_W) / 2.0
CARD_Y = 318.0
PAD = 14.0
INNER = CARD_W - 2 * PAD

FORMATS = ("Breno archive", "Obsidian vault", "Notion export", "Markdown")


def _sbtn(t, label, icname, right_x, cy, solid=False):
    ic = icon(icname, 12, color=a(t, "action-primary-text" if solid else "text-primary"))
    txt = T(label, 12, weight="MEDIUM", color=a(t, "action-primary-text" if solid else "text-primary"))
    inner = ic.width / px(1) + 6 + txt.width / px(1)
    w = inner + 2 * 11
    b = rounded_rect(w, 28, 9, fill=a(t, "action-primary") if solid else a(t, "bg-surface"),
                     stroke=None if solid else a(t, "border-hover"))
    place(b, right_x, cy, ax="r", ay="t")
    left = right_x - w
    ic.move_to(v(left + 11 + ic.width / px(1) / 2, cy + 14))
    txt.move_to(v(left + 11 + ic.width / px(1) + 6 + txt.width / px(1) / 2, cy + 14))
    return b, ic, txt, w


def _row(t, g, x, y, w, title, sub, tag=None, icname=None):
    """A .xs-row: list-row box is drawn by the caller."""
    main_x = x + 12
    if icname is not None:
        bub = rounded_rect(32, 32, 16, fill=a(t, "bg-surface-subtle"), stroke=a(t, "border-default"))
        place(bub, x + 12, y + 10, ax="l", ay="t")
        ic = icon(icname, 14, color=a(t, "text-primary"))
        ic.move_to(bub.get_center())
        g.add(bub, ic)
        main_x = x + 12 + 32 + 10
    bt = T(title, 13, color=a(t, "text-primary"))
    place(bt, main_x, y + 10, ax="l", ay="t")
    ends = main_x + bt.width / px(1)
    if tag:
        tg = T(tag, 10, weight="MEDIUM", color=a(t, "text-secondary"))
        pw = tg.width / px(1) + 2 * 7
        pb = rounded_rect(pw, 16, 8, fill=a(t, "bg-surface-subtle"), stroke=a(t, "border-hover"))
        place(pb, ends + 6, y + 10.5, ax="l", ay="t")
        tg.move_to(v(ends + 6 + pw / 2, y + 18.5))
        g.add(pb, tg)
        ends = ends + 6 + pw
    st = T(sub, 11.5, color=a(t, "text-secondary"))
    place(st, main_x, y + 28, ax="l", ay="t")
    g.add(bt, st)
    return main_x, (main_x != x + 12)


def port_card(t) -> tuple[Group, dict]:
    g = Group()
    ax_ = {}

    card = rounded_rect(CARD_W, 442.0, 14, fill=a(t, "bg-surface"), stroke=a(t, "border-default"))
    place(card, CARD_X, CARD_Y, ax="l", ay="t")
    g.add(card)

    # top bar
    bic = icon("package-open", 13, color=a(t, "text-secondary"))
    place(bic, CARD_X + PAD + 6.5, CARD_Y + PAD + 9, ax="c", ay="c")
    bcr = T("Export", 12, weight="MEDIUM", color=a(t, "text-primary"))
    place(bcr, CARD_X + PAD + 18, CARD_Y + PAD + 9 - 8.4 / 2, ax="l", ay="t")
    samp = T("Sample data", 10.5, color=a(t, "text-muted"))
    pw = samp.width / px(1) + 16
    pill = rounded_rect(pw, 18.5, 9.25, fill=None, stroke=a(t, "border-hover"))
    place(pill, CARD_X + CARD_W - PAD - pw, CARD_Y + PAD, ax="l", ay="t")
    samp.move_to(pill.get_center())
    g.add(bic, bcr, pill, samp)

    y = CARD_Y + PAD + 18.5 + 14

    # -- section: Export everything ---------------------------------------------
    h4ic = icon("download", 14, color=a(t, "text-primary"))
    place(h4ic, CARD_X + PAD + 7, y + 9, ax="c", ay="c")
    h4 = T("Export everything", 13, weight="MEDIUM", color=a(t, "text-primary"))
    place(h4, CARD_X + PAD + 17, y + 9 - 9 / 2, ax="l", ay="t")
    g.add(h4ic, h4)
    y += 16 + 8
    desc = T("Markdown, original files, memory and decisions. Built in the background.", 12,
             color=a(t, "text-secondary"))
    place(desc, CARD_X + PAD, y, ax="l", ay="t")
    g.add(desc)
    y += 16 + 8

    list_bg = rounded_rect(INNER, 105.0, 12, fill=None, stroke=a(t, "border-default"))
    place(list_bg, CARD_X + PAD, y, ax="l", ay="t")
    g.add(list_bg)
    rows = []
    for i, (icname, title, sub, tag) in enumerate((
        ("globe", "Whole workspace", "Everything you can read in this workspace.", "Admins"),
        ("user", "My knowledge", "Items you created.", None),
    )):
        ry = y + i * 53
        if i:
            dv = rounded_rect(INNER, 1, 0.5, fill=a(t, "border-default"))
            place(dv, CARD_X + PAD, ry - 0.5, ax="l", ay="t")
            g.add(dv)
        _row(t, g, CARD_X + PAD, ry, INNER, title, sub, tag=tag, icname=icname)
        # the visible "Start export"; muted/download states are built by the
        # scene at swap time (fresh mobs, fully opaque — see act8.py)
        bx = CARD_X + PAD + INNER - 12
        by = ry + 12
        start = _sbtn(t, "Start export", "package-open", bx, by, solid=True)
        g.add(*start[:3])
        rows.append({"start": start, "bx": bx, "by": by,
                     "rect": (CARD_X + PAD, ry, INNER, 53)})
    ax_["export_rows"] = rows
    y += 105 + 12

    # -- section: Quick downloads --------------------------------------------------
    jic = icon("file-json", 14, color=a(t, "text-primary"))
    place(jic, CARD_X + PAD + 7, y + 9, ax="c", ay="c")
    jh = T("Quick downloads", 13, weight="MEDIUM", color=a(t, "text-primary"))
    place(jh, CARD_X + PAD + 17, y + 9 - 9 / 2, ax="l", ay="t")
    g.add(jic, jh)
    y += 16 + 8
    list_bg2 = rounded_rect(INNER, 105.0, 12, fill=None, stroke=a(t, "border-default"))
    place(list_bg2, CARD_X + PAD, y, ax="l", ay="t")
    g.add(list_bg2)
    qrows = []
    for i, (title, sub) in enumerate((
        ("Markdown archive (.zip)", "Markdown with frontmatter. Opens in Obsidian or any editor."),
        ("Breno bundle (.json)", "Importable into any Breno workspace."),
    )):
        ry = y + i * 53
        if i:
            dv = rounded_rect(INNER, 1, 0.5, fill=a(t, "border-default"))
            place(dv, CARD_X + PAD, ry - 0.5, ax="l", ay="t")
            g.add(dv)
        _row(t, g, CARD_X + PAD, ry, INNER, title, sub)
        db = _sbtn(t, "Download", "download", CARD_X + PAD + INNER - 12, ry + 12)
        g.add(*db[:3])
        qrows.append({"rect": (CARD_X + PAD, ry, INNER, 53), "btn": db})
    ax_["quick_rows"] = qrows
    y += 105 + 12

    # -- section: Bring knowledge in -----------------------------------------------
    uic = icon("upload", 14, color=a(t, "text-primary"))
    place(uic, CARD_X + PAD + 7, y + 9, ax="c", ay="c")
    uh = T("Bring knowledge in", 13, weight="MEDIUM", color=a(t, "text-primary"))
    place(uh, CARD_X + PAD + 17, y + 9 - 9 / 2, ax="l", ay="t")
    g.add(uic, uh)
    y += 16 + 8
    list_bg3 = rounded_rect(INNER, 52.0, 12, fill=None, stroke=a(t, "border-default"))
    place(list_bg3, CARD_X + PAD, y, ax="l", ay="t")
    g.add(list_bg3)
    _row(t, g, CARD_X + PAD, y, INNER, "Archive or single note",
         "Breno .zip or .json, Obsidian vault, Notion export, or Markdown.")
    fmt = T(FORMATS[1], 12, color=a(t, "text-primary"))
    fw = fmt.width / px(1) + 8 + 12 + 2 * 10
    fbg = rounded_rect(fw, 28, 9, fill=a(t, "bg-surface"), stroke=a(t, "border-hover"))
    place(fbg, CARD_X + PAD + INNER - 12 - 118, y + 12, ax="l", ay="t")
    fmt.move_to(v(CARD_X + PAD + INNER - 12 - 118 + 10 + fmt.width / px(1) / 2, y + 26))
    fch = icon("chevron-down", 12, color=a(t, "text-primary"))
    place(fch, CARD_X + PAD + INNER - 12 - 118 + fw - 10 - 6, y + 26, ax="c", ay="c")
    cf = _sbtn(t, "Choose file", "upload", CARD_X + PAD + INNER - 12, y + 12)
    g.add(fbg, fmt, fch, *cf[:3])
    ax_["import_rect"] = (CARD_X + PAD, y, INNER, 52)
    ax_["fmt_select"] = fbg
    ax_["card"] = card
    return g, ax_
