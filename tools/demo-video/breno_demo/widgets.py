"""The app shell: browser window chrome, sidebar, and shared primitives.

Coordinates are computed from the mockup's own CSS (dashboard-preview.css).
Colours resolve against the theme passed to each builder (palette.Theme).
"""
from __future__ import annotations

import numpy as np
from manim import VGroup, VMobject

from breno_demo import data
from breno_demo.geom import GH, GW, mrgb, place, px, rounded_rect, rect, v
from breno_demo.geom import PX
from breno_demo.images import logo_mob, radial_glow, soft_shadow, ramp_mobj
from breno_demo.icons import icon
from breno_demo.typekit import T, apply_tracking

CHROME_H = 42.0

# main column
MAIN_X = 264.0
MAIN_W = GW - MAIN_X                                        # 1656
PAGE_W = 900.0
PAGE_X = MAIN_X + (MAIN_W - PAGE_W) / 2.0                   # 642
PAGE_IN = 28.0
PBODY_X = PAGE_X + PAGE_IN                                  # 670
PBODY_W = PAGE_W - 2 * PAGE_IN                              # 844
GRID_H = 440.0
GAP14 = 14.0                        # --gap between cards and rows
HEADER_Y = CHROME_H + 22.0          # .dp-page padding-top 22 → title top y=64
H3_H = 22 * 1.2                     # .dp-header h3 box height (lh 1.2)
ASKBAR_Y = HEADER_Y + H3_H + 14.0   # 104.4
ASK_H = 44.0                        # .dp-ask: 6 + 32 + 6
STATS_Y = ASKBAR_Y + ASK_H + 14.0   # 162.4
STAT_H = 84.0
CHARTS_Y = STATS_Y + STAT_H + 14.0  # 260.4
ROW1_H = 206.0                      # ring card is the tallest in row 1
ROW2_Y = CHARTS_Y + ROW1_H + 14.0   # 480.4
ROW2_H = 194.0                      # bars card tallest in row 2
COL_W = (PBODY_W - 2 * GAP14) / 3.0                # 272
SPAN2_W = 2 * COL_W + GAP14                        # 558
STATS_GAP = 10.0
STAT_W = (PBODY_W - 2 * STATS_GAP) / 3.0           # 274.67

BORDER = "border-default"
BORDER_HOVER = "border-hover"

AURORA_STOPS = [(0.917, 0.345, 0.047, 1.0), (0.961, 0.612, 0.067, 1.0), (0.545, 0.361, 0.965, 1.0)]


def a(theme, name):
    return theme.rgb(name)


def mixed(theme, name, pct):
    r, g, b, _ = theme.rgb(name)
    return (r, g, b, pct / 100.0)


def icon_hold(name, box, color, stroke=1.75, opacity=1.0):
    """An icon centred in a fixed `box` px square (CSS icon box)."""
    return icon(name, box, color, stroke, opacity)


# --- primitives ---------------------------------------------------------------


def pill(theme, label, *, icon_name=None, icon_size=11, size=11.0, weight="MEDIUM", color=None, y=0):
    col = color if color is not None else a(theme, "text-secondary")
    icz = icon_size if icon_name else 0
    t = T(label, size, weight=weight, color=col)
    w = 2 * 8 + t.width / px(1) + (icz + 5 if icon_name else 0)
    bg = rounded_rect(w, 20, 10, fill=a(theme, "bg-surface-subtle"), stroke=mixed(theme, "text-primary", 12))
    place(bg, 0, 10, ax="l", ay="c")   # build-space origin: left edge x=0, centre y=10
    x = 8
    g = VGroup(bg)
    if icon_name:
        icb = icon(icon_name, icon_size, color=col)
        place(icb, x, y + 10, ay="c")
        g.add(icb)
        x += icz + 5
    place(t, x, y + 10, ay="c")
    g.add(t)
    return g, w


def pill_at(theme, label, x, y, **kw):
    g, w = pill(theme, label, **kw)
    # pill() builds at x=0; shift into place
    g.shift(v(x, y) - v(0, 0))
    return g, x + w


def ink_button(theme, label, *, x, y, h=32, icon_name=None, icon_size=14, size=12, chevron=False):
    labelcol = a(theme, "action-primary-text")
    t = T(label, size, weight="MEDIUM", color=labelcol)
    w = 2 * 14 + t.width / px(1)
    adv = 0
    icx = 14
    if icon_name:
        w += icon_size + 8
        icx = 14
        t._x0 = 0
    if chevron:
        w += 6 + 13
    bg = rounded_rect(w, h, 10, fill=a(theme, "action-primary"))
    place(bg, x, y, ax="l", ay="t")
    inner_x = x + icx
    g = VGroup(bg)
    if icon_name:
        icb = icon(icon_name, icon_size, color=labelcol)
        place(icb, inner_x, y + h / 2, ay="c")
        g.add(icb)
        inner_x += icon_size + 8
    place(t, inner_x, y + h / 2, ay="c")
    g.add(t)
    tx = inner_x + t.width / px(1) + 6
    if chevron:
        ch = icon("chevron-down", 13, color=labelcol)
        place(ch, tx, y + h / 2, ay="c")
        g.add(ch)
    return g, x + w


def ghost_button(theme, label, *, x, y, h=32, icon_name=None, icon_size=14, size=12, loading=False, danger=False):
    """Secondary pill button (surface fill + border). Returns (group, next_x)."""
    col = a(theme, "danger") if danger else a(theme, "text-primary")
    t = T(label, size, weight="MEDIUM", color=col)
    w = 2 * 14 + t.width / px(1) + (icon_size + 8 if icon_name else 0)
    bg = rounded_rect(w, h, h / 2, fill=a(theme, "bg-surface"), stroke=a(theme, BORDER))
    place(bg, x, y, ax="l", ay="t")
    g = VGroup(bg)
    cur = x + 14
    if icon_name:
        icb = icon(icon_name, icon_size, color=col)
        place(icb, cur, y + h / 2, ay="c")
        g.add(icb)
        cur += icon_size + 8
    place(t, cur, y + h / 2, ay="c")
    g.add(t)
    return g, x + w


def chip_item(theme, label, *, count=None, x, y, active=False, size=12.5, h=26):
    col_text = a(theme, "action-primary-text") if active else a(theme, "text-secondary")
    col_cnt = a(theme, "action-primary-text") if active else a(theme, "text-muted") if not active else col_text
    txt = T(label, size, weight="MEDIUM" if active else "NORMAL", color=col_text)
    cnt = T(str(count), 11, color=a(theme, "action-primary-text") if active else a(theme, "text-muted")) if count is not None else None
    w = 20 + txt.width / px(1) + (6 + cnt.width / px(1) if cnt else 0)
    bg = rounded_rect(w, h, 13, fill=a(theme, "action-primary") if active else None, stroke=None if active else a(theme, BORDER))
    place(bg, x, y, ax="l", ay="t")
    place(txt, x + 10, y + h / 2, ay="c")
    g = VGroup(bg, txt)
    nx = x + 10 + txt.width / px(1) + 6
    if cnt:
        place(cnt, nx, y + h / 2, ay="c")
        g.add(cnt)
        nx += cnt.width / px(1)
    return g, nx + 8


def hstack(mobs, gap: float, y_center: float, x_start: float) -> tuple[VGroup, float]:
    """Left-to-right stack of vgroups at a virtual baseline center."""
    g = VGroup()
    x = x_start
    for m in mobs:
        m.move_to(v(x + m.width / px(1) / 2, y_center))
        g.add(m)
        x += m.width / px(1) + gap
    return g, x


def row_right(theme, y_center, mobs, gap=8.0, right=PBODY_X + PBODY_W):
    """Flush-right row of horizontal mobjects at a virtual y centre."""
    x = right
    out = VGroup()
    for m in reversed(mobs):
        w = m.width / px(1)
        x -= w
        m.move_to(v(x + w / 2, y_center))
        out.add(m)
        x -= gap
    return out


# --- window chrome ------------------------------------------------------------


def window_shadow() -> VMobject:
    # CSS: 0 30px 80px -30px rgba(9,9,11,.35) — heavier below than above.
    s = soft_shadow(GW, GH, 16, 34, 0.36, spread=22, ramp=(0.35, 1.0))
    s.shift(np.array([0.0, -22 * PX, 0.0]))   # viewport down 22 css px
    return s


def window_backdrop(theme) -> VMobject:
    """Full-window canvas fill; sits right above the shadow so the shadow only
    peeks around the rounded rim exactly like the real window."""
    return rounded_rect(GW, GH, 16, fill=a(theme, "bg-canvas"))


def titlebar(theme, url: str, sample_chip: bool = True) -> VGroup:
    g = VGroup()
    bar = rounded_rect(GW, CHROME_H + 16, 16, fill=a(theme, "bg-surface"))
    place(bar, 0, 0, ax="l", ay="t")
    g.add(bar)
    strip = rect(GW, 16, fill=a(theme, "bg-surface"))
    place(strip, 0, CHROME_H, ax="l", ay="t")
    g.add(strip)
    for i in range(3):
        d = rounded_rect(10, 10, 5, fill=mixed(theme, "text-primary", 26))
        d.move_to(v(15 + 16 * i + 5, 21))
        g.add(d)
    pill_w = 360.0
    pillb = rounded_rect(pill_w, 26, 13, fill=a(theme, "bg-surface-subtle"))
    place(pillb, GW / 2, 21, ax="c", ay="c")
    g.add(pillb)
    sicon = icon("search", 12, color=a(theme, "text-secondary"))
    urltxt = T(url, 11.5, color=a(theme, "text-secondary"))
    inner = sicon.width / px(1) + 8 + urltxt.width / px(1)
    sx = GW / 2 - inner / 2
    place(sicon, sx, 21, ay="c")
    place(urltxt, sx + sicon.width / px(1) + 8, 21, ay="c")
    g.add(sicon, urltxt)
    if sample_chip:
        label = T("Sample data", 10.5, color=a(theme, "text-muted"))
        chip = rounded_rect(label.width / px(1) + 16, 21, 10.5, fill=None, stroke=mixed(theme, "text-primary", 26), stroke_dash=2)
        place(chip, GW - 16, 21, ax="r", ay="c")
        label.move_to(chip.get_center())
        g.add(chip)
        g.add(label)
    line = rect(GW, 1, fill=mixed(theme, "text-primary", 12))
    place(line, 0, CHROME_H - 1, ax="l", ay="t")
    g.add(line)
    # erase the strip overlap: a full-width border line under the bar already
    # sits at CHROME_H-1; the strip below it stays canvas-clean.
    return g


# --- sidebar ---------------------------------------------------------------


class Sidebar:
    W = 264.0
    PANEL_X, PANEL_Y = 12.0, CHROME_H + 12          # 12, 54
    PANEL_W = 240.0
    PANEL_H = GH - PANEL_Y - 12                      # 1014, bottom pad 12
    X0 = 28.0                                        # scroll content left
    ROW_W = 208.0
    NAV_ICON_X = 44.0
    NAV_TEXT_X = 71.0

    items = [
        ("home", "house", "Home"),
        ("knowledge", "library", "Knowledge"),
        ("sources", "hash", "Sources"),
        ("memory", "brain", "Memory"),
        ("connect", "cable", "Connect AI"),
        ("export", "package-open", "Export"),
    ]

    def __init__(self, theme, active="home", chats=("Pricing migration next steps", "Onboarding review prep")):
        t = theme
        self.theme = t
        self.anchors: dict[str, tuple[float, float]] = {}
        from manim import Group

        g = Group()

        panel = rounded_rect(self.PANEL_W, self.PANEL_H, 20, fill=a(t, "bg-surface"))
        place(panel, self.PANEL_X, self.PANEL_Y, ax="l", ay="t")
        g.add(panel)
        outline = rounded_rect(
            self.PANEL_W, self.PANEL_H, 20, fill=None, stroke=mixed(t, "text-primary", 18), stroke_width=1.5
        )
        place(outline, self.PANEL_X, self.PANEL_Y, ax="l", ay="t")
        g.add(outline)
        from manim import Group

        aur = Group()
        warm = radial_glow(150, 60, mixed(t, "aurora-warm", 100))
        violet = radial_glow(150, 60, mixed(t, "aurora-violet", 100))
        warm.move_to(v(self.PANEL_X + 0.12 * self.PANEL_W, self.PANEL_Y + 6))
        violet.move_to(v(self.PANEL_X + 0.9 * self.PANEL_W, self.PANEL_Y + 6))
        aur.add(warm, violet)
        g.add(aur)

        # logo row: .dp-side-head padding 16 12 4 → y0 = 54+16 = 70
        logo_y = self.PANEL_Y + 16
        logo = logo_mob(30, dark=t.is_dark)
        place(logo, self.X0, logo_y)
        g.add(logo)
        word = T("Breno", 21.6, font="Inter Tight", weight="SEMIBOLD", color=a(t, "text-primary"))
        apply_tracking(word, -0.045 * 21.6)
        place(word, self.X0 + 36, logo_y + 15, ay="c")
        g.add(word)

        # workspace switcher: .dp-ws margin-top 12 → y = 70+30+12 = 112, h 48 (pad 4 + 40)
        yw = logo_y + 42
        sw = rounded_rect(216, 48, 12, fill=a(t, "bg-surface-subtle"))
        place(sw, self.PANEL_X + 12, yw, ax="l", ay="t")
        g.add(sw)
        av = rounded_rect(32, 32, 9, fill=a(t, "action-primary"))
        place(av, 32, yw + 8)
        avtxt = T("M", 14, weight="SEMIBOLD", color=a(t, "action-primary-text"))
        avtxt.move_to(av.get_center())
        g.add(av, avtxt)
        wname = T(data.WORKSPACE, 13, weight="MEDIUM", color=a(t, "text-primary"))
        wmail = T(data.WORKSPACE_EMAIL, 11, color=a(t, "text-secondary"))
        place(wname, 74, yw + 8 + 2)
        place(wmail, 74, yw + 8 + 16 + 6)
        g.add(wname, wmail)
        chev = icon("chevrons-up-down", 14, color=a(t, "text-secondary"))
        place(chev, 194, yw + 24, ax="c", ay="c")
        g.add(chev)
        coll = icon("panel-left", 15, color=a(t, "text-secondary"))
        place(coll, 220, yw + 24, ax="c", ay="c")
        g.add(coll)
        self.anchors["workspace"] = (32, yw + 24)
        self.anchors["collapse"] = (220, yw + 24)

        # chats label: margin 16 0 4 → y = 112+48+16 = 176 (text y + 11.5/2)
        yl = yw + 48 + 16
        lab = T("Chats", 11.5, weight="MEDIUM", color=a(t, "text-secondary"))
        place(lab, 40, yl)
        g.add(lab)
        ync = yl + 17
        pen = icon("pencil-line", 15, color=a(t, "text-primary"))
        ncl = T("New Chat", 13, weight="MEDIUM", color=a(t, "text-primary"))
        place(pen, self.NAV_ICON_X, ync + 17, ax="c", ay="c")
        place(ncl, self.NAV_TEXT_X, ync + 17, ay="c")
        g.add(pen, ncl)
        self.anchors["new_chat"] = (28, ync + 17)

        yc = ync + 42
        for chat in chats:
            ctxt = T(chat, 13, color=a(t, "text-secondary"))
            place(ctxt, self.NAV_TEXT_X, yc + 17, ay="c")
            g.add(ctxt)
            yc += 34

        ynav = yc + 8
        for idx, (key, icname, label) in enumerate(self.items):
            ry = ynav + idx * 38
            active_i = key == active
            col = a(t, "action-primary-text") if active_i else a(t, "text-primary")
            if active_i:
                rowbg = rounded_rect(self.ROW_W, 34, 9, fill=a(t, "action-primary"))
                place(rowbg, self.X0, ry, ax="l", ay="t")
                g.add(rowbg)
            ic = icon(icname, 15, color=col)
            ltxt = T(label, 13, weight="MEDIUM" if active_i else "NORMAL", color=col)
            place(ic, self.NAV_ICON_X, ry + 17, ax="c", ay="c")
            place(ltxt, self.NAV_TEXT_X, ry + 17, ay="c")
            g.add(ic, ltxt)
            self.anchors[key] = (self.X0 + 8, ry + 17)
            if key == "connect":
                bw, bh = 38, 20
                grad = ramp_mobj(AURORA_STOPS, bw, bh, horizontal=True)
                bx = self.NAV_TEXT_X + 108
                place(grad, bx, ry + 7, ax="l", ay="t")
                inner = rounded_rect(bw - 2, bh - 2, bh / 2 - 1, fill=a(t, "bg-surface"))
                place(inner, bx + 1, ry + 8, ax="l", ay="t")
                badge = T("New", 10, weight="MEDIUM", color=a(t, "text-primary"))
                badge.move_to(grad.get_center())
                g.add(grad, inner, badge)

        # footer: avatar row 32px at y=1020; credits card 62px above (gap 8)
        yfoot = GH - 12 - 16 - 32                       # 1020
        ccard_y = yfoot - 8 - 62                        # 950
        ccard = rounded_rect(208, 62, 12, fill=a(t, "bg-surface-subtle"), stroke=a(t, BORDER))
        place(ccard, self.X0, ccard_y, ax="l", ay="t")
        g.add(ccard)
        cl = T("Credits", 11, color=a(t, "text-secondary"))
        plan = T("Choose plan", 11, weight="MEDIUM", color=a(t, "text-primary"))
        zapic = icon("zap", 12, color=a(t, "text-primary"))
        place(cl, 40, ccard_y + 10)
        place(plan, 224 - plan.width / px(1), ccard_y + 10)
        place(zapic, 224 - plan.width / px(1) - 6 - 12, ccard_y + 10, ax="c", ay="c")
        g.add(cl, zapic, plan)
        cv = T(f"{data.CREDITS:,}", 16, weight="SEMIBOLD", color=a(t, "action-primary"))
        cvv = T(f"≈ {data.CREDITS_DOLLARS}", 11, color=a(t, "text-secondary"))
        place(cv, 40, ccard_y + 25 + 16)
        place(cvv, 40 + cv.width / px(1) + 6, ccard_y + 25 + 18)
        g.add(cv, cvv)
        self.anchors["credits"] = (self.X0 + 8, ccard_y + 31)

        sign = T("Signed in", 11.5, color=a(t, "text-secondary"))
        place(sign, 32, yfoot + 16, ay="c")
        g.add(sign)
        bell = icon("bell", 16, color=a(t, "text-secondary"))
        togl = icon("moon" if not t.is_dark else "sun", 15, color=a(t, "text-secondary"))
        place(bell, 136, yfoot + 16, ax="c", ay="c")
        place(togl, 172, yfoot + 16, ax="c", ay="c")
        g.add(bell, togl)
        self.anchors["theme_toggle"] = (172, yfoot + 16)
        avr = rounded_rect(32, 32, 16, fill=a(t, "action-primary"))
        place(avr, 192, yfoot, ax="l", ay="t")
        avrt = T(data.USER_INITIAL, 11.5, weight="MEDIUM", color=a(t, "action-primary-text"))
        avrt.move_to(avr.get_center())
        g.add(avr, avrt)
        self.anchors["avatar"] = (208, yfoot + 16)

        self.group = g

    def as_group(self) -> VGroup:
        return self.group


# --- shared page bits --------------------------------------------------------


def page_head_title(theme, title: str, y=HEADER_Y):
    h = T(title, 22, weight="MEDIUM", color=a(theme, "text-primary"))
    apply_tracking(h, -0.02 * 22)
    place(h, PAGE_X + PAGE_IN, y, ax="l", ay="t")
    return h


def page_card(theme, x, y, w, h, radius=14, fill="bg-surface", shadow=True):
    from manim import Group

    g = Group()
    if shadow:
        g.add(card_shadow(theme, w, h, x, y, radius))
    g.add(rounded_rect(w, h, radius, fill=a(theme, fill), stroke=a(theme, BORDER)))
    # position the card at exact coords
    g[-1].move_to(v(x + w / 2, y + h / 2))
    return g


def card_shadow(theme, w, h, x, y, radius, blur=8, alpha=0.08):
    s = soft_shadow(w, h, radius, blur, alpha)
    s.move_to(v(x + w / 2, y + h / 2 + 2))
    return s


def search_box(theme, *, w=300, h=36, placeholder="Search knowledge", x, y):
    t = theme
    g = VGroup()
    box = rounded_rect(w, h, h / 2, fill=a(t, "bg-surface"), stroke=a(t, BORDER))
    place(box, x, y, ax="l", ay="t")
    g.add(box)
    icb = icon("search", 14, color=a(t, "text-secondary"))
    place(icb, x + 14, y + h / 2, ax="c", ay="c")
    ph = T(placeholder, 13, color=a(t, "text-muted"))
    place(ph, x + 14 + 14 + 8, y + h / 2, ay="c")
    g.add(icb, ph)
    return g
