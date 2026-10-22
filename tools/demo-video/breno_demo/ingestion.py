"""Capture preview (.ip): Sources -> Knowledge -> Ask, with the focus chain.

Recreation of apps/landing/components/landing/ingestion/ (same tokens, same
CSS constants). `build(theme)` returns (group, ctx) where ctx has row rects,
hover helpers and `focus(kind, id)` implementing the lit/dim chain.
"""
from __future__ import annotations

from manim import Group, VGroup

from breno_demo.geom import place, px, rounded_rect, sw, v, mrgb
from breno_demo.icons import icon
from breno_demo.typekit import T

# demo data — apps/landing/components/landing/ingestion/data.ts
SOURCES = [
    ("slack", "Slack", "Connected", "Synced 8m ago", 412, "S"),
    ("drive", "Google Drive", "Syncing", "Syncing now", 318, "D"),
    ("notion", "Notion", "Connected", "Synced 14m ago", 227, "N"),
    ("github", "GitHub", "Connected", "Synced 22m ago", 96, "G"),
    ("jira", "Jira", "Connected", "Synced 1h ago", 64, "J"),
]
PROVIDER = {"slack": "Slack", "drive": "Google Drive", "notion": "Notion",
            "github": "GitHub", "jira": "Jira"}
ITEMS = [
    ("a", "slack", "Pro plan pricing: decision thread", "@maria.k", "Oct 2", "Meridian Studio", 1, 0.94,
     "We keep losing money on support for the old Pro tier. Moving it to $39."),
    ("b", "drive", "FY26 margin model", "@finance", "Sep 28", "Finance drive", 2, 0.88,
     "Target gross margin 74%. Pro at $29 lands at 68%."),
    ("c", "notion", "Customer announcement: pricing update", "@dana.r", "Oct 9", "Company wiki", 3, 0.81,
     "From 9 Oct, Pro is $39 a month. Existing customers keep their rate for 90 days."),
    ("d", "github", "PR #482: usage limits for Pro", "@leo.m", "Oct 7", "meridian/app", None, None, ""),
    ("e", "jira", "SUP-1190: refund requests after the price change", "@support", "Oct 11", "Support board", None, None, ""),
]
QUESTION = "Why did we raise the price of the Pro plan?"
CONFIDENCE = 92
ITEM_BY_ID = {i[0]: i for i in ITEMS}

C1W, C2W, C3W = 285.0, 320.0, 371.0    # grid: 1fr / 1.12fr / 1.3fr (+ 22px arrows, 10px gaps)
ARROW = 22.0
GAP = 10.0
PANE_H = 520.0
PANE_PAD = 14.0
ROW_H, ROW_GAP = 46.0, 4.0

ANSWER_LINES = (
    "Pro moved from $29 to $39 in Q3. The pricing thread concluded the old tier was "
    "costing more in support than it earned [1] , finance confirmed the margin target "
    "needed it [2] , and customers were told on 9 October [3] ."
)


def _head(t, x, y, w, icname, title, count):
    g = Group()
    ic = icon(icname, 14, color=t.rgb("text-primary"))
    tt = T(title, 13, weight="MEDIUM", color=t.rgb("text-primary"))
    place(ic, x + 14, y + 14 + 8, ay="c")
    place(tt, x + 14 + 21, y + 14 + 8, ay="c")
    cnt = T(count, 11, color=t.rgb("text-muted"))
    place(cnt, x + w - 14, y + 14 + 8, ax="r", ay="c")
    g.add(ic, tt, cnt)
    return g


def _lit_pill(t, x, y, w, h=ROW_H, r=10):
    bg = rounded_rect(w, h, r, fill=t.rgb("bg-surface-subtle"), stroke=t.rgb("border-default"))
    place(bg, x, y, ax="l", ay="t")
    bg.set_opacity(0.0)
    return bg


class Ingestion:
    """The .ip preview: three panes + callouts to drive the focus chain."""

    def __init__(self, t, x: float, y: float):
        self.t = t
        self.x, self.y = x, y
        self.x1, self.x2, self.x3 = x, x + C1W + GAP + ARROW + GAP, x + C1W + C2W + 2 * (GAP + ARROW) + GAP
        w1 = C1W
        self.group = Group()
        self.ctx = {"panes": []}
        self._build_pane1(w1)
        self._arrows()
        self._build_pane2()
        self._build_pane3()

    # -- helpers -------------------------------------------------------------

    def _pane(self, x, w, title_ic, title, count):
        t = self.t
        pane = rounded_rect(w, PANE_H, 14, fill=t.rgb("bg-surface"), stroke=t.rgb("border-default"))
        place(pane, x, self.y, ax="l", ay="t")
        self.group.add(pane)
        self.group.add(_head(t, x, self.y, w, title_ic, title, count))

    # -- pane 1: sources -----------------------------------------------------

    def _build_pane1(self, w):
        t, x = self.t, self.x1
        self._pane(x, w, "hash", "Sources", f"{len(SOURCES)} connected")
        ry0 = self.y + PANE_PAD + 15.6 + 10
        self.src = {}
        for i, (sid, name, state, note, items_n, letter) in enumerate(SOURCES):
            ry = ry0 + i * (ROW_H + ROW_GAP)
            lit = _lit_pill(t, x + 12, ry, w - 24)
            self.group.add(lit)
            logo = rounded_rect(30, 30, 9, fill=t.rgb("bg-surface"), stroke=t.rgb("border-default"))
            place(logo, x + 22, ry + 8, ax="l", ay="t")
            le = T(letter, 12, weight="SEMIBOLD", color=t.rgb("text-primary"))
            le.move_to(logo.get_center())
            b = T(name, 13, color=t.rgb("text-primary"))
            small = T(note, 11.5, color=t.rgb("text-secondary"))
            place(b, x + 22 + 30 + 10, ry + 8 + 7)
            place(small, x + 22 + 30 + 10, ry + 8 + 7 + b.height / px(1) + 1)
            self.group.add(logo, le, b, small)
            # status pill
            sicon = icon("refresh-cw" if state == "Syncing" else "circle-check", 12,
                         color=t.rgb("text-secondary"))
            st = T(state, 11, color=t.rgb("text-secondary"))
            iw = sicon.width / px(1)
            tw = st.width / px(1)
            pw = 8 + iw + 4 + tw + 8
            pill_left = x + w - 14 - 10 - pw
            pill_cy = ry + 8 + 15
            pill = rounded_rect(pw, 19.5, 9.75, fill=None, stroke=t.rgb("border-default"))
            place(pill, pill_left, pill_cy, ax="l", ay="c")
            place(sicon, pill_left + 8 + iw / 2, pill_cy, ax="c", ay="c")
            place(st, pill_left + 8 + iw + 4 + tw / 2, pill_cy, ax="c", ay="c")
            self.group.add(pill, sicon, st)

            self.src[sid] = {"row": (x + 12, ry, w - 24, ROW_H), "lit": lit,
                             "logo": (logo, le), "texts": (b, small), "status": (pill, sicon, st)}
        foot_ic = icon("plus", 12, color=t.rgb("text-secondary"))
        foot = T("Browse sources", 11.5, weight="MEDIUM", color=t.rgb("text-secondary"))
        place(foot_ic, x + 24, self.y + PANE_H - 14 - 9, ay="c")
        place(foot, x + 24 + foot_ic.width / px(1) + 6, self.y + PANE_H - 14 - 9, ay="c")
        self.group.add(foot_ic, foot)

    def _arrows(self):
        t = self.t
        for j in range(2):
            acx = (self.x1 + C1W + GAP + ARROW / 2) if j == 0 else (self.x2 + C2W + GAP + ARROW / 2)
            ball = rounded_rect(ARROW, ARROW, ARROW / 2, fill=t.rgb("bg-surface"), stroke=t.rgb("border-default"))
            place(ball, acx, self.y + PANE_H / 2 - ARROW / 2, ax="c", ay="t")
            ar = icon("arrow-right", 14, color=t.rgb("text-secondary"))
            ar.move_to(ball.get_center())
            self.group.add(ball, ar)

    # -- pane 2: knowledge ---------------------------------------------------

    def _build_pane2(self):
        t, x, w = self.t, self.x2, C2W
        self._pane(x, w, "library", "Knowledge", "Kept with its source")
        self.item = {}
        ry0 = self.y + PANE_PAD + 15.6 + 10
        for i, (iid, src, title, author, updated, connection, cite, match, quote) in enumerate(ITEMS):
            ry = ry0 + i * (ROW_H + ROW_GAP)
            lit = _lit_pill(t, x + 12, ry, w - 24)
            self.group.add(lit)
            shown_ring = rounded_rect(w - 24, ROW_H, 10, fill=None, stroke=t.rgb("border-hover"))
            place(shown_ring, x + 12, ry, ax="l", ay="t")
            shown_ring.set_stroke(opacity=1.0 if iid == "a" else 0.0)
            b = T(title, 13, color=t.rgb("text-primary"))
            small = T(f"{PROVIDER[src]} · {author} · {updated}", 11.5, color=t.rgb("text-secondary"))
            place(b, x + 22, ry + 8 + 7)
            place(small, x + 22, ry + 8 + 7 + b.height / px(1) + 1)
            self.group.add(b, small)
            if cite:
                cited = rounded_rect(40, 18, 9, fill=t.rgb("bg-surface"), stroke=t.rgb("chart-3"))
                place(cited, x + w - 14 - 10, ry + 8 + (30 - 18) / 2, ax="r", ay="t")
                cl = T("Cited", 10, weight="MEDIUM", color=t.rgb("text-primary"))
                cl.move_to(cited.get_center())
                self.group.add(cited, cl)
                extra = [(cited, cl)]
            else:
                extra = []
            self.item[iid] = {"row": (x + 12, ry, w - 24, ROW_H), "lit": lit,
                              "texts": (b, small), "ring": shown_ring, "extra": extra}

        # provider box
        shown = ITEM_BY_ID["a"]
        by = self.y + PANE_PAD + 15.6 + 10 + 5 * (ROW_H + ROW_GAP) - ROW_GAP + 10
        bxh = 12 + 16.8 + 8 + 5 * 16.1 + 4 * 5 + 12
        prov = rounded_rect(w - 28, bxh, 12, fill=t.rgb("bg-surface-subtle"), stroke=t.rgb("border-default"))
        place(prov, x + 14, by, ax="l", ay="t")
        self.group.add(prov)
        ttl = T("Where it came from", 12, weight="MEDIUM", color=t.rgb("text-primary"))
        place(ttl, x + 14 + 12, by + 12, ax="l", ay="t")
        self.group.add(ttl)
        yy = by + 12 + 16.8 + 8
        rows = [("From", PROVIDER[shown[1]]),
                ("Original", f"Open in {PROVIDER[shown[1]]}"),
                ("Author", shown[3]),
                ("Last updated", shown[4]),
                ("Sync", "Kept in sync with the original")]
        for dt_, dd_ in rows:
            d1 = T(dt_, 11.5, color=t.rgb("text-secondary"))
            place(d1, x + 14 + 12, yy, ax="l", ay="t")
            d2 = T(dd_, 11.5, color=t.rgb("text-primary"))
            place(d2, x + 14 + 12 + 78 + 10, yy, ax="l", ay="t")
            self.group.add(d1, d2)
            yy += 21.1
        self.prov = {"rect": (x + 14, by, w - 28, bxh)}

    # -- pane 3: ask ---------------------------------------------------------

    def _build_pane3(self):
        t, x, w = self.t, self.x3, C3W
        self._pane(x, w, "pencil-line", "Ask", "Answers cite their sources")
        inner_x, inner_w = x + 14, w - 28

        # question bubble (right aligned)
        q = T(QUESTION, 13, color=t.rgb("text-primary"))
        qw = q.width / px(1)
        qy = self.y + PANE_PAD + 15.6 + 10
        bubble = rounded_rect(qw + 26, 18.2 + 18, 14, fill=t.rgb("bg-surface-subtle"))
        place(bubble, inner_x + inner_w, qy, ax="r", ay="t")
        place(q, inner_x + inner_w - qw - 13, qy + 9, ax="l", ay="t")
        self.group.add(bubble, q)

        # answer paragraph with inline cites: manual word flow
        a_top = self.y + PANE_PAD + 15.6 + 10 + 18.2 + 18 + 12
        self.a_words = []   # ((kind, content), mobject)
        cursor_x, cy = inner_x, a_top

        def flow_text(txt: str):
            nonlocal cursor_x, cy
            for tok in txt.split(" "):
                if tok == "":
                    continue
                wt = T(tok, 13, color=t.rgb("text-primary"))
                wp = wt.width / px(1)
                if cursor_x - inner_x + wp + 4 > inner_w:
                    cursor_x = inner_x
                    cy += 20.8
                place(wt, cursor_x, cy, ax="l", ay="t")
                cursor_x += wp + 4.6
                self.group.add(wt)
                self.a_words.append((("word", tok), wt))

        for seg in (("t", "Pro moved from $29 to $39 in Q3. The pricing thread concluded the old tier was costing more in support than it earned"),
                    ("c", 1),
                    ("t", ", finance confirmed the margin target needed it"),
                    ("c", 2),
                    ("t", ", and customers were told on 9 October"),
                    ("c", 3),
                    ("t", ".")):
            if seg[0] == "t":
                flow_text(seg[1])
            else:
                wrap = rounded_rect(15, 15, 7.5, fill=None, stroke=None)
                wrap.set_fill(mrgb(t.rgb("chart-3")), 0.4)
                wrap.set_stroke(width=0)
                place(wrap, cursor_x + 2, cy - 3, ax="l", ay="t")
                cn = T(str(seg[1]), 9, weight="SEMIBOLD", color=t.rgb("text-primary"))
                cn.move_to(wrap.get_center())
                self.group.add(wrap, cn)
                self.a_words.append((("cite", seg[1]), wrap))
                cursor_x += 15 + 5
        self.a_rect = (inner_x, a_top, inner_w, cy + 20.8 - a_top)

        # meta row
        meta_y = cy + 20.8 + 12
        tg = icon("chevron-down", 13, color=t.rgb("text-primary"))
        tw = T("3 sources", 11.5, weight="MEDIUM", color=t.rgb("text-primary"))
        place(tg, inner_x, meta_y + 8, ay="c")
        place(tw, inner_x + 17, meta_y + 8, ay="c")
        conf = T(f"{CONFIDENCE}% confidence", 11.5, color=t.rgb("text-secondary"))
        place(conf, inner_x + 90, meta_y + 8, ay="c")
        why = T("Why this answer?", 11.5, weight="MEDIUM", color=t.rgb("action-primary"))
        place(why, inner_x + 220, meta_y + 8, ay="c")
        self.group.add(tg, tw, conf, why)

        # evidence list (open)
        ev_top = meta_y + 16 + 12
        self.ev = {}
        ev_y = ev_top
        for iid, cite, match, quote in (
            ("a", 1, 0.94, ITEMS[0][8]),
            ("b", 2, 0.88, ITEMS[1][8]),
            ("c", 3, 0.81, ITEMS[2][8]),
        ):
            it = ITEM_BY_ID[iid]
            box_h = 10 + 15 + 2 + 13.3 + 4 + 16.8 + 4 + 13.3 + 10
            box = rounded_rect(inner_w, box_h, 12, fill=t.rgb("bg-surface"), stroke=t.rgb("border-default"))
            place(box, inner_x, ev_y, ax="l", ay="t")
            self.group.add(box)
            lit = box.copy()
            lit.set_fill(mrgb(t.rgb("bg-surface-subtle")), 1.0)
            lit.set_stroke(mrgb(t.rgb("border-hover")), width=sw(1))
            lit.set_opacity(0.0)
            self.group.add(lit)
            hb = T(it[2], 12, weight="MEDIUM", color=t.rgb("text-primary"))
            hm = T(f"{round(match * 100)}% match", 11.5, color=t.rgb("text-muted"))
            place(hb, inner_x + 12, ev_y + 10, ax="l", ay="t")
            place(hm, inner_x + inner_w - 12, ev_y + 10, ax="r", ay="t")
            src = T(f"{PROVIDER[it[1]]} · {it[3]} · updated {it[4]}, 2026", 11, color=t.rgb("text-muted"))
            place(src, inner_x + 12, ev_y + 10 + 15 + 2, ax="l", ay="t")
            qt = T(f"“{quote}”", 12, color=t.rgb("text-secondary"))
            place(qt, inner_x + 12, ev_y + 10 + 32 + 4, ax="l", ay="t")
            lk = T("Open source    Open in " + PROVIDER[it[1]], 11, weight="MEDIUM",
                   color=t.rgb("action-primary"))
            place(lk, inner_x + 12, ev_y + 10 + 49.8 + 4, ax="l", ay="t")
            self.group.add(hb, hm, src, qt, lk)
            self.ev[iid] = {"row": (inner_x, ev_y, inner_w, box_h), "lit": lit, "cite": cite}
            ev_y += box_h + 8

        self.ctx.update({
            "src": self.src, "item": self.item, "ev": self.ev,
            "a_rect": self.a_rect, "cites": self.a_words, "pane_h": PANE_H,
            "pane_w": C1W + C2W + C3W + 2 * ARROW + 4 * GAP,
        })

    # focus chain ------------------------------------------------------------

    def focus_item(self, iid: str):
        """Chain item -> its source + its evidence entry, dim the rest."""
        src_id = ITEM_BY_ID[iid][1]
        for s2, s_ in self.src.items():
            on = s2 == src_id
            s_["lit"].set_opacity(1.0 if on else 0.0)
            for m in s_["texts"]:
                m.set_opacity(1.0 if on else 0.4)
        for i2, iit in self.item.items():
            on = i2 == iid
            iit["lit"].set_opacity(1.0 if on else 0.0)
            for m in iit["texts"]:
                m.set_opacity(1.0 if on else 0.4)
        for eid, eit in self.ev.items():
            eit["lit"].set_opacity(1.0 if eid == iid else 0.0)
            for mm in eit.get("texts", ()):
                mm.set_opacity(1.0 if eid == iid else 0.4)

    def focus_src(self, sid: str):
        for s2, s_ in self.src.items():
            on = s2 == sid
            s_["lit"].set_opacity(1.0 if on else 0.0)
            for m in s_["texts"]:
                m.set_opacity(1.0 if on else 0.4)
        for iid, iit in self.item.items():
            related = ITEM_BY_ID[iid][1] == sid
            for m in iit["texts"]:
                m.set_opacity(1.0 if related else 0.4)
            iit["lit"].set_opacity(1.0 if related else 0.0)

    def clear_focus(self):
        for table in (self.src, self.item):
            for rid, r_ in table.items():
                r_["lit"].set_opacity(0.0)
                for m in r_["texts"]:
                    m.set_opacity(1.0)
        for eid, eit in self.ev.items():
            eit["lit"].set_opacity(0.0)


def ingest_scene(t, x: float, y: float) -> tuple[Group, Ingestion]:
    ing = Ingestion(t, x, y)
    return ing.group, ing
