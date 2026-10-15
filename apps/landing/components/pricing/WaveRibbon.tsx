'use client';

import { useEffect, useRef } from 'react';

import { grainTile, readPalette, rgba, type Palette, type Rgb } from '@/lib/ribbon-palette';

/**
 * The pricing hero's ribbon: a band of gradient that moves like a rope shaken
 * at one end.
 *
 * Why a canvas: the motion is a travelling wave, and a wave that changes the
 * band's shape cannot be made from CSS gradients sliding about. The band is
 * built from two edges whose offset is a sum of travelling sine waves; the
 * amplitude is the rope's: largest at the end being shaken, dying away along
 * its length, and pulsing as the shaking comes in bursts rather than at one
 * steady rate. The colour flows along the band separately (the gradient's stops
 * repeat and slide), so the pattern does not just ride on the shape.
 *
 * The band is drawn in its own horizontal frame and the whole canvas is
 * rotated, so the wave maths stay simple. Its lower edge fades out and its
 * upper edge stays crisp, as a ribbon lit from above does.
 *
 * Colours are read from the tokens (--ribbon-warm/pink/violet), never written
 * here, and re-read when the theme changes. The animation stops when the hero
 * is off screen or the tab is hidden, and draws a single still frame for
 * reduced motion, so it costs nothing when nobody is looking.
 */

const SLICES = 72;

export const WaveRibbon: React.FC = () => {
  const canvasRef = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    const canvas = canvasRef.current;
    const host = canvas?.parentElement;
    const ctx = canvas?.getContext('2d');
    if (!canvas || !host || !ctx) return;

    const calm = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    let width = 0;
    let height = 0;
    let dpr = 1;
    let pal: Palette | null = null;
    let running = false;
    let visible = true;
    let raf = 0;
    let t0 = performance.now();

    const readColours = () => {
      pal = readPalette(host);
    };

    const resize = () => {
      const r = host.getBoundingClientRect();
      dpr = Math.min(window.devicePixelRatio || 1, 2);
      width = Math.max(1, Math.round(r.width));
      height = Math.max(1, Math.round(r.height));
      canvas.width = Math.round(width * dpr);
      canvas.height = Math.round(height * dpr);
      draw((performance.now() - t0) / 1000);
    };

    function draw(time: number) {
      if (!ctx || !pal) return;
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, width, height);

      // The band: its own frame is horizontal, then tilted up to the right.
      const tilt = -Math.atan2(height * 0.46, width);
      const len = Math.hypot(width, height * 0.46) * 1.25;
      const thick = Math.min(height * 0.5, len * 0.2);
      const amp = thick * 0.34;

      ctx.save();
      ctx.translate(width * 0.5, height * (width < 640 ? 0.52 : 0.62));
      ctx.rotate(tilt);
      ctx.translate(-len / 2, 0);

      // The rope is shaken from the right-hand end (t = 1): the wave travels
      // away from it, the strength falls off with distance, and the shaking
      // comes in bursts.
      const burst = 0.72 + 0.28 * Math.sin(time * 0.55) + 0.12 * Math.sin(time * 1.3 + 1.7);
      const edge = (t: number, side: number) => {
        const d = 1 - t; // distance from the shaken end
        const env = 0.32 + 0.68 * Math.exp(-d * 1.9);
        const w1 = Math.sin(d * 7.2 - time * 1.35) * amp * env * burst;
        const w2 = Math.sin(d * 13.5 - time * 2.2 + 1.3) * amp * 0.3 * env;
        const swell = 1 + 0.22 * Math.sin(d * 5.1 - time * 0.9 + side);
        return w1 + w2 + side * (thick / 2) * swell;
      };

      // colour flows along the band: repeating stops that slide
      const period = len * 0.9;
      const slide = (time * 46) % period;
      const flow = ctx.createLinearGradient(-slide, 0, len * 2 - slide, 0);
      // the footer's water, with a light sun and sky blue through it, as one repeating run
      const run: Rgb[] = [pal.peach, pal.sun, pal.rose, pal.lilac, pal.lavender, pal.sky, pal.peach, pal.sun, pal.rose, pal.lilac, pal.lavender, pal.sky, pal.peach];
      run.forEach((c, i) => flow.addColorStop(i / (run.length - 1), rgba(c, Math.min(1, 0.82 * (pal?.gain ?? 1)))));

      ctx.beginPath();
      for (let i = 0; i <= SLICES; i++) {
        const t = i / SLICES;
        const x = t * len;
        const y = edge(t, -1);
        if (i === 0) ctx.moveTo(x, y);
        else ctx.lineTo(x, y);
      }
      for (let i = SLICES; i >= 0; i--) {
        const t = i / SLICES;
        ctx.lineTo(t * len, edge(t, 1));
      }
      ctx.closePath();
      ctx.fillStyle = flow;
      ctx.fill();

      // silk: a few light folds that follow the same wave at different depths
      ctx.globalCompositeOperation = 'source-atop';
      for (let k = 1; k <= 4; k++) {
        const lane = -0.5 + k * 0.2;
        ctx.beginPath();
        for (let i = 0; i <= SLICES; i++) {
          const t = i / SLICES;
          const d = 1 - t;
          const x = t * len;
          const base = edge(t, 0);
          const y = base + lane * thick * (1 + 0.25 * Math.sin(d * 6 - time * 1.1 + k));
          if (i === 0) ctx.moveTo(x, y);
          else ctx.lineTo(x, y);
        }
        ctx.lineWidth = thick * (0.1 + 0.03 * k);
        ctx.strokeStyle = k % 2 ? 'rgba(255,255,255,0.1)' : 'rgba(255,255,255,0.05)';
        ctx.lineCap = 'round';
        ctx.stroke();
      }

      // the upper edge is crisp, the lower dissolves: an alpha ramp across the band
      ctx.globalCompositeOperation = 'destination-in';
      const fade = ctx.createLinearGradient(0, -thick * 0.62 - amp, 0, thick * 0.62 + amp);
      fade.addColorStop(0, 'rgba(0,0,0,0)');
      fade.addColorStop(0.22, 'rgba(0,0,0,0.9)');
      fade.addColorStop(0.55, 'rgba(0,0,0,0.9)');
      fade.addColorStop(1, 'rgba(0,0,0,0)');
      ctx.fillStyle = fade;
      ctx.fillRect(-len, -height, len * 3, height * 2);

      // ends melt away so the band never shows a cut
      const ends = ctx.createLinearGradient(0, 0, len, 0);
      ends.addColorStop(0, 'rgba(0,0,0,0)');
      ends.addColorStop(0.12, 'rgba(0,0,0,1)');
      ends.addColorStop(1, 'rgba(0,0,0,1)');
      ctx.fillStyle = ends;
      ctx.fillRect(-len, -height, len * 3, height * 2);

      ctx.restore();
      ctx.globalCompositeOperation = 'source-over';

      const pat = ctx.createPattern(grainTile(), 'repeat');
      if (pat) {
        ctx.setTransform(1, 0, 0, 1, 0, 0);
        ctx.globalCompositeOperation = 'source-atop';
        ctx.fillStyle = pat;
        ctx.fillRect(0, 0, ctx.canvas.width, ctx.canvas.height);
        ctx.globalCompositeOperation = 'source-over';
      }
    }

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

    readColours();
    resize();
    draw(2.4);

    const ro = new ResizeObserver(resize);
    ro.observe(host);
    const io = new IntersectionObserver(([e]) => {
      visible = e.isIntersecting;
      if (visible) start();
      else stop();
    });
    io.observe(host);
    const onVisibility = () => (document.hidden ? stop() : start());
    document.addEventListener('visibilitychange', onVisibility);
    // the tokens change with the theme
    const mo = new MutationObserver(() => {
      readColours();
      if (!running) draw((performance.now() - t0) / 1000);
    });
    mo.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme', 'class'] });
    start();

    return () => {
      stop();
      ro.disconnect();
      io.disconnect();
      mo.disconnect();
      document.removeEventListener('visibilitychange', onVisibility);
    };
  }, []);

  return <canvas ref={canvasRef} className="pr-wave" aria-hidden="true" />;
};

export default WaveRibbon;
