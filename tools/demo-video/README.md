# Breno demo video

Fully animated Manim (Python) demo of the Breno platform: every public feature
demonstrated with a pixel-faithful, pure-vector recreation of the UI (no
screenshots of any kind — everything is drawn with Manim + PIL textures).

- **Design tokens** come straight from `packages/design-tokens/tokens.css`
  (parsed at build time by `breno_demo/palette.py`), both light and dark.
- **Geometry** is computed from the landing mockup's CSS
  (`apps/landing/components/landing/dashboard/dashboard-preview.css` and the
  sibling preview screens), measured in CSS pixels and mapped 1:1 to the
  1920x1080 frame.
- **Voiceover** is synthetic (edge-tts, en-US-Aria) with real word-boundary
  timings; captions are animated karaoke-style in sync with the audio.
- Hidden MVP areas (agents, routines, workflows, skills, teach, artifacts,
  brands) are intentionally never shown.

## Layout

```
breno_demo/
  palette.py    tokens.css parser (LIGHT/DARK themes)
  geom.py       CSS-px coordinate bridge, rounded_rect, stroke widths, PIL→Manim image bridge
  typekit.py    Inter/Inter Tight text at true CSS sizes
  icons.py      lucide icon set (SVG → Manim) from icons.json
  images.py     PIL texture builder: aurora, glows, hairline grid, shadows
  charts.py     the four Home charts exactly as charts.tsx draws them
  screens.py    Home page + full window shell
  widgets.py    titlebar, sidebar, page furniture
  framework.py  BaseScene: narration clock, sound offsets, karaoke captions
  captions.py   bottom caption chip
  narration.py  the script (one cue list per act)
  tts.py        edge-tts synthesis + word timings (cached)
  fx.py         cursor, spotlight, toasts, click pulses, typewriter
  scenes/act1..act10.py
  render.py     orchestrator (TTS → render → concat)
```

## Build

```powershell
python -m venv C:\Users\im_ad\AppData\Local\Temp\opencode\demo-venv
& C:\Users\im_ad\AppData\Local\Temp\opencode\demo-venv\Scripts\python.exe -m pip install -r requirements.txt

# narration first (needs network access for edge-tts)
& ...python.exe -m breno_demo.tts

# all acts at 1080p
& ...python.exe -m breno_demo.render

# one act, quick preview size
& ...python.exe -m breno_demo.render --scene act1 --res 960,540
```

Output lands in `media/videos/<h>p<fps>/<Act>.mp4`; the concatenated deliverable
is `out/breno-demo.mp4`.

Single-scene visual checks during development:

```
& ...python.exe -m breno_demo.preview breno_demo.scenes.act1.Act1 960,540
```

Acts are stitched in order by `render.py`; each act file starts with the shared
window shell so cuts land on identical chrome between scenes.
