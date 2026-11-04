const path = require("path");
const pw = require(path.join(__dirname, "..", "demo-video-v2", "node_modules", "playwright"));

(async () => {
  const browser = await pw.chromium.launch({ channel: "msedge" });
  const page = await browser.newPage({ viewport: { width: 1366, height: 768 } });
  await page.goto("http://127.0.0.1:8399/index.html", { waitUntil: "networkidle" });
  await page.waitForTimeout(1200); // fonts + first slide choreography
  const out = path.join(__dirname, "out");
  for (let i = 1; i <= 10; i++) {
    await page.evaluate((n) => location.hash = "#" + n, i);
    await page.waitForTimeout(1400); // let the reveal animations finish
    await page.screenshot({ path: path.join(out, `slide-${String(i).padStart(2, "0")}.png`) });
    console.log("shot", i);
  }
  // two runtime checks: console errors and GIF load status
  const errors = [];
  page.on("pageerror", (e) => errors.push(String(e)));
  const gifState = await page.evaluate(() =>
    [...document.querySelectorAll("img")].map((im) => ({ src: im.src.split("/").pop(), ok: im.complete && im.naturalWidth > 0 }))
  );
  console.log("page errors:", JSON.stringify(errors));
  console.log("images:", JSON.stringify(gifState));
  await browser.close();
})();
