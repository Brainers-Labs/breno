"""The Ask screen (.ap / .xs-card) for Act 4.

From apps/landing/components/landing/screens/AskPreview.tsx + screens.css +
app-screens.css: question bubble, answer with numbered citation chips, the
answer footer (sources toggle / confidence / why this answer? / feedback rows)
and the open sources list. `ask_card(theme)` returns (group, anchors).
"""
from __future__ import annotations

from manim import Group

from breno_demo.geom import mrgb, place, px, rounded_rect, sw, v
from breno_demo.icons import icon
from breno_demo.typekit import T
from breno_demo.widgets import a

CARD_W = 560.0
CARD_X = (1920.0 - CARD_W) / 2.0
CARD_Y = 268.0
CARD_PAD = 14.0
INNER_W = CARD_W - 2 * CARD_PAD
LINE_H = 22.3           # 13.5px * 1.65

Q = "Why did we move billing events to a queue?"

SEGS = (
    ("t", "After the March outage, billing events moved to a queue, because synchronous webhooks dropped events when the billing service was slow"),
    ("c", 1),
    ("t", ". The team compared a database outbox with a managed queue and chose the queue for its retries and dead-lettering"),
    ("c", 2),
    ("t", ". The change shipped in the October release"),
    ("c", 3),
    ("t", "."),
)

SOURCES = (
    (1, "Incident review: billing webhook outage",
     "Slack · @dana.r · updated Mar 14, 2026", "Slack",
     "Webhooks timed out while billing was slow, and 38 events were never retried.", 91),
    (2, "ADR-048: Event bus for billing",
     "GitHub · @leo.m · updated Sep 20, 2026", "GitHub",
     "We considered a database outbox, but the queue gives us retries and dead-lettering without new code.", 88),
    (3, "BILL-212: Move billing events to the queue",
     "Linear · @maria.k · updated Oct 7, 2026", "Linear",
     "Released in 2026.10; the old webhook path is removed.", 76),
)

SRC_BY_N = {s[0]: s for s in SOURCES}


def ask_card(t) -> tuple[Group, dict]:
    g = Group()
    ax_ = {}

    card = rounded_rect(CARD_W, 546.0, 14, fill=a(t, "bg-surface"), stroke=a(t, "border-default"))
    place(card, CARD_X, CARD_Y, ax="l", ay="t")
    g.add(card)
    ax_["card"] = card

    # top bar
    crumb_ic = icon("message-square", 13, color=a(t, "text-secondary"))
    place(crumb_ic, CARD_X + CARD_PAD + 6.5, CARD_Y + CARD_PAD + 9, ax="c", ay="c")
    crumb = T("Ask", 12, weight="MEDIUM", color=a(t, "text-primary"))
    place(crumb, CARD_X + CARD_PAD + 18, CARD_Y + CARD_PAD + 9 - 8.4 / 2, ax="l", ay="t")
    sample = T("Sample data", 10.5, color=a(t, "text-muted"))
    pw = sample.width / px(1) + 16
    pill = rounded_rect(pw, 18.5, 9.25, fill=None, stroke=a(t, "border-hover"))
    place(pill, CARD_X + CARD_W - CARD_PAD - pw, CARD_Y + CARD_PAD, ax="l", ay="t")
    sample.move_to(pill.get_center())
    g.add(crumb_ic, crumb, pill, sample)

    # question bubble, right-aligned
    q = T(Q, 13.5, color=a(t, "text-primary"))
    qw = q.width / px(1)
    qy = CARD_Y + CARD_PAD + 18.5 + 14
    bubble = rounded_rect(qw + 28, 36.0, 14, fill=a(t, "bg-surface-subtle"), stroke=a(t, "border-default"))
    place(bubble, CARD_X + CARD_W - CARD_PAD, qy, ax="r", ay="t")
    place(q, CARD_X + CARD_W - CARD_PAD - 14 - qw, qy + 9, ax="l", ay="t")
    g.add(bubble, q)

    # answer paragraph with inline cites
    a_top = qy + 36 + 14
    cursor_x, cy = CARD_X + CARD_PAD, a_top
    cite_at = {}
    cite_words = []
    ax_["a_words"] = cite_words

    last_end_x: float | None = None

    def flow_text(txt: str):
        nonlocal cursor_x, cy, last_end_x
        for tok in txt.split(" "):
            if tok == "":
                continue
            wt = T(tok, 13.5, color=a(t, "text-primary"))
            wp = wt.width / px(1)
            # pure punctuation (e.g. a trailing period after a cite) never
            # starts a line: if the cite above it already wrapped, glue the
            # punctuation to the previous line's right edge instead.
            punct = len(tok) <= 2 and all(cp in ".,;:!?)\u201d" for cp in tok)
            if punct and last_end_x is not None and cursor_x <= CARD_X + CARD_PAD + 0.5:
                place(wt, last_end_x + 1.5, cy - LINE_H - 4, ax="l", ay="t")
                g.add(wt)
                cite_words.append((("word", tok), wt))
                last_end_x += wt.width / px(1) + 2.0
                continue
            if not punct and cursor_x - (CARD_X + CARD_PAD) + wp + 4 > INNER_W:
                cursor_x = CARD_X + CARD_PAD
                cy += LINE_H
            place(wt, cursor_x, cy, ax="l", ay="t")
            cursor_x += wp + 4.4
            last_end_x = cursor_x - 4.4
            g.add(wt)
            cite_words.append((("word", tok), wt))

    for kind, val in SEGS:
        if kind == "t":
            flow_text(val)
        else:
            badge = rounded_rect(16, 16, 8, fill=None, stroke=None)
            badge.set_fill(mrgb(a(t, "accent")), 0.15)
            badge.set_stroke(width=0)
            place(badge, cursor_x + 3, cy - 4, ax="l", ay="t")
            bm = T(str(val), 9.5, weight="SEMIBOLD", color=a(t, "accent"))
            bm.move_to(badge.get_center())
            g.add(badge, bm)
            cite_at[val] = (cursor_x + 3, cy - 4, 16, 16)
            cite_words.append((("cite", val), (badge, bm)))
            cursor_x += 16 + 5
            last_end_x = cursor_x - 5
    a_bottom = cy + 21
    foot_y = a_bottom + 12

    # footer row
    chev = icon("chevron-up", 13, color=a(t, "text-secondary"))
    fsb = T("3 sources", 12, weight="MEDIUM", color=a(t, "text-secondary"))
    place(chev, CARD_X + CARD_PAD + 6.5, foot_y + 9, ax="c", ay="c")
    place(fsb, CARD_X + CARD_PAD + 17, foot_y + 9 - 8.4 / 2, ax="l", ay="t")
    conf = T("91% confidence", 12, color=a(t, "text-secondary"))
    place(conf, CARD_X + CARD_PAD + 110, foot_y + 9 - 8.4 / 2, ax="l", ay="t")
    why = T("Why this answer?", 12, weight="MEDIUM", color=a(t, "accent"))
    place(why, CARD_X + CARD_PAD + 220, foot_y + 9 - 8.4 / 2, ax="l", ay="t")
    thup = icon("thumbs-up", 13, color=a(t, "text-secondary"))
    thdn = icon("thumbs-down", 13, color=a(t, "text-secondary"))
    place(thup, CARD_X + CARD_W - CARD_PAD - 34, foot_y + 9, ax="c", ay="c")
    place(thdn, CARD_X + CARD_W - CARD_PAD - 14, foot_y + 9, ax="c", ay="c")
    g.add(chev, fsb, conf, why, thup, thdn)

    # sources list (open)
    sy = foot_y + 20 + 8
    src_rows = {}
    for n, title, from_, app, quote, match in SOURCES:
        box_h = 10 + 15 + 3 + 15.4 + 3 + 16.8 + 3 + 15.4 + 10
        box = rounded_rect(INNER_W, box_h, 12, fill=a(t, "bg-surface"), stroke=a(t, "border-default"))
        place(box, CARD_X + CARD_PAD, sy, ax="l", ay="t")
        g.add(box)
        lit = box.copy()
        lit.set_fill(mrgb(a(t, "bg-surface-subtle")), 1.0)
        lit.set_stroke(mrgb(a(t, "border-hover")), width=sw(1))
        lit.set_opacity(0.0)
        g.add(lit)
        tt = T(title, 12, weight="SEMIBOLD", color=a(t, "text-secondary"))
        place(tt, CARD_X + CARD_PAD + 12, sy + 10, ax="l", ay="t")
        mt = T(f"{match}% match", 11, color=a(t, "text-muted"))
        place(mt, CARD_X + CARD_W - CARD_PAD - 12, sy + 10.5, ax="r", ay="t")
        fm = T(from_, 11, color=a(t, "text-muted"))
        place(fm, CARD_X + CARD_PAD + 12, sy + 10 + 15 + 3, ax="l", ay="t")
        qt = T(f"“{quote}”", 12, color=a(t, "text-secondary"))
        place(qt, CARD_X + CARD_PAD + 12, sy + 10 + 15 + 3 + 15.4 + 3, ax="l", ay="t")
        lk = T(f"Open source    Open in {app}", 11, weight="MEDIUM", color=a(t, "accent"))
        place(lk, CARD_X + CARD_PAD + 12, sy + 10 + 42.2 + 3, ax="l", ay="t")
        g.add(tt, mt, fm, qt, lk)
        src_rows[n] = {"rect": (CARD_X + CARD_PAD, sy, INNER_W, box_h), "lit": lit}
        sy += box_h + 8

    ax_["box"] = (CARD_X, CARD_Y, CARD_W, 546.0)
    ax_["qy"] = qy
    ax_["q_text"] = q
    ax_["bubble"] = (CARD_X + CARD_W - CARD_PAD - qw - 28, qy, qw + 28, 36.0)
    ax_["cites"] = cite_at
    ax_["src_rows"] = src_rows
    ax_["foot"] = (CARD_X + CARD_PAD, foot_y, CARD_W - 2 * CARD_PAD, 20)
    return g, ax_


def cite_tip(t, n: int) -> Group:
    """The hover card a citation chip shows: title, quote, from, match."""
    _n, title, from_, _app, quote, match = SRC_BY_N[n]
    g = Group()
    W, H = 250.0, 96.0
    bg = rounded_rect(W, H, 10, fill=a(t, "bg-surface-elevated"), stroke=a(t, "border-hover"))
    place(bg, 0, 0, ax="l", ay="t")
    g.add(bg)
    b = T(title, 12, weight="SEMIBOLD", color=a(t, "text-primary"))
    place(b, 12, 10, ax="l", ay="t")
    g.add(b)
    q = T(f"“{quote}”", 11.5, color=a(t, "text-secondary"))
    place(q, 12, 28, ax="l", ay="t")
    g.add(q)
    fm = T(from_, 11, color=a(t, "text-muted"))
    place(fm, 12, 46, ax="l", ay="t")
    g.add(fm)
    mt = T(f"{match}% match", 11.5, weight="MEDIUM", color=a(t, "accent"))
    place(mt, 12, 62, ax="l", ay="t")
    g.add(mt)
    return g
