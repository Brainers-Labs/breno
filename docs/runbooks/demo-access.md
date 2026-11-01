# Demo access links

A demo access link signs a visitor straight into a prepared workspace with no login and no registration.
It is for handing a named person (a mentor, an investor) a look around — not a sharing feature.

- Each link works **three times** by default. The next use is refused with *"This demo link has already been used the
  maximum number of times"*.
- Each link signs in as its **own read-only member (role `viewer`)** of one workspace. Links are independent.
- A link **does not expire by time** any more: it stops when its three uses are spent or when it is revoked. Passing
  `-ttl` at mint time (`-ttl 168h`) gives that link a lifetime again; without it the stored `expires_at` is
  `'infinity'` and `list` shows `never`.
- Only the SHA-256 of the token is stored (`demo_access_links`, migration 106). The URL is printed **once**, when
  minted, and cannot be recovered; lose it and you revoke it and mint another.
  minted, and cannot be recovered; lose it and you revoke it and mint another.
- Every attempt, granted or refused, is recorded in `demo_access_uses` (time, IP, user agent, outcome).

## What a visitor can and cannot do

The session is an ordinary one for a `viewer` (`internal/middleware/auth.go`, `viewerWriteAllowlist`); the role is
re-read from the workspace membership on every redemption and every request, so promoting the member afterwards
makes the link stop working.

| Can | Cannot |
|---|---|
| Browse everything the workspace's read rule lets a viewer see: documents, library, graph, memory, meetings, decisions | Upload, edit, delete or restore anything (every non-GET is refused with `READ_ONLY_ROLE`) |
| Search, and ask questions (`/search/ask`, memory recall, graph search/query) | Invite or remove people, change roles |
| Read their own profile and notifications | Change workspace, security or billing settings; buy credits |
| Sign out, switch workspace (they belong to one) | Create workspaces, connect sources, create API tokens |

Asking a question spends workspace credits like any other member's question, and calls the configured AI provider.
Keep that in mind before handing a link to many people.

## Mint

The command needs database access as the superuser (it reads and writes users, memberships and links). It creates
one viewer per link (`<label>-N@<domain>`, no usable password) if they don't exist, and refuses to use an existing
member who is not already a viewer.

Production (on the Contabo host, from `infra/deploy`; rebuild the image first with `./deploy.sh up` so it contains the
command and migration 106):

```bash
./deploy.sh demo-access mint -org <WORKSPACE_UUID> -label mentor -count 3 \
  -email-domain <a domain you control, e.g. demo.breno.ng> -base-url https://<PRODUCTION_WEB_URL>
```

`<PRODUCTION_WEB_URL>` is the Vercel site (the origin that serves `/login`). The command prints three URLs of the
form `https://<PRODUCTION_WEB_URL>/demo-access?token=bdm_…`. Options: `-max-uses 3`, `-ttl 168h` (omit for no
expiry at all), `-email x@y`
(one link for an existing or new viewer), `-name`.

Local development (from `apps/api`, against the dev database; use the dev Postgres published on 5433):

```bash
DB_PORT=5433 go run ./cmd/demo-access mint -org <WORKSPACE_UUID> -label mentor -count 3 \
  -email-domain harbourline.example -base-url http://localhost:3222
```

The workspace must already exist and hold the data you want shown. Production has no demo workspace of its own:
create or import one first, and note its id (`./deploy.sh psql`, `SELECT id, name FROM organizations;`).

## Sandbox links (own workspace, seeded, erased on logout)

`mint -sandbox` makes links that do **not** join an existing workspace. Every use creates a brand-new workspace
(`Harbourline Freight (demo)`, Team plan, starter credits) with the visitor as its **owner**, fills it with the 13
sample notes in `apps/api/internal/demoseed/notes` through the normal upload endpoint (real ingestion), and signs
them in. Their Home page shows: *"This account contains some demo data. Feel free to add anything you like. The
account and everything in it will be deleted the moment you log out."*

```bash
./deploy.sh demo-access mint -sandbox -label mentor -count 3 -base-url https://<PRODUCTION_WEB_URL>
```

- Needs no workspace id and no existing data: nothing in production is read or changed. Each link still works three
  times; each use builds a **fresh** sandbox because logout erased the first.
- **Seeding is aimed only at sandboxes.** The seeder is called solely with the workspace that use just created, only
  if it is registered in `demo_sandboxes`, and writes through that owner's own token. There is no command that seeds
  an arbitrary workspace.
- **Erasure** reuses the workspace purge (rows, stored files, graph, cached keys, deletion receipt) and then deletes the
  throwaway account. It runs on logout, when the link expires, and when it is revoked; the API sweeps every 10 minutes
  so a visitor who just closes the tab is erased at link expiry (the revoke command itself does not erase; the running
  API does, within 10 minutes). Since links no longer expire by time by default, that expiry branch is inert unless
  the link was minted with `-ttl`: an abandoned sandbox is erased when the **visitor logs out** or when **you revoke
  the link** — both reachable through the list output, so prefer revoking links whose visitors are done.
- A visitor is the **owner of a throwaway workspace**, so unlike viewer links they can write, invite people (email goes
  out for real if mail is configured), connect sources, and start a credit purchase. They cannot see any other
  workspace. Their usage costs the starter credits and AI-provider calls like any new sign-up.

## Inspect

```bash
./deploy.sh demo-access list      # label, uses used/allowed, expiry, state
```

Audit detail (who opened it, from where):

```sql
SELECT l.label, u.outcome, u.used_at, u.ip, u.user_agent
FROM demo_access_uses u JOIN demo_access_links l ON l.id = u.link_id ORDER BY u.used_at DESC;
```

## Revoke

```bash
./deploy.sh demo-access revoke -label mentor-2      # or -label <link id>
```

Revoking stops the link and signs out the sessions it already opened (their next request is refused). To remove the
demo access entirely, also remove the viewer from the workspace (Team page, or set
`organization_members.deleted_at`). Revoking by the shared prefix does not work: use each label.

## Limits worth knowing

- A visitor's session lasts like any session (15-minute access token, refreshed for up to 7 days) even after the
  link's uses are spent; revoke to cut it short.
- The web page redeems the link as soon as it loads in a browser. Link previews that only fetch HTML (chat apps)
  do not run it, but opening the link yourself to "test it" spends one of its three uses: mint a spare for testing.
- The endpoint is rate limited per IP (10 attempts a minute) like login.
