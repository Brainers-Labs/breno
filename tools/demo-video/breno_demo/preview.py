"""Preview helper: render a scene class directly at low res for visual checks.

Usage:  python -m breno_demo.preview breno_demo._smoke.Smoke  (from tools/demo-video)
"""
from __future__ import annotations

import sys

from manim import config


def main() -> None:
    args = sys.argv[1:]
    if "--fps" in args:
        i = args.index("--fps")
        fps = int(args[i + 1])
        del args[i:i + 2]
    else:
        fps = 30
    target = args[0]
    config.media_dir = "media"
    config.frame_rate = fps
    size = args[1] if len(args) > 1 else "960,540"
    w, h = (int(x) for x in size.split(","))
    config.pixel_width, config.pixel_height = w, h
    gzip = config.gzipped = False  # noqa: F841
    module_path, cls_name = target.rsplit(".", 1)
    import importlib

    mod = importlib.import_module(module_path)
    scene_cls = getattr(mod, cls_name)
    scene_cls().render()
    print(f"PREVIEW-OK {config.output_file}")


if __name__ == "__main__":
    main()
