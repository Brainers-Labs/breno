# Deploying the web app and the landing site to Vercel

Two Vercel projects, one repository, deployed by GitHub Actions
(`.github/workflows/deploy-vercel.yml`):

| Project | Source | What it is |
|---|---|---|
| `breno-web` | `apps/web` | The product: sign-in, Home, Knowledge, Sources, Memory, Export |
| `breno-landing` | `apps/landing` | The marketing site |

A third project, the admin monitoring site, will be added later; see
[Adding another app](#adding-another-app).

The repository belongs to an organization, so the Vercel Git integration is not
used. Each app's `vercel.json` sets `git.deploymentEnabled: false`, so even if
someone connects the repo to a project, Vercel will not deploy on its own.

## What triggers a deploy

| Event | Result |
|---|---|
| Pull request into `main` | A **preview** deployment of each app whose files changed |
| Push to `main` | A **production** deployment of each app whose files changed |
| Manual run (Actions → Deploy to Vercel → Run workflow) | Either app or both. Production only if the run is on `main` and "production" is ticked |

"Files changed" means anything under that app's folder, plus the shared pieces
(`packages/design-tokens/`, `scripts/sync-tokens.mjs`) and the workflow itself,
which redeploy both. A change that only touches docs or the API deploys nothing.
Pull requests from forks are skipped (they get no secrets).

## One-time setup

You need a Vercel account (or team) to own both projects. You do **not** need to
connect GitHub to Vercel, and the dashboard's "Add New → Project" flow, which
insists on importing a repository, is not used. Projects are created from a
terminal.

1. **Sign in to the Vercel CLI** (opens your browser to approve):

   ```bash
   npx vercel@64.0.2 login
   ```

2. **Create the two empty projects** (no repository needed). If your projects
   belong to a team, add `--scope <team-slug>`:

   ```bash
   npx vercel@64.0.2 project add breno-web
   npx vercel@64.0.2 project add breno-landing
   ```

3. **Set each project's Root Directory.** The dashboard does it under Project
   → Settings → General → Root Directory, or from a terminal (no token needed,
   it uses your CLI sign-in):

   ```bash
   TEAM=<your team id, team_...>   # shown by `vercel project inspect` or in project.json
   npx vercel@64.0.2 api "/v9/projects/breno-landing?teamId=$TEAM" -X PATCH -F rootDirectory=apps/landing -F framework=nextjs
   npx vercel@64.0.2 api "/v9/projects/breno-web?teamId=$TEAM"     -X PATCH -F rootDirectory=apps/web     -F framework=nextjs
   ```

   This setting matters: the workflow runs the Vercel CLI from the repository
   root, and the Root Directory is how it finds each app. Without it the deploy
   step fails with "Please ensure project dependencies have been installed".

4. **Read the ids.** Linking writes `.vercel/project.json`
   (git-ignored; do not commit it):

   ```bash
   npx vercel@64.0.2 link --yes --project breno-web     && cat .vercel/project.json
   npx vercel@64.0.2 link --yes --project breno-landing && cat .vercel/project.json
   ```

   Run from the repository root. `orgId` is the same in both; each has its own
   `projectId`. Delete `.vercel` afterwards (it is git-ignored anyway).

5. **Create a token** in the dashboard: Account Settings → Tokens. Name it
   `github-actions-breno`. It is shown once.

6. **Add four GitHub secrets** (Settings → Secrets and variables → Actions, or
   with `gh secret set NAME` and paste the value at the prompt, so it never
   lands in your shell history):

   | Secret | Value |
   |---|---|
   | `VERCEL_TOKEN` | the token from step 5 |
   | `VERCEL_ORG_ID` | `orgId` from step 4 |
   | `VERCEL_PROJECT_ID_WEB` | `projectId` of `breno-web` |
   | `VERCEL_PROJECT_ID_LANDING` | `projectId` of `breno-landing` |

7. **Optional but recommended:** create two GitHub Environments, `production`
   and `preview` (Settings → Environments). Add "Required reviewers" to
   `production` and every push to `main` will wait for approval before going
   live. The workflow already uses these environment names, and GitHub shows
   each deployment's URL on the pull request.
8. **Set the environment variables** in each Vercel project (below), in the
   dashboard (Project → Settings → Environment Variables) or with
   `vercel env add NAME production` from the app's folder. The workflow pulls
   them with `vercel pull`; nothing is stored in the repo.

If a secret is missing the deploy job fails immediately with a message naming
it, before anything is built.

## Environment variables (set in Vercel, per project)

`NEXT_PUBLIC_*` values are inlined **at build time**, so they must exist in the
project before the build runs, and changing one needs a redeploy.

### `breno-web` (apps/web)

| Variable | Needed | Notes |
|---|---|---|
| `NEXT_PUBLIC_API_URL` | **Yes** | The public origin of the Go API, e.g. `https://api.example.com`. With or without `/api/v1`. **If unset it falls back to `http://localhost:8080` and every call fails.** See "The API" below |
| `NEXT_PUBLIC_SITE_URL` | Yes | The landing site's origin, for links back to it |
| `COOKIE_DOMAIN` | Production | The shared parent domain, e.g. `.example.com`, so the landing and the app can share sign-in state. Leave unset on preview |
| `NEXT_PUBLIC_SENTRY_DSN`, `SENTRY_DSN` | No | Error tracking is off without them |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | No | Tracing is a no-op without it |

### `breno-landing` (apps/landing)

| Variable | Needed | Notes |
|---|---|---|
| `NEXT_PUBLIC_SITE_URL` | Yes | The landing's own origin; used for canonical URLs and the share image |
| `NEXT_PUBLIC_APP_URL` | Yes | The app's origin; the Sign in / Start free buttons point here |
| `NEXT_PUBLIC_API_URL` | If the landing's sign-in handoff is used | Same API origin as above |
| `COOKIE_DOMAIN` | Production | Same value as the app's |

Use **Production** and **Preview** scopes separately. A preview of the landing
should point at a preview or staging app, not production.

## The API is not on Vercel

The web app is a front end plus server routes that forward to the Go API
(`apps/api`). The API, and what it needs (Postgres with pgvector, Redis, Neo4j,
object storage), **cannot run on Vercel**. For the deployed app to work you
need the API running somewhere reachable over HTTPS and its origin in
`NEXT_PUBLIC_API_URL`. Until then a deployed app shows its sign-in page but
nobody can sign in. The landing site has no such dependency and works on its
own.

Browser requests go to the app's own server routes, not to the API, so the API
does not need CORS for the app. It does need to accept requests from Vercel's
servers (no IP allow-list that excludes them).

## Domains

Add the custom domains in each Vercel project (Settings → Domains), for example
`example.com` to the landing and `app.example.com` to the app, then set the
environment variables above to match. Set `COOKIE_DOMAIN` to the shared parent
(`.example.com`) only when both live under it.

## Rolling back

Vercel keeps every deployment. In the project: Deployments → pick the last good
production deployment → "Promote to Production" (instant, no rebuild). From a
terminal: `npx vercel rollback` with the project linked. A bad commit should
also be reverted on `main`, otherwise the next push redeploys it.

## What this does not check

- **Preview deployments are behind Vercel's own login** by default (Deployment
  Protection), so the workflow does not try to load them.
- The workflow deploys what is already on `main` or in the pull request. The
  tests and type checks live in `ci.yml`; make that required on `main` so a
  red build cannot be deployed. Branch protection is a repository setting, not
  something this workflow can enforce.
- Database migrations are **not** part of this. They run when the API starts.

## Adding another app

For the admin monitoring site (or any future Next.js app):

1. Create its Vercel project, add a `vercel.json` like the other two to its
   folder, and add a `VERCEL_PROJECT_ID_ADMIN` secret.
2. In `deploy-vercel.yml`: add its folder to the `paths:` lists, add a
   `changed` rule and a list entry in the **Decide what to deploy** step, and
   extend the `VERCEL_PROJECT_ID` expression in the `deploy` job's `env`.

## Pinned versions

The Vercel CLI is pinned (`vercel@64.0.2`) so a deploy cannot change behaviour
under you. Bump it deliberately when you want a newer one.

## Contact form (apps/landing)

`/contact` posts to `app/api/contact/route.ts`, which emails the message through the Resend HTTP API. It
sends nothing and answers `503 not_configured` until the **landing** Vercel project has:

| Variable | Needed | Value |
|---|---|---|
| `RESEND_API_KEY` | yes | a Resend API key |
| `CONTACT_FROM` | recommended | the From header on a verified Resend domain, e.g. `Breno <contact@breno.ng>`; falls back to `EMAIL_FROM`, then `Breno <contact@breno.ng>` |
| `CONTACT_TO` | no | where messages land; defaults to `contact@breno.ng` |

The sending domain needs SPF and DKIM (Resend gives the records). Until then the form shows its honest
"cannot send right now" message with a mail-app link, which is the intended behaviour, not a fault.
