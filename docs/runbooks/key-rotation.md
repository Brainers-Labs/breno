# Rotating the credential encryption key

Everything Breno stores on behalf of a workspace — LLM provider keys, per-workspace
AI account keys, business-brain keys, connector OAuth tokens and API keys, and
everyone's two-factor secrets — is encrypted at rest with AES-256-GCM under
`CREDENTIAL_ENCRYPTION_KEY`. It is the one secret whose loss is not recoverable
from a backup: the database can be restored perfectly and still be a pile of
unreadable bytes.

This is how to change it, and how to change it back.

## TL;DR

```sh
# 1. Hold both keys. New writes use version 2; everything already stored still
#    opens, because key 1 is still here.
CREDENTIAL_ENCRYPTION_KEYS="2:<new key>,1:<old key>"

# 2. See what a rotation would do, and whether anything is already unreadable.
kubectl -n brainers-prod apply -f infra/k8s/job-reseal.yaml   # with args: ["-dry-run"]

# 3. Re-seal.
kubectl -n brainers-prod delete job brainers-reseal --ignore-not-found
kubectl -n brainers-prod apply -f infra/k8s/job-reseal.yaml
kubectl -n brainers-prod wait --for=condition=complete job/brainers-reseal --timeout=30m

# 4. Only once step 3 exits 0: drop the old key.
CREDENTIAL_ENCRYPTION_KEYS="2:<new key>"
```

## Why it is not "change the value and restart"

A stored credential is `nonce || ciphertext` sealed with a key derived from the
configured string. Nothing in the row says which key sealed it, so a cipher that
knows one key can only try that one: change the value and every stored credential
in the database fails to decrypt at once. Every connected integration stops
syncing, and every workspace has to re-enter its provider keys — the API keys
they may no longer have.

So the key ring exists (`apps/api/internal/security/crypto.go`). It holds the key
new writes use and the older keys needed to read what they wrote, and it marks
every value it seals with the version that sealed it:

```
v1 (legacy)  nonce || sealed                          no marker
v2           "kb2:" || version || nonce || sealed      what is written now
```

A value with no marker is version 1, which is exactly what the pre-rotation
single key wrote — so a deployment that never rotates needs no migration, and one
that does needs no flag day.

## The two variables

| Variable | Meaning |
| --- | --- |
| `CREDENTIAL_ENCRYPTION_KEY` | One key, version 1. What every deployment had before rotation existed. Still works, unchanged, forever. |
| `CREDENTIAL_ENCRYPTION_KEYS` | `version:key,version:key`, **newest first**. The first entry seals new writes; the rest only open what they sealed. Takes precedence over the single key when both are set. |

Versions are 1..255, must be unique, and must never be re-used for a different
key. The order in the list is not cosmetic: the first entry is the write key.

## The re-seal job

`apps/api/cmd/reseal` (image `brainersos/api`, binary `company-brain-reseal`;
manifest `infra/k8s/job-reseal.yaml`) walks every encrypted column in every
workspace and re-seals each value under the current key.

- **It is idempotent.** A value already on the current key is not rewritten, so
  running it twice, or three times, costs time and nothing else.
- **It is safe to interrupt.** Each row is updated on its own; the state is
  always "some rows are on the old key, some on the new", which is exactly the
  state the ring is designed to read.
- **It fails loudly rather than partially.** A value no configured key opens is
  reported with its row id — never its contents — and the job exits non-zero.
  That non-zero is the instruction *do not drop the old key yet*.
- **It also encrypts what was never encrypted.** A `connector_credentials` row
  written before that column was encrypted holds raw JSON; the walk seals it.
  Values there carry an `enc:v1:` marker so plaintext and ciphertext stay
  distinguishable, and the job reports how many it fixed under `sealed=`.

Run it as the API's own role. It needs `SELECT` and `UPDATE` on the credential
tables, and it walks per workspace precisely because row-level security applies
to it — a `BYPASSRLS` role would work and would be worse, since the walk would
stop respecting the boundaries it is crossing.

### Reading the output

One line per `table.column`:

```
credentialrotation ... "provider_settings.api_key_encrypted: scanned=12 resealed=12 sealed=0 failed=0"
```

- `scanned` — values seen
- `resealed` — values moved onto the current key (0 on a second run: that is
  what a finished rotation looks like)
- `sealed` — plaintext that this pass encrypted
- `failed` — values no configured key opens. Non-zero means the walk is
  incomplete; fix it before removing any key.

`failed` is not always an emergency. A row sealed by a key some earlier
deployment held and discarded is unreadable to everyone, and the job is how you
find out. What you do about it depends on the row: a connector credential is one
integration to re-authorize, an `ai_accounts` key is one key to re-enter, and a
`users.mfa_secret_enc` is one person re-enrolling their second factor. What you
must not do is drop the old key while a value it would open is still reported —
if that key is recoverable at all, it is the only way back to those rows.

## Adding a new encrypted column

The registry in `apps/api/internal/credentialrotation/reseal.go` is the list of
encrypted columns, and `TestEveryByteaColumnIsRegistered` enumerates the catalog
and fails if a `bytea` column exists that is not on it. Add the column, add the
row, done — the alternative is a column that works fine until the day a key is
removed, and then does not, silently.

## Related

- `docs/runbooks/restore.md` — disaster recovery. Backups contain the
  *ciphertext*: restoring without the encryption key restores unreadable rows,
  so the key belongs in the same escrow as the database.
- `infra/k8s/secret.example.yaml` — where the keys live in Kubernetes.
- `apps/api/internal/config/production_safety.go` — the startup checks: a
  production deployment refuses to boot with an empty key, a placeholder from
  the example secret, or a key that is still `REPLACE_ME`.
