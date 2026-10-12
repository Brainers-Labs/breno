/**
 * Strips the colour out of the textures carried over from the original site.
 *
 * `build-breno-content.js` recolours the markup and the stylesheets, but the
 * artwork behind it is raster, and the original brand blue is baked into the
 * pixels — a blue vortex, a blue arrow, blue chat bubbles. Desaturating the
 * stylesheet cannot reach them, so they are desaturated here, the same way:
 * hue removed, lightness untouched.
 *
 * Lightness is the part that matters. The layout, the masks and the dither
 * all read as tone, so keeping every pixel's luminance means the images still
 * sit in the composition exactly as they were designed to — only the colour
 * is gone. This is the same principle `build-dark-theme.js` relies on when it
 * inverts the stylesheet: because there is no hue left to lose, a lightness
 * transform is faithful.
 *
 * The originals are untouched in the source export
 * (legencymedia-archive-2026-10-08/public/img); these are Breno's copies.
 *
 * Idempotent — greyscale of an already-grey image is that same image — so it
 * can be re-run without a copy of the originals to hand.
 *
 * usage: node scripts/build-breno-textures.js
 */
const { readFileSync, writeFileSync } = require("node:fs");
const { join } = require("node:path");
const sharp = require("sharp");

const IMG = join(process.cwd(), "public", "img");

/**
 * Only the artwork that is actually coloured. The planet and nebula images
 * were already monochrome in the original export — they are deliberately not
 * listed, because re-encoding a greyscale WebP would cost quality and bytes
 * and change nothing.
 *
 * The `-src` files are the dither sources named by `data-live-dither` and are
 * the same pictures as their poster counterparts; converting one and not the
 * other would leave the two versions of an image different colours.
 */
const TEXTURES = [
  "tex-closer.png",
  "tex-noma.png",
  "tex-hero.png",
  "separates-speed.png",
  "separates-direct.png",
  "separates-systems.png",
  "separates-speed-src.jpg",
  "separates-direct-src.jpg",
  "separates-systems-src.jpg",
];

/** Mean and peak saturation, as a fraction of the brightest channel. */
function saturation(pixels, channels) {
  let sum = 0;
  let peak = 0;
  let n = 0;
  for (let i = 0; i < pixels.length; i += channels) {
    const r = pixels[i];
    const g = pixels[i + 1];
    const b = pixels[i + 2];
    const max = Math.max(r, g, b);
    const min = Math.min(r, g, b);
    const s = max === 0 ? 0 : (max - min) / max;
    sum += s;
    if (s > peak) peak = s;
    n++;
  }
  return { mean: sum / n, peak };
}

(async () => {
  for (const name of TEXTURES) {
    const file = join(IMG, name);
    const input = readFileSync(file);

    const image = sharp(input);
    const meta = await image.metadata();
    const before = saturation((await image.raw().toBuffer()), meta.channels);

    const grey = await sharp(input).grayscale().toBuffer();
    const after = saturation((await sharp(grey).raw().toBuffer()), meta.channels);

    // A texture that came out still colourful means the conversion did not take.
    if (after.peak > 0.02) {
      console.error(`FAILED ${name} still has colour (peak ${after.peak.toFixed(3)})`);
      process.exit(1);
    }

    writeFileSync(file, grey);
    console.log(
      `${name.padEnd(26)} ${meta.width}x${meta.height}  ` +
        `saturation ${before.mean.toFixed(3)} -> ${after.mean.toFixed(3)}  ` +
        `${(input.length / 1024).toFixed(0)}KB -> ${(grey.length / 1024).toFixed(0)}KB`
    );
  }
  console.log(`\n${TEXTURES.length} textures desaturated`);
})();
