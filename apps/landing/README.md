# Breno — landing site

The public marketing site for **Breno — Intelligence that stays with you.**

Standalone Next.js 15 app (App Router). It is intentionally self-contained: it
does not import from `apps/web` or any workspace package, so it can be built and
deployed on its own.

```bash
npm install
cp .env.example .env.local   # optional for local dev
npm run dev                  # http://localhost:3001
npm run build && npm start   # production
```

Port **3001**, so it can run alongside the app (`apps/web`, port 3000).

---

## What this is

Breno is a persistent intelligence platform. The MVP is knowledge preservation
and portability: keeping the decisions, context and reasoning that are hardest
to reconstruct available across the tools you already use.

The site leads with that. It does not present future capability as shipped — the
Vision section is explicitly marked as direction, not product.

## Structure

```
app/
  layout.tsx              root shell: fonts, metadata, theme bootstrap
  (marketing)/            public pages — header, footer, main
    page.tsx              the landing page, composed from sections
  (auth)/                 auth pages — minimal chrome, no marketing nav
    login/  register/
  api/auth/               BFF route handlers (see below)
  opengraph-image.tsx     OG card, generated with next/og
  icon.svg  robots.ts  sitemap.ts  not-found.tsx
components/
  sections/               one file per landing-page section
  auth/                   Field, PasswordField, FormError, the two forms
  layout/  ui/  theme/  brand/
lib/
  site.ts                 canonical URLs and navigation
  auth-client.ts          browser-side auth calls + redirect guard
  theme.ts                theme preference and the pre-paint script
  server/backend.ts       server-only API origin and cookie handling
  personal-email.ts       personal/disposable domain list
middleware.ts             keeps signed-in visitors off /login and /register
```

## Design system — "Ink & Paper"

Monochrome by construction. Colour is a *role*, not a value: components use
`text-ink`, `bg-canvas`, `border-line` and so on, and the role resolves to a
different value per theme. No component names a colour directly, which is what
makes dark mode a real theme rather than an inversion.

Roles are declared once as CSS variables in `app/globals.css` and exposed to
Tailwind in `tailwind.config.ts` as `rgb(var(--x) / <alpha-value>)`.

Because the palette has no colour to spend, **state is carried by shape, fill
and weight**: errors use a ✕ mark plus medium weight, not red. Inversion (white
on black, black on white) is the loudest thing available and is reserved for the
single primary action per screen.

Type: Fraunces (display), Inter (body), JetBrains Mono (labels) via
`next/font/google` — self-hosted at build time, no runtime request to Google.

### Dark mode

Three states — light, dark, system — persisted in `localStorage` under
`breno-theme`. A pre-paint inline script in `app/layout.tsx` applies the class
before first paint, so there is no flash of the wrong theme, and the toggle is
server-rendered so it does not pop in. Without JavaScript a
`prefers-color-scheme` fallback still applies, guarded by
`:root:not(.light):not(.dark)` so it never fights an explicit choice.

Adding a component? Check it in **both** themes. A value that looks right in
light but is hard-coded will not adapt.

## Authentication

Login and registration are real. There is no mock path.

The browser never sees a token. `lib/auth-client.ts` posts credentials to the
BFF routes in `app/api/auth/`, which proxy to the Go API and write the session
as **httpOnly** cookies:

| Cookie          | Path        | Lifetime | Purpose                    |
| --------------- | ----------- | -------- | -------------------------- |
| `token`         | `/`         | 24h      | access token               |
| `refresh_token` | `/api/auth` | 14d      | refresh                    |
| `sirmx_edition` | `/`         | 24h      | readable; personal vs. org |

If the backend is unreachable the BFF answers **502 and sets no cookie** —
a failed sign-in can never look like a successful one.

Once a session exists the visitor is handed to the app origin:
`…/library` for a personal account, `…/dashboard` for an organisation. A
`?redirect=` parameter is honoured only when it is a same-origin absolute path;
`//evil.example`, `https://evil.example` and backslash forms fall back to the
home path.

**Sessions are not shared across origins by default.** The landing site (:3001)
and the app (:3000) are separate origins, so their cookies are host-only:
signing in here does not sign you in there. Deploy both under one parent domain
and set `COOKIE_DOMAIN=.yourdomain` to share the session. See `.env.example`.

OAuth/SSO buttons are deliberately absent — those callbacks live in `apps/web`,
and a button here would have nowhere real to go. Password reset links out to the
app.

### Validation

Mirrored on both sides. The client checks email shape, password length (≥ 8) and
confirmation match, and rejects personal domains for organisation accounts. The
BFF routes repeat the essential checks server-side, since client validation is a
courtesy, not a control.

## Environment

| Variable               | Default                 | Notes                                  |
| ---------------------- | ----------------------- | -------------------------------------- |
| `NEXT_PUBLIC_API_URL`  | `http://localhost:8080` | Go API origin; `/api/v1` optional      |
| `NEXT_PUBLIC_SITE_URL` | `http://localhost:3001` | canonical origin — set in production   |
| `NEXT_PUBLIC_APP_URL`  | `http://localhost:3000` | where a session is handed over         |
| `COOKIE_DOMAIN`        | unset                   | set to share sessions across subdomains |

## Notes

- **No icon library.** All iconography is inline SVG in `components/ui/icons.tsx`
  — a handful of glyphs did not justify a dependency.
- **No new brand asset.** The only logos in the repo are the sirmX wordmark, so
  the Breno mark (`components/brand/logo.tsx`) is drawn from two offset squares.
  Replace it when a real mark exists.
- The `/login` and `/register` pages resolve `?redirect=` on the **server**. Do
  not reintroduce `useSearchParams` there: it forces the subtree to render on the
  client and the form markup drops out of the served HTML.
