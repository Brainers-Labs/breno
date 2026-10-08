/**
 * Turns the original Legency Media homepage into the Breno AI homepage.
 *
 * The layout is not retyped. Every element, class and data-astro-cid attribute
 * of the original is carried through untouched, and only two things change:
 * the copy, and the handful of assets that carry Legency branding. That keeps
 * the layout identical by construction rather than by imitation.
 *
 * Run with: node scripts/build-breno-content.js
 * Outputs:  src/content/home.html
 *           src/content/nav.html
 *
 * Every substitution asserts how many times it is expected to match, so a
 * silent miss or a double match fails the build instead of shipping.
 */
const fs = require("fs");
const path = require("path");

const ROOT = path.join(__dirname, "..");
const SRC = path.join(ROOT, "src-original");
const OUT = path.join(ROOT, "src", "content");

// ---------------------------------------------------------------------------
// substitution engine
// ---------------------------------------------------------------------------

const failures = [];
const stats = [];

/** Literal replacement. `count` may be a number or "*" for one-or-more. */
function sub(state, from, to, count = 1) {
  const parts = state.html.split(from);
  const found = parts.length - 1;
  const ok = count === "*" ? found >= 1 : found === count;
  if (!ok) {
    failures.push(
      `[${state.name}] expected ${count} of ${JSON.stringify(from.slice(0, 70))}, found ${found}`
    );
    return state;
  }
  state.html = parts.join(to);
  stats.push(`${state.name}: ${found}x ${JSON.stringify(from.slice(0, 42))}`);
  return state;
}

/** Regex replacement with an expected match count. */
function re(state, pattern, to, count = 1) {
  const matches = state.html.match(pattern);
  const found = matches ? matches.length : 0;
  const ok = count === "*" ? found >= 1 : found === count;
  if (!ok) {
    failures.push(`[${state.name}] regex ${pattern} expected ${count}, found ${found}`);
    return state;
  }
  state.html = state.html.replace(pattern, to);
  stats.push(`${state.name}: regex ${String(pattern).slice(0, 46)} x${found}`);
  return state;
}

/**
 * Finds the element that encloses `needle` and replaces it whole. The tag name
 * is read from the markup, so this never has to be told what it is looking for
 * beyond a unique string somewhere inside the element.
 */
function elemBounds(html, needle) {
  let start = html.indexOf(needle);
  if (start === -1) throw new Error(`elem: needle not found: ${needle}`);
  start = html.lastIndexOf("<", start);
  const name = (html.slice(start).match(/^<\s*([a-zA-Z0-9-]+)/) || [])[1];
  if (!name) throw new Error(`elem: no tag name at ${start}`);

  let i = start;
  let depth = 0;
  while (i < html.length) {
    const open = html.indexOf("<" + name, i);
    const close = html.indexOf("</" + name, i);
    if (close === -1) throw new Error(`elem: no closing </${name}>`);
    const openIsTag = open !== -1 && !/[a-zA-Z0-9-]/.test(html[open + name.length + 1] || "");
    if (open !== -1 && open < close && openIsTag) {
      depth++;
      i = open + name.length + 1;
    } else {
      depth--;
      i = close + name.length + 3;
      if (depth === 0) return { start, end: i };
    }
  }
  throw new Error(`elem: unbalanced <${name}>`);
}

/** Replaces the whole element containing `needle` with `replacement`. */
function elem(state, needle, replacement) {
  const { start, end } = elemBounds(state.html, needle);
  state.html = state.html.slice(0, start) + replacement + state.html.slice(end);
  stats.push(`${state.name}: elem ${JSON.stringify(needle.slice(0, 44))}`);
  return state;
}

/** Removes the whole element containing `needle`. */
function drop(state, needle) {
  const { start, end } = elemBounds(state.html, needle);
  const removed = state.html.slice(start, end);
  state.html = state.html.slice(0, start) + state.html.slice(end);
  stats.push(`${state.name}: dropped ${removed.slice(0, 40).replace(/\s+/g, " ")}`);
  return state;
}

const astro = (cid) => ` data-astro-cid-${cid}`;

// ---------------------------------------------------------------------------
// Breno content
// ---------------------------------------------------------------------------

/** Monochrome wordmarks for the hero strip: the kinds of knowledge Breno keeps. */
const WALL = [
  "Documents",
  "Meetings",
  "Decisions",
  "Projects",
  "People",
  "Research",
  "Notes",
  "Messages",
  "Files",
  "Context",
];

const logoWallItem = (label) => {
  const slug = label.toLowerCase();
  return (
    `<div data-logo-wall-item="" class="logo-wall__item"${astro("rafju4uq")}>` +
    `<div data-logo-wall-target-parent="" class="logo-wall__logo"${astro("rafju4uq")}>` +
    `<div class="logo-wall__logo-before"${astro("rafju4uq")}></div>` +
    `<div data-logo-wall-target="" class="logo-wall__logo-target"${astro("rafju4uq")}>` +
    `<img src="/img/keeps/${slug}.svg" loading="lazy" width="160" height="72" alt="${label}" class="logo-wall__logo-img"${astro("rafju4uq")}>` +
    `</div></div></div>`
  );
};

const FOOTER_COLS = [
  {
    title: "Product",
    links: [
      ["#problem", "The problem"],
      ["#how-it-works", "How it works"],
    ],
  },
  {
    title: "Knowledge",
    links: [
      ["#knowledge", "What Breno holds"],
      ["#start", "Start here"],
    ],
  },
  {
    title: "Portability",
    links: [["#portability", "What leaves with you"]],
  },
  {
    title: "Trust",
    links: [
      ["#trust", "What you control"],
      ["#vision", "What comes next"],
    ],
  },
  {
    title: "Account",
    links: [
      ["/register", "Create an account"],
      ["/login", "Log in"],
    ],
  },
];

const footerCol = (col) =>
  `<div class="footer__col"${astro("jo6i4kqk")}>` +
  `<h3${astro("jo6i4kqk")}>${col.title}</h3>` +
  `<ul${astro("jo6i4kqk")}>` +
  col.links
    .map(
      ([href, label]) =>
        `<li${astro("jo6i4kqk")}><a href="${href}"${astro("jo6i4kqk")}>${label}</a></li>`
    )
    .join("") +
  `</ul></div>`;

// ---------------------------------------------------------------------------
// the homepage
// ---------------------------------------------------------------------------

function buildHome() {
  const state = {
    name: "home",
    html: fs.readFileSync(path.join(SRC, "page-content.html"), "utf8"),
  };

  // --- section anchors -----------------------------------------------------
  // In-page links need somewhere to land. These are the only attributes added
  // to the original markup; nothing else about the elements changes.
  sub(state, `<section class="section tiers"${astro("lcdefpme")}>`, `<section class="section tiers" id="problem"${astro("lcdefpme")}>`);
  sub(state, `<section class="quote"${astro("lcdefpme")}>`, `<section class="quote" id="portability"${astro("lcdefpme")}>`);
  sub(state, `<section class="greviews"`, `<section class="greviews" id="trust"`);
  sub(state, `<section class="section cases"${astro("lcdefpme")}>`, `<section class="section cases" id="knowledge"${astro("lcdefpme")}>`);
  sub(state, `<section class="section team"${astro("lcdefpme")}>`, `<section class="section team" id="how-it-works"${astro("lcdefpme")}>`);
  sub(state, `<section class="separates"${astro("lcdefpme")}>`, `<section class="separates" id="vision"${astro("lcdefpme")}>`);
  sub(state, `<section class="section blogteaser"${astro("lcdefpme")}>`, `<section class="section blogteaser" id="start"${astro("lcdefpme")}>`);

  // --- hero ----------------------------------------------------------------
  elem(
    state,
    `<div class="hero__badge"`,
    `<div class="hero__badge"${astro("lcdefpme")}>` +
      `<span class="badge-link"${astro("ekguhzzh")}>` +
      `<img class="badge" src="/img/badge-breno.svg" alt="Breno - knowledge preservation and portability" width="225" height="33"${astro("ekguhzzh")}>` +
      `</span></div>`
  );

  sub(state, `The Webflow Enterprise partner for `, `Intelligence that `);
  sub(state, `>B2B marketing teams</span>`, `>stays with you</span>`);

  sub(state, `We <a href="/services/webflow-enterprise/"`, `Your <a href="#knowledge"`);
  sub(
    state,
    `build and manage your website</a> alongside SEO, AI visibility and conversion optimisation. Your team gets a shared plan and monthly reporting on the results.`,
    `documents, decisions and conversations</a> hold your work together. Breno keeps them in one place you own, and lets you carry them with you.`
  );

  sub(state, `>Track record</p>`, `>What it is</p>`);

  sub(state, `>18+ months</strong>`, `>One place</strong>`);
  sub(
    state,
    `>Of ongoing support for an established client.</span>`,
    `>Documents, notes and decisions, kept together and still readable years later.</span>`
  );

  sub(state, `>16 of 56</strong>`, `>Not a search engine</strong>`);
  sub(
    state,
    `>AI answers cited a client in our July 2026 research.`,
    `>Breno holds your knowledge and answers from it, rather than indexing the open web.`
  );
  sub(state, `>14 questions across 4 AI tools, July 2026.</small>`, `>Preservation is the product, not a feature of one.</small>`);

  sub(state, `>Enterprise experience</strong>`, `>Yours to carry</strong>`);
  sub(
    state,
    `>Client security reviews, contracts and purchase-order billing.</span>`,
    `>Everything Breno holds can be read, exported or deleted by you, at any time.</span>`
  );

  sub(state, `>Selected clients and website projects</span>`, `>What Breno keeps</span>`);

  // The wall keeps the original markup shape — same wrappers, same classes,
  // same shuffle hooks — with Breno wordmarks in place of client logos.
  elem(state, `<div data-logo-wall-list=""`, `<div data-logo-wall-list="" class="logo-wall__list"${astro("rafju4uq")}>${WALL.concat(WALL).map(logoWallItem).join("")}</div>`);

  // The wall also carries a second, visually hidden copy of itself as a list of
  // names, for screen readers. `clip-path: inset(50%)` hides it from sight but
  // not from assistive technology, so it is the version a screen-reader user
  // hears — and it was still reading out the original agency's client roster
  // under a heading that said "What Breno keeps". The marks are Breno's, so the
  // names have to be the same words the marks represent.
  elem(
    state,
    `<ul class="logo-wall__names"`,
    `<ul class="logo-wall__names" aria-label="What Breno keeps"${astro("rafju4uq")}>` +
      WALL.concat(WALL)
        .map((label) => `<li${astro("rafju4uq")}>${label}</li>`)
        .join("") +
      `</ul>`
  );

  // --- the problem (was: retainers) ----------------------------------------
  sub(state, `>Retainers</span>`, `>The problem</span>`);
  sub(
    state,
    `Webflow support for<br${astro("lcdefpme")}>your marketing team`,
    `Knowledge does not survive<br${astro("lcdefpme")}>the tools it lives in`
  );
  sub(
    state,
    `Choose ongoing support around the work your team needs. We also take on individual projects, including Webflow and Astro builds, SEO, AI visibility and Google Ads.`,
    `Every team already knows more than it can hand over. It is written down in several places, in several formats, and the reasoning behind the important decisions rarely survives the project it belongs to.`
  );
  sub(
    state,
    `Explore our <a href="/b2b-web-design/"${astro("lcdefpme")}>B2B web design</a>, <a href="/saas-website-design/"${astro("lcdefpme")}>SaaS website design</a>, <a href="/services/wordpress-to-webflow-migration/"${astro("lcdefpme")}>WordPress to Webflow migrations</a> and <a href="/web-design-galway/"${astro("lcdefpme")}>web design Galway</a>.`,
    `Breno is built around four failures: <a href="#how-it-works"${astro("lcdefpme")}>notes nobody can find</a>, <a href="#knowledge"${astro("lcdefpme")}>storage that does not last</a>, <a href="#portability"${astro("lcdefpme")}>knowledge that cannot leave</a> and <a href="#trust"${astro("lcdefpme")}>records you do not control</a>.`
  );

  sub(state, `>Core</span>`, `>01</span>`);
  sub(state, `>Velocity</span>`, `>02</span>`);
  sub(state, `>Premium</span>`, `>03</span>`);

  sub(state, `>Webflow support and maintenance</button>`, `>It is scattered across tools you do not own</button>`);
  sub(state, `>What’s included:</p>`, `>What this looks like:</p>`);
  // Every tier list item is `<li><span class="icon-chip">…</span>Label</li>`,
  // so the label sits directly in the list item after the chip.
  sub(state, `</span>Webflow development</li>`, `</span>Notes in one app</li>`);
  sub(state, `</span>Bug fixes</li>`, `</span>Files in another</li>`);
  sub(state, `</span>CMS setup and updates</li>`, `</span>Decisions in a thread nobody can find</li>`);
  sub(state, `</span>Slack support</li>`, `</span>The reasoning behind them nowhere at all</li>`);
  sub(state, `</span>Monthly planning call</li>`, `</span>No single place to look</li>`);
  sub(
    state,
    `>For marketing teams that need regular site updates and technical support.</p>`,
    `>Finding anything means remembering where it was, and asking the person who wrote it.</p>`
  );

  sub(state, `>Campaign pages and SEO</button>`, `>It stops working when a tool does</button>`);
  sub(state, `>Everything in Core, plus:</p>`, `>What this costs:</p>`);
  sub(state, `</span>Campaign landing pages</li>`, `</span>A product changes its terms and your work is stuck</li>`);
  sub(state, `</span>Search engine optimisation (SEO)</li>`, `</span>A subscription lapses and the archive goes with it</li>`);
  sub(state, `</span>Priority handling for urgent requests</li>`, `</span>A file format is dropped and documents stop opening</li>`);
  sub(state, `</span>2 planning calls per month</li>`, `</span>A vendor is acquired and the roadmap changes</li>`);
  sub(
    state,
    `>For marketing teams with a regular schedule of campaigns and new pages.</p>`,
    `>The more a team depends on a single product, the more it has to lose when that product changes.</p>`
  );

  sub(state, `>Conversion optimisation and testing</button>`, `>It cannot be handed over</button>`);
  sub(state, `>Everything in Velocity, plus:</p>`, `>What this costs:</p>`);
  sub(state, `</span>A/B testing where traffic supports a reliable result</li>`, `</span>New people rebuild context from scratch</li>`);
  sub(state, `</span>Conversion rate optimisation</li>`, `</span>Handovers lose whatever was never written down</li>`);
  sub(state, `</span>Analytics setup</li>`, `</span>The same question costs the same to answer twice</li>`);
  sub(state, `</span>Weekly planning calls</li>`, `</span>Knowledge leaves when the person does</li>`);
  sub(
    state,
    `>For teams that need to understand why visitors leave and improve the path to an enquiry.</p>`,
    `>Without a record, the only way to transfer what you know is to repeat the work that produced it.</p>`
  );

  // Four buttons still point at the old contact page: the hero's, then the
  // three tier cards'. Document order separates them, so one ordered pass
  // rewrites all four and the count check catches any drift in the markup.
  const buttonHrefs = ["/register", "#knowledge", "#portability", "#knowledge"];
  let buttonIndex = 0;
  state.html = state.html.replace(
    /<a class="btn-bubble-arrow btn-bubble-arrow--(?:black|blue)" href="\/get-in-touch\/"[^>]*>/g,
    (match) => match.replace('href="/get-in-touch/"', `href="${buttonHrefs[buttonIndex++]}"`)
  );
  if (buttonIndex !== 4) failures.push(`[home] expected 4 button hrefs, found ${buttonIndex}`);

  const tierCtas = ["See how Breno holds it", "Read about portability", "What Breno keeps"];
  let ctaIndex = 0;
  // The match swallows the `<` of the closing tag, so the replacement has to
  // put it back. Writing `</` here instead produced `<//span>`, which the
  // parser reads as a bogus comment: the span never closed and everything
  // after it nested inside.
  state.html = state.html.replace(
    />Discuss your requirements</g,
    () => `>${tierCtas[ctaIndex++]}<`
  );
  if (ctaIndex !== 3) failures.push(`[home] expected 3 tier CTA labels, found ${ctaIndex}`);

  // --- portability (was: client result) ------------------------------------
  sub(state, `>Client result</span>`, `>Portability</span>`);
  sub(
    state,
    `Technical improvements<br${astro("lcdefpme")}>for ChannelSight`,
    `Your knowledge<br${astro("lcdefpme")}>leaves with you`
  );
  sub(
    state,
    `<p data-testimonial-text${astro("lcdefpme")}>We reduced the technical errors reported on ChannelSight's site from 164 to 72, a 56% reduction.</p>`,
    `<p data-testimonial-text${astro("lcdefpme")}>Everything Breno holds can be read as plain text, exported in open formats, or deleted outright. Nothing about your knowledge depends on Breno continuing to exist.</p>`
  );
  sub(
    state,
    `>Semrush audits, June to 27 July 2026. The same project and settings were used for both checks.</p>`,
    `>Plain text and open formats. No export fee, no waiting period, no request form to fill in.</p>`
  );
  sub(state, `href="/case-studies/channelsight/"${astro("lcdefpme")}>Read the ChannelSight case study</a>`, `href="#trust"${astro("lcdefpme")}>See what you control</a>`);

  // The band's WebGL scene was never shipped with the export; without the
  // attribute the div is a plain decorative box instead of a failed request.
  sub(state, ` data-us-project-src="/scene/band-loop.json" data-us-fps="60" data-us-scale="1" data-us-dpi="1.5" data-us-lazyload="true"`, ``, 2);

  // --- trust and control (was: google reviews) -----------------------------
  // The rating band cannot be reused: Breno has no Google reviews, and a
  // borrowed rating is exactly the kind of claim this site must not make.
  elem(
    state,
    `<span class="greviews__g"`,
    `<span class="greviews__g" aria-hidden="true"${astro("yrxfijmp")}>` +
      `<svg viewBox="0 0 48 48"${astro("yrxfijmp")}>` +
      `<path fill="currentColor" d="M24 4a20 20 0 1 0 0 40 20 20 0 0 0 0-40Zm0 6.5a13.5 13.5 0 1 1 0 27 13.5 13.5 0 0 1 0-27Z"/>` +
      `<path fill="currentColor" d="M24 16.5a7.5 7.5 0 1 0 0 15 7.5 7.5 0 0 0 0-15Z"/>` +
      `</svg></span>`
  );
  drop(state, `<span class="greviews__stars" aria-hidden="true"${astro("yrxfijmp")}>`);
  sub(
    state,
    `<strong${astro("yrxfijmp")}>5.0</strong> from <strong${astro("yrxfijmp")}>16 reviews</strong> on Google`,
    `<strong${astro("yrxfijmp")}>Private</strong> by default. <strong${astro("yrxfijmp")}>Exportable</strong> whenever you want.`
  );
  sub(
    state,
    `href="https://www.google.com/maps/place/?q=place_id:ChIJ88h8Ve31W0gRGKMRkdMUcrQ" target="_blank" rel="noopener"${astro("yrxfijmp")}>Read our Google reviews &rarr;</a>`,
    `href="#portability"${astro("yrxfijmp")}>How portability works &rarr;</a>`
  );

  // Two of the three cards carry a star row; the third carries a source label
  // in the same slot. Both are rating furniture, so both go — but the source
  // slot is reused as the label, which keeps the third card's shape.
  re(state, /<span class="greview__stars"[^>]*>[\s\S]*?<\/span>/g, ``, 2);
  sub(
    state,
    `>Client testimonial</span>`,
    `>What leaves</span>`
  );
  re(state, /<img class="greview__logo"[^>]*>/g, ``, 1);
  drop(state, `<p class="greview__company"`);
  // The third card's name slot would be a second label, so it goes as well.
  drop(state, `>Krissy Kennedy</p>`);
  sub(
    state,
    `>&ldquo;We’ve had a FANTASTIC experience working with our web developer, Fionn Lennon. He is incredibly quick to respond, extremely knowledgeable when it comes to website interfaces, and always brings smart, thoughtful solutions to the table.&rdquo;`,
    `>Breno keeps what you give it. There is no scraping, no shadow profile, and nothing about you inferred from anywhere you did not put it.`
  );
  sub(state, `>Regina Kenney</p>`, `>What goes in</p>`);
  sub(
    state,
    `>&ldquo;He took our design files and perfectly executed them in Webflow giving us a solid framework to build out the &gt;100 page website in a combination of static pages and Webflow CMS elements.&rdquo;`,
    `>You can read everything Breno holds, correct it, or remove a document entirely. Deleting means deleting: no flag, no hidden copy, no thirty-day shadow.`
  );
  sub(state, `>Marc Stress</p>`, `>What you can change</p>`);
  sub(
    state,
    `>&ldquo;Most valuable to me is the insightfulness, recommendations, responsiveness, and willingness to work with very little guidance at times. We’re US based and at times we’ll find issues late at night. Fionn is always on top of our site and fixes needed.&rdquo;`,
    `>Export takes your knowledge out in formats that outlive this product. If Breno disappeared tomorrow, your archive would still open.`
  );

  // --- knowledge (was: case studies) ---------------------------------------
  sub(state, `>Selected client work</h2>`, `>What Breno holds</h2>`);
  sub(state, `href="/case-studies/"${astro("lcdefpme")}>View all case studies &rarr;</a>`, `href="#how-it-works"${astro("lcdefpme")}>How it works &rarr;</a>`);

  // Covers: the original case images are another company's work. The abstract
  // textures are the same stock the design already paints behind them.
  const caseCovers = [
    { src: "/img/tex-hero.png", w: 1264, h: 848, alt: "A dither field of light" },
    { src: "/img/schedule-nebula.webp", w: 1200, h: 896, alt: "A soft monochrome nebula" },
  ];
  let caseIndex = 0;
  state.html = state.html.replace(/<img class="case-card__img"[\s\S]*?>/g, () => {
    const c = caseCovers[caseIndex++];
    return `<img class="case-card__img" src="${c.src}" sizes="(max-width: 900px) 94vw, 47vw" alt="${c.alt}" width="${c.w}" height="${c.h}" loading="lazy" decoding="async"${astro("lcdefpme")}>`;
  });
  if (caseIndex !== 2) failures.push(`[home] expected 2 case covers, found ${caseIndex}`);

  sub(state, `><strong${astro("lcdefpme")}>18+</strong> months of ongoing support</span>`, `><strong${astro("lcdefpme")}>One archive</strong> for everything your team decides</span>`);
  sub(state, `><strong${astro("lcdefpme")}>36 to 72</strong> mobile performance score</span>`, `><strong${astro("lcdefpme")}>Plain text</strong> at the bottom of it</span>`);
  sub(
    state,
    `>Lighthouse mobile Performance, 13 February 2026.</p>`,
    `>Documents, decisions, meeting notes, research, and the reasoning that connects them.</p>`
  );
  sub(state, `>Blueflame AI</span>`, `>Knowledge</span>`);

  sub(state, `><strong${astro("lcdefpme")}>475</strong> pages with structured data</span>`, `><strong${astro("lcdefpme")}>Yours</strong> to read, export or delete</span>`);
  sub(state, `><strong${astro("lcdefpme")}>83%</strong> fewer low-value URLs in the audit</span>`, `><strong${astro("lcdefpme")}>No lock-in</strong> in the format</span>`);
  sub(
    state,
    `>Structured data helps describe page content to search and AI tools. Verified on 475 of 586 pages in the 15 July 2026 crawl. Low-value URLs fell from 2,349 to 410 between the June baseline and the audit after the first round of work.</p>`,
    `>Open formats, no export fee, and no request needed to take your own archive with you.</p>`
  );
  sub(state, `>ChannelSight</span>`, `>Portability</span>`);

  let caseCta = 0;
  const caseCtaText = ["How it works", "What you control"];
  // As above, the match keeps the `<` of the closing tag with it.
  state.html = state.html.replace(/>Read the case study</g, () => `>${caseCtaText[caseCta++]}<`);
  if (caseCta !== 2) failures.push(`[home] expected 2 case CTA labels, found ${caseCta}`);
  const caseHrefs = ["#how-it-works", "#trust"];
  let caseHref = 0;
  state.html = state.html.replace(
    /<a class="btn-bubble-arrow btn-bubble-arrow--white" href="\/case-studies\/[^"]*"[^>]*>/g,
    (match) => match.replace(/href="[^"]*"/, `href="${caseHrefs[caseHref++]}"`)
  );
  if (caseHref !== 2) failures.push(`[home] expected 2 case CTA hrefs, found ${caseHref}`);

  // --- the arc band (was: the services marquee) ----------------------------
  // The band is decorative, but it is on screen and legible, so it has to say
  // something true. The marquee script repeats one unit, so the same string
  // appears three times: once as `data-arc-unit` for the script to read, and
  // twice as the static fallback the browser paints before that script runs.
  // There is no tag to match on, so all three go in one literal pass.
  sub(state, `Webflow, search and conversion -`, `Capture, preserve, connect, carry -`, 3);

  // --- how it works (was: team) --------------------------------------------
  sub(state, `>How we work</span>`, `>How it works</span>`);
  sub(
    state,
    `A clear plan for<br${astro("lcdefpme")}>the work ahead`,
    `Capture it, preserve it,<br${astro("lcdefpme")}>connect it, carry it`
  );
  sub(
    state,
    `>Agreed priorities and delivery dates</h3>`,
    `>Capture</h3>`
  );
  sub(
    state,
    `>We agree the priorities with your team and schedule work around your plans. Requests stay in a shared channel, with larger changes scoped before work starts.</p>`,
    `>Things go in as they happen: a note, a document, a decision, a conversation. Breno takes them in the form they are already in, without a template to fill out first.</p>`
  );
  sub(state, `>Support for your supplier approval process</h3>`, `>Preserve</h3>`);
  sub(
    state,
    `>We work with your legal and finance teams on contracts, security questions and purchase-order billing. Our experience includes enterprise security reviews and corporate accounts payable.</p>`,
    `>Everything is kept in open formats on storage you control. Nothing is summarised away or quietly rewritten, so what you put in is what is still there later.</p>`
  );
  sub(state, `>Monthly reporting on results</h3>`, `>Connect</h3>`);
  sub(
    state,
    `>Your report shows completed work, the results we can measure and the priorities we recommend next. Depending on the agreed scope, it covers search visibility, AI citations and conversions.</p>`,
    `>Breno links notes to the projects, people and decisions they belong to, so context arrives with the thing you are looking at instead of being rebuilt by hand.</p>`
  );

  // --- broader vision (was: what separates us) -----------------------------
  sub(
    state,
    `Webflow, search<br${astro("lcdefpme")}>and conversion`,
    `What works today,<br${astro("lcdefpme")}>and what comes next`
  );
  sub(
    state,
    `>A website your team can update</h3>`,
    `>Available now</h3>`
  );
  sub(
    state,
    `>We build reusable page templates so your marketing team can publish routine pages and content updates consistently. We handle the development work needed for more complex changes.</p>`,
    `>Keeping what you know: capture, storage in open formats, import, search across your own material, and export. This is the product as it stands, and it is the whole of it.</p>`
  );
  sub(state, `>Search visibility where buyers research</h3>`, `>In development</h3>`);
  sub(
    state,
    `>We improve the content and technical foundations that help buyers find your business through Google and AI tools. We track search performance and AI citations to guide the next improvements.</p>`,
    `>Connecting knowledge across people and projects, and answering from your own archive rather than from the open web. Not finished, and not sold as though it were.</p>`
  );
  sub(state, `>Improve the path to an enquiry</h3>`, `>Not yet planned</h3>`);
  sub(
    state,
    `>We review the pages and forms buyers use to evaluate your business and get in touch. We check the tracking, make improvements and use A/B tests where traffic supports a reliable result.</p>`,
    `>The rest of what people expect from a system like this. We would rather name what does not exist yet than describe it as though it does.</p>`
  );

  // --- start here (was: blog teaser) ---------------------------------------
  sub(
    state,
    `Guides for<br${astro("lcdefpme")}>B2B marketing teams`,
    `Start here,<br${astro("lcdefpme")}>in three places`
  );

  const postCovers = [
    { src: "/img/tex-closer.png", w: 1376, h: 768, alt: "A monochrome dither texture" },
    { src: "/img/enquiry-planet.webp", w: 1376, h: 768, alt: "A dark field rendered as a dither" },
    { src: "/img/tex-noma.png", w: 896, h: 1200, alt: "A vertical monochrome texture" },
  ];
  let postIndex = 0;
  state.html = state.html.replace(/<img class="post-card__img"[\s\S]*?>/g, () => {
    const c = postCovers[postIndex++];
    return `<img class="post-card__img" src="${c.src}" sizes="(max-width: 900px) 94vw, 31vw" alt="${c.alt}" width="${c.w}" height="${c.h}" loading="lazy" decoding="async"${astro("lcdefpme")}>`;
  });
  if (postIndex !== 3) failures.push(`[home] expected 3 post covers, found ${postIndex}`);

  // The card dates went with the articles they belonged to; the tag, title and
  // link stay, so the card keeps its shape without inventing a publication date.
  drop(state, `>September 29, 2026</span>`);
  drop(state, `>September 15, 2026</span>`);
  drop(state, `>September 9, 2026</span>`);

  sub(state, `data-tag="cro"${astro("lcdefpme")}>CRO</span>`, `data-tag="method"${astro("lcdefpme")}>Method</span>`);
  sub(state, `data-tag="webflow"${astro("lcdefpme")}>Webflow</span>`, `data-tag="portability"${astro("lcdefpme")}>Portability</span>`);
  sub(state, `data-tag="strategy"${astro("lcdefpme")}>Strategy</span>`, `data-tag="control"${astro("lcdefpme")}>Control</span>`);

  const postCards = [
    {
      fromHref: "/blog/b2b-website-performance-scorecard/",
      fromLabel: "Read the article: B2B Website Performance Scorecard: 12 Evidence Checks",
      fromTitle: "B2B Website Performance Scorecard: 12 Evidence Checks",
      href: "#how-it-works",
      label: "Read: How Breno holds what you know",
      title: "How Breno holds what you know",
    },
    {
      fromHref: "/blog/how-long-does-a-wordpress-to-webflow-migration-take/",
      fromLabel: "Read the article: How Long Does a WordPress to Webflow Migration Take?",
      fromTitle: "How Long Does a WordPress to Webflow Migration Take?",
      href: "#portability",
      label: "Read: What leaves with you, and how",
      title: "What leaves with you, and how",
    },
    {
      fromHref: "/blog/building-astro-websites-with-lumos/",
      fromLabel: "Read the article: Lumos Astro: How to Build With Lumos for Astro",
      fromTitle: "Lumos Astro: How to Build With Lumos for Astro",
      href: "#trust",
      label: "Read: What you control, and what we can see",
      title: "What you control, and what we can see",
    },
  ];
  for (const card of postCards) {
    sub(state, `href="${card.fromHref}" aria-label="${card.fromLabel}"`, `href="${card.href}" aria-label="${card.label}"`);
    sub(state, `>${card.fromTitle}</h3>`, `>${card.title}</h3>`);
  }
  // The closing tag has to stay `</a>`: these three cards are anchors, and an
  // anchor left open makes the browser's adoption-agency algorithm re-parent
  // everything after it — which showed up as a hydration mismatch far away in
  // the footer, not here.
  sub(state, `>Read the article &rarr;</a>`, `>Read more &rarr;</a>`, 3);

  // --- closing call to action ----------------------------------------------
  sub(
    state,
    `Get in touch - Get in touch - Get in touch - Get in touch - Get in touch - Get in touch -`,
    `Intelligence that stays with you - Intelligence that stays with you - Intelligence that stays with you - Intelligence that stays with you - Intelligence that stays with you - Intelligence that stays with you -`
  );
  sub(state, `>Let's talk about your next priorities.</h2>`, `>Start keeping what you already know.</h2>`);
  sub(
    state,
    `>Tell us what you want to improve and the support your team needs. We'll review your enquiry and recommend the next step.</p>`,
    `>Create an account and put your first documents in. Breno is early, and the people using it now are shaping what it becomes.</p>`
  );

  // --- footer --------------------------------------------------------------
  elem(
    state,
    `<a class="footer__home"`,
    `<a class="footer__home" href="/" aria-label="Breno home"${astro("jo6i4kqk")}>` +
      `<img class="footer__logo" src="/img/breno-logo-white.svg" alt="Breno" width="441" height="115"${astro("jo6i4kqk")}>` +
      `</a>`
  );
  elem(
    state,
    `<div class="footer__badge"`,
    `<div class="footer__badge"${astro("jo6i4kqk")}>` +
      `<span class="badge-link"${astro("ekguhzzh")}>` +
      `<img class="badge" src="/img/badge-breno.svg" alt="Breno - knowledge preservation and portability" width="225" height="33"${astro("ekguhzzh")}>` +
      `</span></div>`
  );
  drop(state, `<a class="footer__prefsrc"`);

  let colIndex = 0;
  state.html = state.html.replace(/<div class="footer__col"[\s\S]*?<\/div>/g, () => footerCol(FOOTER_COLS[colIndex++]));
  if (colIndex !== 5) failures.push(`[home] expected 5 footer columns, found ${colIndex}`);

  // `footer__place` ("Galway City, Ireland") lived inside the last footer
  // column, so the column rewrite above already took it with them.
  sub(state, `</span> Legency Media</span>`, `</span> Breno</span>`);
  drop(state, `<span class="footer__legal"`);

  // --- the two calls to action left that still point at the old page -------
  // By this point the hero's is the only `Get in touch` before the closing
  // section's, so document order is enough to tell them apart.
  const ctaLabels = ["Request early access", "Create your account"];
  let labelIndex = 0;
  state.html = state.html.replace(
    />Get in touch<\/span>/g,
    () => `>${ctaLabels[labelIndex++]}</span>`
  );
  if (labelIndex !== 2) failures.push(`[home] expected 2 remaining CTA labels, found ${labelIndex}`);
  sub(state, `href="/get-in-touch/"`, `href="/register"`, "*");

  return state;
}

// ---------------------------------------------------------------------------
// the navigation
// ---------------------------------------------------------------------------

function buildNav() {
  const raw = fs.readFileSync(path.join(SRC, "components", "Nav.tsx"), "utf8");
  const marker = "const NAV_HTML = ";
  const start = raw.indexOf(marker);
  if (start === -1) throw new Error("NAV_HTML not found");
  const from = start + marker.length;
  const end = raw.indexOf(";\n", from);
  const literal = raw.slice(from, end);

  const state = { name: "nav", html: JSON.parse(literal) };

  sub(state, `<img src="/img/logo.svg" alt="Legency" width="231" height="57"`, `<img src="/img/breno-logo.svg" alt="Breno" width="231" height="57"`);
  sub(state, `aria-label="Legency Media home"`, `aria-label="Breno home"`, 1);

  // The menu's "Site" column becomes the page's own sections. The old list is
  // removed first so the eyebrow rewrite below cannot leave two of them.
  drop(state, `<ul class="tsnav__ul"`);
  const siteLinks = [
    ["#problem", "The problem"],
    ["#how-it-works", "How it works"],
    ["#knowledge", "What Breno holds"],
    ["#portability", "Portability"],
    ["#trust", "Trust and control"],
    ["#vision", "What comes next"],
    ["#start", "Start here"],
  ]
    .map(([href, label]) => `<li${astro("wpvy4v7s")}><a class="tsnav__li" href="${href}"${astro("wpvy4v7s")}>${label}</a></li>`)
    .join("");
  elem(
    state,
    `<p class="tsnav__eyebrow tsnav__eyebrow--site"`,
    `<p class="tsnav__eyebrow tsnav__eyebrow--site"${astro("wpvy4v7s")}>Site</p>` +
      `<ul class="tsnav__ul"${astro("wpvy4v7s")}>${siteLinks}</ul>`
  );
  drop(state, `<div class="tsnav__social"`);

  // The services mega-column becomes what Breno actually does, grouped the
  // same way: three groups, each a title and a one-line explanation.
  const navGroups = [
    {
      label: "Preserve",
      links: [
        ["#how-it-works", "How it works", "Capturing what you already know, keeping it in open formats, and holding it without rewriting it."],
        ["#knowledge", "What Breno holds", "Documents, decisions, meeting notes, research and the reasoning that connects them."],
      ],
    },
    {
      label: "Carry",
      links: [
        ["#portability", "Portability", "Read, export or delete everything Breno holds, in formats meant to outlive the product."],
        ["#trust", "Trust and control", "What goes in, what you can change, and what leaves. Nothing is inferred behind your back."],
      ],
    },
    {
      label: "Roadmap",
      links: [
        ["#vision", "Available now", "The product as it stands, described without the parts that do not exist yet."],
        ["#start", "Start here", "Three ways into the page if you would rather read than scroll."],
      ],
    },
  ];
  const groupsHtml = navGroups
    .map(
      (g) =>
        `<div class="tsnav__group"${astro("wpvy4v7s")}>` +
        `<span class="tsnav__group-label"${astro("wpvy4v7s")}>${g.label}</span>` +
        `<ul class="tsnav__group-list"${astro("wpvy4v7s")}>` +
        g.links
          .map(
            ([href, title, blurb]) =>
              `<li${astro("wpvy4v7s")}><a class="tsnav__link" href="${href}"${astro("wpvy4v7s")}>` +
              `<span class="tsnav__link-title"${astro("wpvy4v7s")}>${title}</span>` +
              `<span class="tsnav__link-blurb"${astro("wpvy4v7s")}>${blurb}</span>` +
              `</a></li>`
          )
          .join("") +
        `</ul></div>`
    )
    .join("");
  elem(state, `<div class="tsnav__groups"`, `<div class="tsnav__groups"${astro("wpvy4v7s")}>${groupsHtml}</div>`);

  sub(
    state,
    `<p class="tsnav__book-title"${astro("wpvy4v7s")}>Let's talk about your next priorities.</p>`,
    `<p class="tsnav__book-title"${astro("wpvy4v7s")}>Start keeping what you already know.</p>`
  );

  sub(state, `>Get in touch</span>`, `>Request early access</span>`, 3);
  sub(state, `href="/get-in-touch/"`, `href="/register"`, "*");

  // The theme control. The original site had no dark mode, so there is no
  // markup to carry over and this is the one element added to the navigation.
  // It is written here rather than in the component so that the bar stays a
  // single piece of markup; the behaviour is bound by delegation from
  // ClientInteractions.
  //
  // Both icons are always in the markup and the stylesheet shows one or the
  // other based on the theme, so the control is right on the first paint rather
  // than after hydration. The label is the one thing that needs JavaScript —
  // it names the theme being switched to, not the one being shown.
  const themeToggle =
    `<button class="theme-toggle" type="button" data-theme-toggle aria-label="Switch to dark theme">` +
    `<svg class="theme-toggle__sun" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" aria-hidden="true">` +
    `<circle cx="12" cy="12" r="4.2"/>` +
    `<path d="M12 2.4v2.2M12 19.4v2.2M4.2 12H2M22 12h-2.2M6.3 6.3 4.8 4.8M19.2 19.2l-1.5-1.5M17.7 6.3l1.5-1.5M4.8 19.2l1.5-1.5"/>` +
    `</svg>` +
    `<svg class="theme-toggle__moon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round" aria-hidden="true">` +
    `<path d="M20.5 14.3A8.5 8.5 0 0 1 9.7 3.5a8.5 8.5 0 1 0 10.8 10.8Z"/>` +
    `</svg>` +
    `</button>`;
  sub(state, `<button class="tsnav__toggle"`, themeToggle + `<button class="tsnav__toggle"`);

  return state;
}

// ---------------------------------------------------------------------------

fs.mkdirSync(OUT, { recursive: true });

const home = buildHome();
const nav = buildNav();

// The stylesheet gates the whole vision panel behind `is-sticky`: without it
// the panel loses its grid, its height, its images and all but the first of
// its three points. The original added the class from its scroll script, which
// meant a collapsed section whenever that script had not run yet. Setting it
// in the markup makes the section correct on first paint; the scroll
// behaviour is layered on top by ClientInteractions.
re(
  home,
  /(<div class="separates__panel)"/g,
  '$1 is-sticky"',
  1
);

// The arc scene is a UnicornStudio WebGL canvas, and its scene file
// (/scene/band-loop.json) is not in the export. The SVG arc beneath it is the
// part that is actually visible, so the canvas host is left in place and only
// the attributes that would ask for the missing file are dropped.
re(
  home,
  /\sdata-us-(?:project-src|fps|scale|dpi|lazyload)="[^"]*"/g,
  "",
  5
);

// The original page carried its own <main> and <footer>. Both belong to the
// marketing layout now, so the page component renders the sections alone and
// the footer is lifted out to be placed after </main> where it belongs in the
// document outline. Splitting here rather than in the component keeps the
// markup in one piece and the separation reviewable.
const mainOpen = home.html.indexOf("<main>");
const mainClose = home.html.indexOf("</main>");
const footerOpen = home.html.indexOf("<footer");
if (mainOpen === -1 || mainClose === -1 || footerOpen === -1 || footerOpen < mainClose) {
  failures.push("[home] could not separate <main> from <footer>");
}
const footer = {
  name: "footer",
  html: home.html.slice(footerOpen),
};
home.html = home.html.slice(mainOpen + "<main>".length, mainClose);
home.name = "home";

// React compares the markup string it was handed against what the browser
// parsed out of it, and the two disagree about attributes written without a
// value: the string says `data-tier-card`, the parsed DOM says
// `data-tier-card=""`, and hydration reports a mismatch it will not patch up.
// Writing the empty value explicitly makes the string and the DOM agree.
// Everything here is a data-* hook or the `hidden` attribute — no boolean
// attribute on the page depends on being written bare.
for (const state of [home, nav, footer]) {
  const before = state.html;
  state.html = state.html
    .replace(/\s(data-[a-z0-9-]+)(?=[\s>])/g, ' $1=""')
    .replace(/\shidden(?=[\s>])/g, ' hidden=""');
  const n = (before.match(/\s(?:data-[a-z0-9-]+|hidden)(?=[\s>])/g) || []).length;
  stats.push(`${state.name}: ${n}x bare attribute values written out`);
}

// Nothing from the old brand may survive the transform.
//
// The client names are here because the wall's hidden names list was missed
// once: the marks were replaced, the list that names them was not, and nothing
// in the page looked wrong. The list is clipped rather than removed, so it is
// exactly the kind of thing a visual check cannot catch.
const LEFTOVERS = [
  "legencymedia",
  "Legency",
  "Webflow",
  "website projects",
  "Clients and",
  "KinchLyons",
  "Blueflame AI",
  "ChannelSight",
  "webflow.com/@",
  "google.com/maps",
  "google.com/preferences",
  "get-in-touch",
  "/case-studies/",
  "/blog/",
  "/industries/",
  "/services/",
  "Badge-enterprise",
  "badge-enterprise",
];

for (const [name, state] of [["home", home], ["nav", nav], ["footer", footer]]) {
  for (const bad of LEFTOVERS) {
    const n = state.html.split(bad).length - 1;
    if (n > 0) failures.push(`[${name}] leftover "${bad}" x${n}`);
  }
}

// Every element that is opened must be closed, in order.
//
// This is the check that was missing. A single `</a>` mistyped as `</span>`
// left three anchors open, and because the browser's adoption-agency algorithm
// re-parents everything that follows an open anchor, the damage surfaced as a
// hydration mismatch in the footer — a long way from the line that caused it.
// Counting tags here turns a five-minute browser investigation into a build
// failure that names the element.
const VOID = new Set([
  "area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta",
  "param", "source", "track", "wbr", "path", "circle", "rect", "line", "polyline",
  "polygon", "ellipse", "stop", "use", "feGaussianBlur", "feColorMatrix", "feTurbulence",
]);

for (const [name, state] of [["home", home], ["nav", nav], ["footer", footer]]) {
  const stack = [];
  const tags = state.html.matchAll(/<(\/?)([a-zA-Z][a-zA-Z0-9-]*)((?:"[^"]*"|[^>"])*)>/g);
  for (const match of tags) {
    const [, closing, rawTag, attrs] = match;
    const at = match.index;
    const tag = rawTag.toLowerCase();
    if (VOID.has(rawTag) || VOID.has(tag) || attrs.trimEnd().endsWith("/")) continue;
    if (!closing) {
      stack.push(tag);
      continue;
    }
    const open = stack[stack.length - 1];
    if (open !== tag) {
      failures.push(
        `[${name}] </${tag}> closes <${open}> at char ${at}: ` +
          JSON.stringify(state.html.slice(at - 160, at + 40))
      );
      break;
    }
    stack.pop();
  }
  if (stack.length) failures.push(`[${name}] ${stack.length} unclosed: ${stack.slice(-6).join(" > ")}`);
}

if (failures.length) {
  console.error("FAILED\n" + failures.map((f) => "  " + f).join("\n"));
  process.exit(1);
}

fs.writeFileSync(path.join(OUT, "home.html"), home.html);
fs.writeFileSync(path.join(OUT, "nav.html"), nav.html);
fs.writeFileSync(path.join(OUT, "footer.html"), footer.html);
console.log(`home.html   ${home.html.length} chars`);
console.log(`nav.html    ${nav.html.length} chars`);
console.log(`footer.html ${footer.html.length} chars`);
console.log(`${stats.length} substitutions applied`);
