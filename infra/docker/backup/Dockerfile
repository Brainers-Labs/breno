# Backup image for Breno's Postgres: pg_dump/pg_restore, age for encryption,
# rclone for object storage. Used by infra/k8s/cronjob-backup.yaml and
# infra/k8s/cronjob-backup-verify.yaml, so the tool versions are pinned in one
# place. Build from the repo root:
#   docker build -f infra/docker/backup/Dockerfile -t brainersos/backup:latest .
#
# Why these tools and not the obvious ones:
#   * age, not openssl. The archive is encrypted to a *public* key, so the pod
#     that writes backups holds nothing that can decrypt them; a leaked backup
#     credential is then a write-only credential. openssl -pass needs the same
#     secret on both sides.
#   * rclone, not the MinIO client. MinIO archived its OSS server and client in
#     2025 and its download endpoints answer 410 Gone, so any image that bakes
#     in mc is an image that cannot be rebuilt from its own instructions.
#     rclone speaks S3 to R2, AWS and MinIO alike and is still maintained.

FROM rclone/rclone:1.68.2 AS rclone

FROM debian:bookworm-slim AS agetool
ARG AGE_VERSION=1.2.0
RUN apt-get update \
 && apt-get install -y --no-install-recommends curl ca-certificates \
 && rm -rf /var/lib/apt/lists/* \
 && curl -sSL "https://github.com/FiloSottile/age/releases/download/v${AGE_VERSION}/age-v${AGE_VERSION}-linux-amd64.tar.gz" \
    | tar -xz -C /usr/local/bin --strip-components=1 age/age age/age-keygen

FROM pgvector/pgvector:pg17

COPY --from=agetool /usr/local/bin/age /usr/local/bin/age
COPY --from=agetool /usr/local/bin/age-keygen /usr/local/bin/age-keygen
COPY --from=rclone /usr/local/bin/rclone /usr/local/bin/rclone

COPY scripts/backup-postgres.sh scripts/verify-backup.sh /usr/local/bin/
# The checkout is CRLF; a carriage return on the shebang line is an exec
# "no such file or directory" at runtime. Stripping them here keeps the repo's
# line endings out of the build's correctness.
RUN sed -i 's/\r$//' /usr/local/bin/backup-postgres.sh /usr/local/bin/verify-backup.sh \
 && chmod +x /usr/local/bin/backup-postgres.sh /usr/local/bin/verify-backup.sh

# Non-root, matching the securityContext the CronJobs set.
USER 65532
CMD ["/usr/local/bin/backup-postgres.sh"]
