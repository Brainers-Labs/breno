# Deploying the API and Nango on a Contabo server

A step-by-step guide for one Contabo VPS that runs **the API and Nango only**. The web app, the
landing site and the admin portal stay on Vercel. Uploaded files go to Cloudflare R2, and a
daily encrypted backup is copied to a second R2 bucket.

```
Vercel (app.breno.ng, breno.ng, admin)  ──HTTPS──▶  api.breno.ng ─┐
                                                                  ├─ Caddy ─▶ API ─▶ Postgres, Neo4j, Redis
Slack / Google / GitHub / Jira ...  ◀─OAuth─▶  nango.breno.ng ────┤                └▶ R2 (uploads)
                                               connect.breno.ng ──┘  Nango ─▶ its own Postgres + Redis
                          every night 02:30 UTC:  ./deploy.sh backup  ─▶  R2 (breno-backups), encrypted
```

The stack itself (what each container does, what `deploy.sh` does) is described in
[deploy-backend.md](deploy-backend.md). This guide is the Contabo-specific order of work. For the
accounts-and-keys list, see [go-live-checklist.md](go-live-checklist.md).

**What was tested here and what was not.** The backup script was run end to end against a throwaway
copy of the production Postgres, Nango database and Neo4j services, with an S3 bucket and `age`
encryption: backup, off-site upload, size check, decryption, restore into a scratch database, and
a wrong key being refused. The compose changes were checked in both storage modes. **Not done:** a
real Contabo server, a real certificate, the full stack started from this commit, and a rehearsal of
rebuilding a server from a backup. Do the checks in section 11 once on the real host.

---

## 0. Before you start (about 30 minutes of accounts)

| You need | Where | Notes |
|---|---|---|
| Contabo account | contabo.com | Needs ID/payment verification; can take hours. |
| The domain's DNS | wherever `breno.ng` is managed | You will add three records. |
| A Gemini key | https://aistudio.google.com/apikey | Production will not start without a model key. |
| Resend key and a verified sender | https://resend.com | Already done. Use the same key. |
| Cloudflare account with R2 | dash.cloudflare.com, R2 | Two buckets and two tokens, below. |
| GitHub access to the repository | repo **Settings → Deploy keys** | For cloning the private repo on the server. |
| An `age` key pair | any machine you trust: `age-keygen` | For backup encryption, section 9. |

### Make two R2 buckets and two tokens

Use **new** buckets, not the `breno` bucket your development setup uses.

1. Cloudflare dashboard → **R2 Object Storage → Create bucket**: `breno-prod` (uploads).
2. Create a second bucket: `breno-backups`.
3. **R2 → Manage R2 API Tokens → Create API token**, permission **Object Read & Write**, scope
   **only `breno-prod`**. Save the Access Key ID and Secret (shown once). Call it "breno uploads".
4. Create a second token scoped **only to `breno-backups`**. Call it "breno backups".
5. From the R2 overview page, copy the S3 endpoint:
   `https://<account-id>.r2.cloudflarestorage.com`. Both tokens use the same endpoint.

Two separate tokens mean that a leaked uploads token cannot touch the backups. R2 has no object
versioning, so a deleted upload cannot be undone.

---

## 1. Order the server

1. In the Contabo customer panel, order a **Cloud VPS** (the plain VPS line is fine). Check the
   current plans on the order page; the sizing that matters:
   - **RAM: 8 GB is comfortable, 4 GB is the minimum.** Postgres, Neo4j, Redis, the API and Nango
     (a server, a database and a Redis) share the machine.
   - **Disk: 100 GB or more** (SSD or NVMe, whichever is offered). Postgres, Neo4j and Docker
     images all live there.
   - **vCPU: 4** is a good size; 2 works.
2. **Region:** the one closest to most of your users. Contabo's choices are limited (European,
   US and Asia locations); pick by latency to your users, not price.
3. **Operating system image:** **Ubuntu 24.04**.
4. **Login:** add your **SSH public key** at order time. If you don't have one, on your own
   computer run `ssh-keygen -t ed25519` and paste the contents of the `.pub` file.
5. **Add-ons:** an extra IPv4 is not needed. Contabo's paid auto-backup add-on is optional; the
   script in this guide does not depend on it.
6. Finish the order. Provisioning can take from minutes to a few hours. Contabo emails the server's
   **IPv4 address**. Write it down: it is `SERVER_IP` below.

---

## 2. DNS

Add three **A records** pointing at `SERVER_IP`:

| Name | Type | Value |
|---|---|---|
| `api.breno.ng` | A | `SERVER_IP` |
| `nango.breno.ng` | A | `SERVER_IP` |
| `connect.breno.ng` | A | `SERVER_IP` |

If the DNS is on Cloudflare, set each record to **DNS only** (grey cloud), not proxied. Caddy gets
its own certificates and needs to reach the server directly.

`app.breno.ng` and `breno.ng` stay pointing at Vercel.

Check from your computer (may take a few minutes): `nslookup api.breno.ng` shows `SERVER_IP`.

---

## 3. First login: a normal user, key-only SSH, no root login

Do this in order, and do not skip a test. The order is what keeps you from locking yourself out.
Replace `SERVER_IP` with the server's address. The user is called `deploy` here; if you already
created a different one, use that name everywhere instead.

### 3.1 On your own computer: make an SSH key (once)

PowerShell on Windows, or any terminal on Mac/Linux:

```bash
ssh-keygen -t ed25519
```

Press Enter at every question (a passphrase is optional). It creates `id_ed25519` (private, never
share it) and `id_ed25519.pub` (public). If the files already exist, keep them.

### 3.2 Log in as root and create the user

Use the root password from Contabo's email (or your key, if you gave one when ordering):

```bash
ssh root@SERVER_IP
```

Then, on the server:

```bash
adduser --disabled-password --gecos "" deploy
usermod -aG sudo deploy
echo "deploy ALL=(ALL) NOPASSWD:ALL" > /etc/sudoers.d/deploy
chmod 440 /etc/sudoers.d/deploy
visudo -cf /etc/sudoers.d/deploy
mkdir -p /home/deploy/.ssh
chmod 700 /home/deploy/.ssh
chown deploy:deploy /home/deploy/.ssh
```

`visudo -cf` must print `parsed OK`. Leave this terminal open.

### 3.3 Put your public key on the user

**From a second terminal on your own computer** (not the server), PowerShell:

```powershell
Get-Content $env:USERPROFILE\.ssh\id_ed25519.pub | ssh root@SERVER_IP "cat >> /home/deploy/.ssh/authorized_keys && sed -i 's/\r$//' /home/deploy/.ssh/authorized_keys && chown deploy:deploy /home/deploy/.ssh/authorized_keys && chmod 600 /home/deploy/.ssh/authorized_keys && echo KEY_ADDED"
```

On Mac or Linux use this instead (`ssh-copy-id` needs the user to have a password, which this user does
not):

```bash
cat ~/.ssh/id_ed25519.pub | ssh root@SERVER_IP "cat >> /home/deploy/.ssh/authorized_keys && chown deploy:deploy /home/deploy/.ssh/authorized_keys && chmod 600 /home/deploy/.ssh/authorized_keys && echo KEY_ADDED"
```

It asks for root's password and prints `KEY_ADDED`. (The `sed` in the PowerShell version removes a
Windows line ending that would otherwise corrupt the key.) If you ordered the server with your key
already in place, you can instead run on the server:
`cp /root/.ssh/authorized_keys /home/deploy/.ssh/ && chown deploy:deploy /home/deploy/.ssh/authorized_keys && chmod 600 /home/deploy/.ssh/authorized_keys`.

### 3.4 Test the new user. Do not go on until this works

In a **new** terminal on your computer:

```bash
ssh deploy@SERVER_IP
sudo whoami
```

You must get in **without being asked for a password**, and `sudo whoami` must print `root`. If it
asks for a password or says `Permission denied (publickey)`, stop: the key is not on the server
correctly (see "If something goes wrong" below). **Keep the root terminal open.**

### 3.5 Turn off root login and password login

In the `deploy` terminal:

```bash
sudo tee /etc/ssh/sshd_config.d/00-hardening.conf >/dev/null <<'EOF'
PermitRootLogin no
PasswordAuthentication no
EOF
sudo sshd -t && echo CONFIG_OK
sudo sshd -T | grep -E '^(permitrootlogin|passwordauthentication)'
```

Why a file named `00-`: SSH reads the files in `/etc/ssh/sshd_config.d/` in name order and uses the
**first** value it finds. Ubuntu's cloud image ships `50-cloud-init.conf` with
`PasswordAuthentication yes`, which beats a later `no`. A file that sorts first cannot be overridden,
and editing `/etc/ssh/sshd_config` alone does **not** work.

The last command must print exactly:

```
permitrootlogin no
passwordauthentication no
```

If either says `yes`, do not restart; something still overrides the file
(`grep -rn PasswordAuthentication /etc/ssh/`). When both say `no`:

```bash
sudo systemctl restart ssh
```

### 3.6 Test again from a third terminal

```bash
ssh deploy@SERVER_IP                                # must log you in
ssh root@SERVER_IP                                  # must say: Permission denied
ssh -o PubkeyAuthentication=no deploy@SERVER_IP     # must say: Permission denied (no password allowed)
```

Only now close the old root terminal.

### If something goes wrong

- **`ssh deploy@...` says `Permission denied (publickey)`.** On the server, `cat /home/deploy/.ssh/authorized_keys` must show
  your whole `ssh-ed25519 ...` line on **one** line, and `ls -ld /home/deploy/.ssh` must show owner
  `deploy` and mode `drwx------`. Re-run 3.3.
- **Locked out after 3.5.** Use Contabo's **VNC console** in the customer panel (a browser console
  that does not use SSH) and log in as root with the Contabo password. Then
  `rm /etc/ssh/sshd_config.d/00-hardening.conf && systemctl restart ssh` brings password login back,
  and you can redo 3.3 and 3.4.
- **`Connection timed out`.** Wait ten minutes if you have just failed several logins (`fail2ban` bans
  an address for a while), or check `ufw` and the Contabo firewall.
- **Last resort.** Reinstall the server from the Contabo panel, adding your public key at that time.

### 3.7 Firewall, updates and the basics

As `deploy`:

```bash
sudo apt-get update && sudo apt-get -y upgrade
sudo apt-get install -y ufw fail2ban unattended-upgrades ca-certificates curl git openssl age rclone util-linux
sudo timedatectl set-timezone UTC

sudo ufw default deny incoming && sudo ufw default allow outgoing
sudo ufw allow OpenSSH && sudo ufw allow 80/tcp && sudo ufw allow 443/tcp
sudo ufw --force enable
sudo ufw status
```

`ufw allow OpenSSH` comes **before** `enable`, or you would cut off your own session. Only SSH, 80 and
443 are open. Postgres, Neo4j, Redis and the Nango services are not published to the internet.

Optional but sensible on a small disk, a 2 GB swap file:

```bash
sudo fallocate -l 2G /swapfile && sudo chmod 600 /swapfile && sudo mkswap /swapfile && sudo swapon /swapfile
echo '/swapfile none swap sw 0 0' | sudo tee -a /etc/fstab
```

Everything below runs as `deploy`.

---

## 4. Install Docker

```bash
curl -fsSL https://get.docker.com | sudo sh
sudo usermod -aG docker deploy
# cap container logs so they cannot fill the disk
echo '{"log-driver":"json-file","log-opts":{"max-size":"20m","max-file":"5"}}' | sudo tee /etc/docker/daemon.json
sudo systemctl restart docker
exit
```

Log in again (`ssh deploy@SERVER_IP`) so the group applies, then check: `docker run --rm hello-world`.

---

## 5. Get the code

The repository is private, so the server needs a read-only deploy key:

```bash
ssh-keygen -t ed25519 -N "" -f ~/.ssh/breno_deploy -C "breno contabo"
cat ~/.ssh/breno_deploy.pub
```

On GitHub: repository **Settings → Deploy keys → Add deploy key**, paste it, leave "Allow write
access" **off**. Then:

```bash
printf 'Host github.com\n  IdentityFile ~/.ssh/breno_deploy\n  IdentitiesOnly yes\n' >> ~/.ssh/config
git clone git@github.com:Brainers-Labs/breno.git
cd breno/infra/deploy
```

---

## 6. Configure

```bash
./deploy.sh init     # creates .env (mode 600) with fresh random secrets
nano .env
```

`init` generates the database, Redis, Neo4j, JWT, encryption and Nango secrets for you. **Do not
reuse values from your development `.env`.** Fill in these lines (everything not listed can stay):

```bash
# where it lives
API_DOMAIN=api.breno.ng
FRONTEND_URL=https://app.breno.ng

# a model key (required)
GEMINI_API_KEY=<your key>

# uploads go to R2 (leave S3_ENDPOINT empty only if you want the bundled MinIO on this disk)
S3_ENDPOINT=https://<account-id>.r2.cloudflarestorage.com
S3_REGION=auto
S3_BUCKET=breno-prod
S3_ACCESS_KEY_ID=<the "breno uploads" token's key id>
S3_SECRET_ACCESS_KEY=<its secret>

# email
RESEND_API_KEY=<your key>
EMAIL_FROM="Breno <info@breno.ng>"

# Nango on this server
NANGO_ENABLED=true
NANGO_DOMAIN=nango.breno.ng
NANGO_CONNECT_DOMAIN=connect.breno.ng

# backups (section 9)
BACKUP_AGE_RECIPIENT=<your age public key>
BACKUP_S3_BUCKET=breno-backups
BACKUP_S3_ENDPOINT=https://<account-id>.r2.cloudflarestorage.com
BACKUP_S3_ACCESS_KEY_ID=<the "breno backups" token's key id>
BACKUP_S3_SECRET_ACCESS_KEY=<its secret>
BACKUP_S3_REGION=auto
```

Leave `PAYSTACK_SECRET_KEY` empty until you have it. Checkout then honestly reports it is
unavailable. WhatsApp and Zoom stay empty as well.

> **Copy `.env` to a safe place off the server now** (a password manager, an encrypted drive).
> `CREDENTIAL_ENCRYPTION_KEY` and `NANGO_ENCRYPTION_KEY` cannot be recovered. Lose them and every
> stored connector credential and Nango connection is unreadable, even from a perfect backup.
> (The nightly backup also carries `.env` inside the encrypted archive, but you need your age
> private key to open it, so keep a separate copy.)

---

## 7. Start it

```bash
./deploy.sh up
```

This builds the API image (a few minutes the first time), starts the datastores, applies the
database migrations, sets the API role's password, starts the API and Nango, and puts Caddy in
front. It waits until `/api/v1/health/ready` answers and prints the result.

Check from your own computer:

```bash
curl https://api.breno.ng/api/v1/health/ready
```

Postgres, Neo4j and Redis should each say `up`. The first request can take several seconds while
Caddy gets the certificate. If it never works, the cause is almost always a DNS record that has not
spread yet or ports 80/443 closed. `./deploy.sh status` and `./deploy.sh logs caddy` show more.

If it fails with "refusing to start with APP_ENV=production: …", the message names the exact rule.

---

## 8. Nango (connected tools)

1. Open `https://nango.breno.ng` in a browser. The login is the username `breno` (or your
   `NANGO_DASHBOARD_USERNAME`) and `NANGO_DASHBOARD_PASSWORD` from `.env`
   (`grep NANGO_DASHBOARD_PASSWORD .env`).
2. In the dashboard open **Environment Settings** and copy the **Secret key** of the
   environment you will use (Nango creates `dev` and `prod`; pick one and keep to it).
3. Put it in `.env` as `NANGO_SECRET_KEY=...`, then run `./deploy.sh up` again so the API can talk
   to Nango.
4. Create the developer apps for the tools you want (Google, Slack, GitHub, Atlassian, Linear,
   Notion). **Every app's redirect URL is `https://nango.breno.ng/oauth/callback`.** Where to click
   in each provider is in `infra/docker/nango/.env.example` (and `env.md`, Part 3). Put each
   client id and secret in `.env`. The GitHub App's private key goes in `infra/deploy/secrets/github-app.pem`.
5. Register them in Nango: `./deploy.sh nango-setup`.

Integrations you leave blank are simply skipped.

---

## 9. Daily backup

What the nightly backup contains (all in one encrypted file): Breno's database, Nango's database,
the Neo4j graph, and `.env` plus `secrets/`. Uploaded files are already in R2; Redis is rebuilt
from Postgres and is not backed up.

### 9.1 One-time setup

On **your own computer** (not the server), make the key pair:

```bash
age-keygen -o breno-backup-key.txt
```

The file prints a line `# public key: age1...`. The **public key** goes into the server's `.env`
as `BACKUP_AGE_RECIPIENT` (section 6). The **private key file stays off the server**, in your
password manager and one offline copy. Anyone with it can read every backup, and without it
nobody can; there is no recovery.

### 9.2 Run it once by hand

```bash
cd ~/breno/infra/deploy
./deploy.sh backup
```

Expect lines for Postgres, Nango, Neo4j, configuration, encrypting, copying off-site, pruning, then
`done: breno-<time>.tar.age (documents=…, users=…)`. It fails loudly (and exits non-zero) if a
dump is unreadable, the graph export is empty, the upload is the wrong size, or a key is missing.

Then check the file really arrived: in the Cloudflare dashboard open `breno-backups`, folder
`breno/`.

### 9.3 Schedule it (02:30 UTC every day)

```bash
crontab -e
```

Add this line (use the real path of your clone):

```cron
30 2 * * * cd /home/deploy/breno/infra/deploy && ./deploy.sh backup >> /home/deploy/breno-backup.log 2>&1
```

- Off-site copies older than 30 days are deleted automatically (`BACKUP_RETENTION_DAYS`), and
  local copies older than 3 days (`BACKUP_LOCAL_DAYS`).
- Know when it stops: make a free check at https://healthchecks.io with a 24-hour period and
  1-hour grace, and put its ping URL in `.env` as `BACKUP_HEALTHCHECK_URL`. The script pings it on
  success and on failure, so a silent cron is noticed.
- Look at the log now and then: `tail -n 30 ~/breno-backup.log`.

### 9.4 Prove a backup can be restored (do this once now, then monthly)

A backup you have never restored is a guess. From your computer, copy the private key to the
server, run the check, and delete the key:

```bash
scp breno-backup-key.txt deploy@SERVER_IP:/home/deploy/breno/infra/deploy/backups/key.txt
ssh deploy@SERVER_IP
cd ~/breno/infra/deploy
BACKUP_AGE_IDENTITY_FILE=backups/key.txt ./deploy.sh backup-verify
shred -u backups/key.txt
```

It downloads the newest backup, decrypts it, restores the database into a scratch database (the
live one is untouched), and compares the document count with the manifest. The last line should be
`restore check passed`. It also refuses a backup older than 30 hours.

### 9.5 If you ever need to restore for real

The data steps are in [restore.md](restore.md) (Postgres, Nango, Neo4j); the encryption and
unpacking step for this archive is:

```bash
age --decrypt -i breno-backup-key.txt breno-<stamp>.tar.age | tar -x -C ./restore-here
# restore-here contains postgres.dump, nango.dump, neo4j.cypher, env.tar, MANIFEST.txt
```

`env.tar` holds the `.env` (with both encryption keys) and `secrets/`. Rebuilding a whole server
from scratch has **not** been rehearsed for this setup, so run section 9.4 first and treat a
real disaster as the second test.

### 9.6 Limits to know about

- The backup token can delete backups. Someone who gets into the server can use it. For stronger
  protection, copy `breno-backups` to a second place from another machine now and then, or use a
  token without delete rights and prune from your own computer.
- The backup runs on the same server it protects. It protects against mistakes and a dead disk,
  not against losing Cloudflare access. Keep the `.env` copy and the age private key somewhere
  independent.
- Up to 24 hours of data can be lost between backups.

---

## 10. Point Vercel at the server

From any machine where the Vercel CLI is signed in, with the project IDs from
[vercel-deploy.md](vercel-deploy.md):

```bash
VERCEL_ORG_ID=... VERCEL_PROJECT_ID_WEB=... VERCEL_PROJECT_ID_LANDING=... \
  infra/deploy/vercel-env.sh https://api.breno.ng
```

This sets `NEXT_PUBLIC_API_URL`, the site and app addresses, and `COOKIE_DOMAIN=.breno.ng` on both
projects and redeploys them. The admin portal is a separate Vercel project that the script does
not touch: set `ADMIN_API_URL=https://api.breno.ng` in its settings and redeploy it.

Create the first administrator for the admin portal on the server:

```bash
./deploy.sh admin-create you@breno.ng "Your Name" operator
```

---

## 11. Check it works

Do these once on the real host. Nothing here has been run against a Contabo server yet.

1. `curl https://api.breno.ng/api/v1/health/ready` shows Postgres, Neo4j and Redis `up`.
2. On `https://app.breno.ng`, register with an email. The verification email should arrive from
   `info@breno.ng`; click the link, sign in.
3. Upload a small file in the app. In the Cloudflare dashboard it should appear in `breno-prod`.
4. Open `https://nango.breno.ng` (login works) and connect one tool from the app's Integrations page.
5. `./deploy.sh backup`, then `./deploy.sh backup-verify` (section 9.4) both succeed.
6. `sudo reboot`, wait two minutes, and check that the health URL answers again. Everything has
   `restart: unless-stopped`, so the stack should come back by itself.

---

## 12. Everyday operation

| Task | Command (in `~/breno/infra/deploy`) |
|---|---|
| Status and what is configured | `./deploy.sh status` |
| Logs | `./deploy.sh logs api` (or `caddy`, `postgres`, `neo4j`, `nango-server`) |
| Update to the latest `main` | `./deploy.sh update` (migrations run before the new API starts) |
| Backup now | `./deploy.sh backup` |
| Prove the newest backup restores | `BACKUP_AGE_IDENTITY_FILE=backups/key.txt ./deploy.sh backup-verify` |
| Database shell | `./deploy.sh psql` |
| New admin-portal user | `./deploy.sh admin-create <email> "<name>" <viewer\|operator>` |
| Stop (data stays) | `./deploy.sh down` |

When the Paystack key arrives, follow section 5 of [deploy-backend.md](deploy-backend.md): put it
in `.env`, add the webhook `https://api.breno.ng/api/v1/billing/webhooks/paystack` for
`charge.success`, then `./deploy.sh up`.

Disk fills up eventually. Check it monthly: `df -h /` and `docker system df`. Clean old images
with `docker image prune -f`. Never run `docker volume prune` or `down -v`: the volumes are your data.

## When something does not work

| Symptom | Likely cause |
|---|---|
| Certificate never arrives | DNS record not spread yet, Cloudflare proxy on (turn it grey), or port 80/443 closed (`sudo ufw status`). |
| `refusing to start with APP_ENV=production` | The message names the rule; usually a placeholder secret or a missing model key. |
| API healthy locally, Vercel app cannot sign in | `NEXT_PUBLIC_API_URL` not updated and redeployed on Vercel, or `FRONTEND_URL` in `.env` differs from the app's real address. |
| Uploads fail | The `breno-prod` token's scope or the bucket name does not match `.env`. |
| Backup says "BACKUP_AGE_RECIPIENT is empty" | Fill the backup lines in `.env` (section 6). |
| Backup says "Neo4j export failed" | The graph container is not healthy yet: `./deploy.sh status`. |
| Out of memory, containers restarting | The plan is too small; move up to 8 GB, or lower `NEO4J_HEAP` and `PG_SHARED_BUFFERS` in `.env`. |
