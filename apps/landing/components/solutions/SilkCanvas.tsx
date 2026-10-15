'use client';

import { useEffect, useRef } from 'react';

import { grainTile, readPalette, rgba, type Palette, type Rgb } from '@/lib/ribbon-palette';

/**
 * The two moving gradient backgrounds on /solutions.
 *
 * Built the way the footer's water is: soft radial glows that fall off to
 * transparent, never a filled shape, so there is no outline or colour edge
 * anywhere. Every colour is a translucent pastel of the footer's hues (rose,
 * lilac, lavender, peach, amber) with a touch of sun and sky blue. Where glows
 * overlap they mix into a third colour.
 *
 * `silk` (the hero): three rows of glows laid along rising lines. A wave
 * travels along each row, lifting the glows in turn, and each row's colours
 * slide through it over time, so the colour flows as the wave moves. The whole
 * field is dissolved toward the page above, below and at the left, so it never
 * ends on a line.
 *
 * `dune` (the figures band): the same glows low and wide, dissolved at the top
 * and bottom (the band's own background does the same, see solutions.css).
 *
 * Drawn at one device pixel per CSS pixel on purpose: the surfaces are soft,
 * and a quarter of the pixels is a quarter of the work. Colours come from the
 * tokens and follow the theme; nothing runs off screen, in a hidden tab, or
 * under reduced motion (one still frame).
 */

export const SilkCanvas: React.FC<{ mode: 'silk' | 'dune'; className?: string }> = ({ mode, className }) => {
  const ref = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    const canvas = ref.current;
    const host = canvas?.parentElement;
    const ctx = canvas?.getContext('2d');
    if (!canvas || !host || !ctx) return;

    const calm = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    let w = 0;
    let h = 0;
    let pal: Palette;
    let running = false;
    let visible = true;
    let raf = 0;
    const t0 = performance.now();

    // ---- shared: a row of soft glows along a wave -------------------------------
    // The same idea as the footer's water: radial glows that fall off to
    // transparent, never a filled shape, so there is no outline anywhere to see.
    // A row is a string of glows laid along a rising line; each is lifted by a
    // wave that travels along the row, and takes its colour from a palette run
    // that slides through the row over time, so the colour flows as the wave moves.
    type Row = { y0: number; slope: number; k: number; sp: number; amp: number; n: number; r: number; a: number; drift: number; run: Rgb[]; tight?: boolean };
    const lerp = (a: Rgb, b: Rgb, f: number): Rgb => [a[0] + (b[0] - a[0]) * f, a[1] + (b[1] - a[1]) * f, a[2] + (b[2] - a[2]) * f];
    const glows = (t: number, rows: Row[], scroll: number) => {
      rows.forEach((R, ri) => {
        for (let i = 0; i < R.n; i++) {
          const u = i / (R.n - 1);
          const x = w * (-0.1 + 1.2 * u);
          const y = h * (R.y0 - R.slope * u) + Math.sin(u * R.k - t * R.sp) * h * R.amp + scroll * (0.05 + ri * 0.04);
          // where this glow sits in the palette run, drifting with time
          const pos = (((u * (R.run.length - 1) + t * R.drift) % R.run.length) + R.run.length) % R.run.length;
          const lo = Math.floor(pos);
          const c = lerp(R.run[lo % R.run.length], R.run[(lo + 1) % R.run.length], pos - lo);
          const r = (R.tight ? Math.max(w * 0.07, h * 0.15) : Math.max(w * 0.13, h * 0.24)) * R.r * (1 + 0.18 * Math.sin(u * 7 - t * 0.7 + ri));
          const g = ctx.createRadialGradient(x, y, 0, x, y, r);
          const a = Math.min(1, R.a * pal.gain);
          g.addColorStop(0, rgba(c, a));
          g.addColorStop(0.45, rgba(c, a * 0.5));
          g.addColorStop(0.75, rgba(c, a * 0.14));
          g.addColorStop(1, rgba(c, 0));
          ctx.fillStyle = g;
          ctx.fillRect(x - r, y - r, r * 2, r * 2);
        }
      });
    };

    // dissolve toward the page on every side the cloth could otherwise end on
    const dissolve = (top: number, solidFrom: number, solidTo: number, bottom: number, left: number) => {
      ctx.globalCompositeOperation = 'destination-in';
      const v = ctx.createLinearGradient(0, h * top, 0, h * bottom);
      v.addColorStop(0, 'rgba(0,0,0,0)');
      v.addColorStop(solidFrom, 'rgba(0,0,0,1)');
      v.addColorStop(solidTo, 'rgba(0,0,0,1)');
      v.addColorStop(1, 'rgba(0,0,0,0)');
      ctx.fillStyle = v;
      ctx.fillRect(0, 0, w, h);
      if (left > 0) {
        const hz = ctx.createLinearGradient(0, 0, w * left, 0);
        hz.addColorStop(0, 'rgba(0,0,0,0)');
        hz.addColorStop(1, 'rgba(0,0,0,1)');
        ctx.fillStyle = hz;
        ctx.fillRect(0, 0, w, h);
      }
      ctx.globalCompositeOperation = 'source-over';
    };

    // ---- the silk -----------------------------------------------------------
    const silk = (t: number, scroll: number) => {
      const p = pal;
      // tight strings of glows, so each row reads as a ribbon with a soft edge and a visible wave
      glows(
        t,
        [
          { y0: 0.8, slope: 0.46, k: 5, sp: 0.9, amp: 0.09, n: 30, r: 1, a: 0.7, tight: true, drift: 0.12, run: [p.peach, p.sun, p.rose, p.sky, p.lilac, p.lavender, p.sun] },
          { y0: 0.6, slope: 0.38, k: 6.5, sp: -0.7, amp: 0.07, n: 26, r: 0.72, a: 0.6, tight: true, drift: -0.09, run: [p.lavender, p.sky, p.lilac, p.rose, p.peach] },
          { y0: 0.97, slope: 0.22, k: 4, sp: 0.6, amp: 0.06, n: 24, r: 1.05, a: 0.62, tight: true, drift: 0.07, run: [p.sun, p.peach, p.rose, p.lilac, p.sky] },
        ],
        scroll,
      );
      dissolve(0.05, 0.22, 0.8, 1, 0.06);
    };

    // ---- the dune -----------------------------------------------------------
    const dune = (t: number) => {
      const p = pal;
      glows(
        t,
        [
          { y0: 0.74, slope: 0.06, k: 4, sp: 0.5, amp: 0.05, n: 14, r: 1.15, a: 0.62, drift: 0.1, run: [p.lavender, p.rose, p.peach, p.sun, p.sky, p.lilac] },
          { y0: 0.94, slope: -0.04, k: 5.4, sp: -0.45, amp: 0.04, n: 12, r: 1.2, a: 0.54, drift: -0.08, run: [p.peach, p.lilac, p.sky, p.rose, p.sun] },
        ],
        0,
      );
      dissolve(0.1, 0.34, 0.6, 1, 0);
    };

    const draw = (t: number) => {
      ctx.setTransform(1, 0, 0, 1, 0, 0);
      ctx.clearRect(0, 0, w, h);
      const r = host.getBoundingClientRect();
      const scroll = Math.max(-1, Math.min(1, -r.top / Math.max(1, r.height))) * h * 0.5;
      if (mode === 'silk') silk(t, scroll);
      else dune(t);
      const pat = ctx.createPattern(grainTile(), 'repeat');
      if (pat) {
        ctx.globalCompositeOperation = 'source-atop';
        ctx.fillStyle = pat;
        ctx.fillRect(0, 0, w, h);
        ctx.globalCompositeOperation = 'source-over';
      }
    };

    const resize = () => {
      const r = host.getBoundingClientRect();
      w = Math.max(1, Math.round(r.width));
      h = Math.max(1, Math.round(r.height));
      canvas.width = w;
      canvas.height = h;
      draw((performance.now() - t0) / 1000);
    };
    const loop = (now: number) => {
      draw((now - t0) / 1000);
      raf = requestAnimationFrame(loop);
    };
    const start = () => {
      if (running || calm || !visible || document.hidden) return;
      running = true;
      raf = requestAnimationFrame(loop);
    };
    const stop = () => {
      running = false;
      cancelAnimationFrame(raf);
    };

    pal = readPalette(canvas);
    resize();
    const ro = new ResizeObserver(resize);
    ro.observe(host);
    const io = new IntersectionObserver(([e]) => {
      visible = e.isIntersecting;
      if (visible) start();
      else stop();
    });
    io.observe(host);
    const onVis = () => (document.hidden ? stop() : start());
    document.addEventListener('visibilitychange', onVis);
    const mo = new MutationObserver(() => {
      pal = readPalette(canvas);
      if (!running) draw((performance.now() - t0) / 1000);
    });
    mo.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme', 'class'] });
    start();

    return () => {
      stop();
      ro.disconnect();
      io.disconnect();
      mo.disconnect();
      document.removeEventListener('visibilitychange', onVis);
    };
  }, [mode]);

  return <canvas ref={ref} className={className ?? `sl-silk sl-silk--${mode}`} aria-hidden="true" />;
};

export default SilkCanvas;
