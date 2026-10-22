"""Breno demo video — design tokens.

Single source of truth for every colour: packages/design-tokens/tokens.css.
Parsed at import so the video can never drift from the app's palette.
"""
from __future__ import annotations

import functools
import re
from pathlib import Path

_REPO = Path(__file__).resolve().parents[3]
TOKENS_CSS = _REPO / "packages" / "design-tokens" / "tokens.css"

# --- CSS value parsing ------------------------------------------------------


def _parse_blocks(css: str) -> dict[str, dict[str, str]]:
    """Return {'light': {name: value}, 'dark': {...}} from the tokens file."""
    light: dict[str, str] = {}
    dark: dict[str, str] = {}
    # split on block openings: '{...}' preceded by a selector
    for match in re.finditer(r"([^{}]+)\{([^{}]*)\}", css):
        selectors, body = match.group(1), match.group(2)
        sel = re.sub(r"/\*.*?\*/", "", selectors, flags=re.S).strip()
        vars_ = {}
        for line in body.split("\n"):
            line = re.sub(r"/\*.*?\*/", "", line)
            m = re.match(r"\s*(--[\w-]+)\s*:\s*([^;]+);", line)
            if m:
                vars_[m.group(1)] = m.group(2).strip()
        if not vars_:
            continue
        is_dark = 'data-theme="dark"' in sel or "data-theme='dark'" in sel
        if any(s.startswith(":root") or "html" in s or 'data-theme="light"' in sel for s in sel.split(",")) or not is_dark and ("--bg-canvas" in vars_ or "--chart-1" in vars_):
            if not is_dark:
                light.update(vars_)
        if is_dark:
            dark.update(vars_)
    return {"light": light, "dark": dark}


@functools.lru_cache(maxsize=1)
def _blocks() -> dict[str, dict[str, str]]:
    css = TOKENS_CSS.read_text(encoding="utf-8")
    blocks = _parse_blocks(css)
    # Dark inherits any token the dark section doesn't redefine.
    merged_dark = dict(blocks["light"])
    merged_dark.update(blocks["dark"])
    return {"light": blocks["light"], "dark": merged_dark}


def _hex_to_rgba(s: str) -> tuple[float, float, float, float]:
    s = s.strip()
    if s.startswith("#"):
        h = s.lstrip("#")
        if len(h) == 3:
            h = "".join(c * 2 for c in h)
        if len(h) == 8:
            r, g, b, a = (int(h[i : i + 2], 16) for i in (0, 2, 4, 6))
            return r / 255, g / 255, b / 255, a / 255
        r, g, b = (int(h[i : i + 2], 16) for i in (0, 2, 4))
        return r / 255, g / 255, b / 255, 1.0
    if s.startswith("rgba"):  # rgba(234, 88, 12, 0.22)
        nums = [float(x) for x in re.findall(r"[0-9.]+", s)]
        return nums[0] / 255, nums[1] / 255, nums[2] / 255, nums[3]
    if s.startswith("rgb"):
        nums = [float(x) for x in re.findall(r"[0-9.]+", s)]
        return nums[0] / 255, nums[1] / 255, nums[2] / 255, 1.0
    raise ValueError(f"unhandled colour {s!r}")


def rgba(t: tuple[float, float, float, float], alpha: float | None = None) -> tuple[float, float, float, float]:
    r, g, b, a = t
    return r, g, b, a if alpha is None else alpha


# --- the token map -----------------------------------------------------------

RAW_LIGHT = _blocks()["light"]
RAW_DARK = _blocks()["dark"]


class Theme:
    """Resolved palette for one mode."""

    def __init__(self, mode: str):
        self.mode = mode
        raw = RAW_LIGHT if mode == "light" else RAW_DARK
        self._raw = raw

    def _v(self, name: str) -> str:
        key = f"--{name}"
        if key not in self._raw:
            raise KeyError(f"token {key} missing in {self.mode} tokens; check packages/design-tokens/tokens.css")
        return self._raw[key].strip()

    def rgb(self, name: str) -> tuple[float, float, float, float]:
        """RGBA 0..1 tuple for a token value (hex, rgb, rgba)."""
        return _hex_to_rgba(self._v(name))

    def mix(self, name: str, pct: float, base_name: str = "text-primary") -> tuple[float, float, float, float]:
        """color-mix(in srgb, <name> pct%, transparent) — the app's alpha tints."""
        r, g, b, _ = self.rgb(name)
        alpha = pct / 100 if pct > 1 else pct
        return r, g, b, alpha

    @property
    def is_dark(self) -> bool:
        return self.mode == "dark"


LIGHT = Theme("light")
DARK = Theme("dark")

_ACTIVE: Theme = LIGHT


def current() -> Theme:
    return _ACTIVE


def use(theme: Theme) -> Theme:
    global _ACTIVE
    _ACTIVE = theme
    return theme


# Named shortcuts used all over the kit (resolve against Light/Dark explicitly
# where a widget is mode-agnostic).
def T(theme: Theme, name: str) -> tuple[float, float, float, float]:
    return theme.rgb(name)


def plain(name: str) -> tuple[float, float, float, float]:
    """Resolve a token against whichever theme is active — build-time only."""
    return current().rgb(name)


def manim_hex(t: tuple[float, float, float, float]) -> str:
    """#RRGGBB string for SVG files (alpha is applied on the Manim side)."""
    r, g, b, _ = t
    return "#{:02X}{:02X}{:02X}".format(*[int(round(c * 255)) for c in (r, g, b)])
