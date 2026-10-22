"""Captions: dark rounded chip at the bottom centre of the frame.

Text is Inter 20px (CSS scale: the demo frame is 1920x1080 css px).
Words wrap at ~64 css px-carried width over two lines. Words start dimmed
(opacity .35) and framework.say() lights each up at its true TTS timing
(karaoke). The chip is built around its final on-screen position directly.
"""
from __future__ import annotations

from manim import VGroup

from breno_demo.geom import px, v
from breno_demo.typekit import T

CAP_FONT = 20.0
CAP_PAD = (10.0, 18.0)          # px (vertical, horizontal)
CAP_GAP = 6.0                   # word gap
CAP_LINE_GAP = 3.0
CAP_BOTTOM = 48.0               # chip bottom above frame bottom
CAP_MAX_W = 820.0               # chip text max width
CHIP_OPACITY = 0.92
WORD_DIM = 0.35


def caption_group(words):
    """Build the full caption for a cue's word list [(start, end, word), ...]."""
    texts = []
    for w_start, w_end, word in words:
        _s, _e, _word = w_start, w_end, word
        t = T(word, CAP_FONT, weight="MEDIUM", color="#FFFFFF")
        texts.append(t)
    # wrap: greedy rows measuring token widths
    rows: list[list[int]] = []
    row_w = 0.0
    current: list[int] = []
    widths = [t.width / px(1) for t in texts]
    for i, w in enumerate(widths):
        extra = w if not current else w + CAP_GAP
        if current and row_w + extra > CAP_MAX_W:
            rows.append(current)
            current = [i]
            row_w = w
        else:
            current.append(i)
            row_w += extra
    if current:
        rows.append(current)

    # vertical metric from a token's css height (includes leading/ascenders)
    line_h = max(t.height / px(1) for t in texts) + CAP_LINE_GAP
    n_rows = len(rows)
    chip_w = max(sum(widths[i] for i in r) + CAP_GAP * (len(r) - 1) for r in rows) + 2 * CAP_PAD[1]
    chip_h = n_rows * line_h - CAP_LINE_GAP + 2 * CAP_PAD[0]

    g = VGroup()
    # chip background: dark rounded card, bottom centre of the 1920x1080 frame
    from breno_demo.geom import rounded_rect as rr

    chip = rr(chip_w, chip_h, 14, fill="#111114", stroke=None)
    chip.set_fill_opacity(CHIP_OPACITY)
    chip.set_stroke(width=0)
    chip.move_to(v(960, 1080 - CAP_BOTTOM - chip_h / 2))
    g.add(chip)

    cap = VGroup()
    cap.words = []
    chip_top = 1080 - CAP_BOTTOM - chip_h
    y_top = chip_top + CAP_PAD[0]
    for r, idxs in enumerate(rows):
        row_w = sum(widths[i] for i in idxs) + CAP_GAP * (len(idxs) - 1)
        x = 960 - row_w / 2
        yy = y_top + r * line_h
        for i in idxs:
            t = texts[i]
            t.set_opacity(WORD_DIM)
            t.move_to(v(x + widths[i] / 2, yy + t.height / px(1) / 2))
            x += widths[i] + CAP_GAP
            cap.add(t)
            w_start, w_end, word = words[i]
            cap.words.append((w_start, w_end, word, t))
    g.add(cap)
    g.words = cap.words
    return g
