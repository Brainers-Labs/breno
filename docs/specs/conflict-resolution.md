# Conflict Resolution & Deduplication Specification

## Deduplication Strategy
Content from multiple sources (Slack, Drive, Notion) may surface identical payloads. The platform prevents duplicates using a compound fingerprint:

```
SHA256(content_bytes) + provider_name + external_id
```

The existing `DuplicateDetectionService` compares the SHA256 hash. If a match is found, the ingest returns the existing document record without re-processing — ensuring idempotency.

## Deleted Objects
Providers that support `SupportsDeleteEvents` will surface deleted item IDs in their sync delta. The framework will:
1. Look up the corresponding document by `external_id` + `provider_name`.
2. Soft-delete the document row (set `deleted_at`).
3. Emit a graph node update to mark the entity as archived.

## Renamed / Moved Objects
Renaming an object causes the existing document to have its `title` and `storage_path` updated on the next incremental sync. No new document record is created.

## Restored Objects
If a soft-deleted document's external object is restored (e.g., Drive trash restore), the next delta sync will re-ingest it. The `deleted_at` field will be cleared.

## Permission Changes
Connector syncs are scoped to the OAuth token's access level. If a resource becomes inaccessible (403), the sync engine logs a warning and skips the item — it does not delete the local copy.
