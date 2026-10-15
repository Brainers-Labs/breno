/**
 * The colours of the moving gradients (hero silk, figures dune, pricing ribbon),
 * read from the design tokens rather than written here, so a theme or token
 * change reaches the canvases. The hues are the footer's water: warm orange,
 * amber, rose, lilac, violet and lavender, plus a light sun and a soft sky blue.
 */
export type Rgb = [number, number, number];

export interface Palette {
  warm: Rgb;
  amber: Rgb;
  sun: Rgb;
  peach: Rgb;
  pink: Rgb;
  rose: Rgb;
  lilac: Rgb;
  violet: Rgb;
  lavender: Rgb;
  sky: Rgb;
  /** paint strength; above 1 in dark mode so the gradients stay visible */
  gain: number;
}

const FALLBACK: Record<Exclude<keyof Palette, 'gain'>, Rgb> = {
  warm: [234, 88, 12],
  amber: [245, 158, 11],
  sun: [252, 211, 77],
  peach: [253, 186, 116],
  pink: [228, 70, 143],
  rose: [236, 120, 150],
  lilac: [190, 120, 220],
  violet: [139, 92, 246],
  lavender: [196, 181, 253],
  sky: [147, 197, 253],
};

const VAR: Record<Exclude<keyof Palette, 'gain'>, string> = {
  warm: '--ribbon-warm',
  amber: '--ribbon-amber',
  sun: '--ribbon-sun',
  peach: '--ribbon-peach',
  pink: '--ribbon-pink',
  rose: '--ribbon-rose',
  lilac: '--ribbon-lilac',
  violet: '--ribbon-violet',
  lavender: '--ribbon-lavender',
  sky: '--ribbon-sky',
};

const parse = (value: string, fallback: Rgb): Rgb => {
  const m = /^#([0-9a-f]{6})$/i.exec(value.trim());
  if (!m) return fallback;
  const n = parseInt(m[1], 16);
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
};

export const readPalette = (el: Element): Palette => {
  const s = getComputedStyle(el);
  const out = {} as Palette;
  (Object.keys(VAR) as (keyof typeof VAR)[]).forEach((k) => {
    out[k] = parse(s.getPropertyValue(VAR[k]), FALLBACK[k]);
  });
  const gain = parseFloat(s.getPropertyValue('--ribbon-gain'));
  out.gain = Number.isFinite(gain) && gain > 0 ? gain : 1;
  return out;
};

export const rgba = (c: Rgb, a: number) => `rgba(${c[0]},${c[1]},${c[2]},${a})`;

/** one tile of fine grain, laid over whatever is already painted (and only there) */
let tile: HTMLCanvasElement | null = null;
export const grainTile = (): HTMLCanvasElement => {
  if (tile) return tile;
  const c = document.createElement('canvas');
  c.width = c.height = 128;
  const g = c.getContext('2d');
  if (g) {
    const img = g.createImageData(128, 128);
    for (let i = 0; i < img.data.length; i += 4) {
      const v = Math.random();
      const dark = v < 0.5;
      img.data[i] = img.data[i + 1] = img.data[i + 2] = dark ? 0 : 255;
      img.data[i + 3] = Math.abs(v - 0.5) * 2 * 18;
    }
    g.putImageData(img, 0, 0);
  }
  tile = c;
  return c;
};
