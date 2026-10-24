# Demo access links

A demo access link signs a visitor straight into a prepared workspace with no login and no registration.
It is for handing a named person (a mentor, an investor) a look around — not a sharing feature.

- Each link works **twice** by default. The third use is refused with *"This demo link has already been used the
  maximum number of times"*.
- Each link signs in as its **own read-only member (role `viewer`)** of one workspace. Links are independent.
- A link expires (7 days by default) and can be revoked at any time.
- Only the SHA-256 of the token is stored (`demo_access_links`, migration 106). The URL is printed **once**, when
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
form `https://<PRODUCTION_WEB_URL>/demo-access?token=bdm_…`. Options: `-max-uses 2`, `-ttl 168h`, `-email x@y`
(one link for an existing or new viewer), `-name`.

Local development (from `apps/api`, against the dev database; use the dev Postgres published on 5433):

```bash
DB_PORT=5433 go run ./cmd/demo-access mint -org <WORKSPACE_UUID> -label mentor -count 3 \
  -email-domain harbourline.example -base-url http://localhost:3222
```

The workspace must already exist and hold the data you want shown. Production has no demo workspace of its own:
create or import one first, and note its id (`./deploy.sh psql`, `SELECT id, name FROM organizations;`).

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
  do not run it, but opening the link yourself to "test it" spends one of its two uses: mint a spare for testing.
- The endpoint is rate limited per IP (10 attempts a minute) like login.
