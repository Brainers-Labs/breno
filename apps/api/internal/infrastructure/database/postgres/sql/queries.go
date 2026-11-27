package sql

// #nosec G101 -- SQL statements, not credentials
const (
	// Organizations queries
	OrgInsert = `
		INSERT INTO organizations (id, name, created_at, updated_at)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at, updated_at;
	`
	OrgGetByID = `
		SELECT id, name, created_at, updated_at, deleted_at
		FROM organizations
		WHERE id = $1 AND deleted_at IS NULL;
	`
	OrgUpdate = `
		UPDATE organizations
		SET name = $1, updated_at = $2
		WHERE id = $3 AND deleted_at IS NULL;
	`
	OrgDelete = `
		UPDATE organizations
		SET deleted_at = $1
		WHERE id = $2 AND deleted_at IS NULL;
	`

	// Documents queries. created_by resolves through users: an unknown
	// creator (a token whose user is gone) records no owner instead of
	// failing the capture.
	DocInsert = `
		INSERT INTO documents (id, org_id, source_id, title, content_hash, storage_path, status, created_at, updated_at, source_url, capture_metadata, thumbnail_url, tags, sensitivity,
		                       created_by, visibility, original_filename, mime_type, size_bytes, source_type,
		                       connection_id, source_provider, source_object_type, external_id, source_author, source_created_at, source_updated_at,
		                       source_synced_at, sync_state)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, COALESCE($14,'internal'),
		        (SELECT u.id FROM users u WHERE u.id = $15::uuid), COALESCE(NULLIF($16,''),'workspace'), $17, $18, $19, $20,
		        $21::uuid, $22, $23, $24, $25, $26, $27,
		        CASE WHEN $21::uuid IS NULL THEN NULL ELSE now() END,
		        CASE WHEN $21::uuid IS NULL THEN NULL ELSE 'synced' END)
		RETURNING id, created_at, updated_at;
	`
	DocGetByID = `
		SELECT id, org_id, source_id, title, content_hash, storage_path, status, created_at, updated_at, deleted_at, source_url, capture_metadata, thumbnail_url, tags, COALESCE(sensitivity,'internal'), created_by::text, visibility, original_filename, mime_type, size_bytes, source_type, space_id::text
		FROM documents
		WHERE id = $1 AND deleted_at IS NULL;
	`
	DocGetByIDForOrg = `
		SELECT id, org_id, source_id, title, content_hash, storage_path, status, created_at, updated_at, deleted_at, source_url, capture_metadata, thumbnail_url, tags, COALESCE(sensitivity,'internal'), created_by::text, visibility, original_filename, mime_type, size_bytes, source_type, space_id::text
		FROM documents
		WHERE id = $1 AND org_id = $2 AND deleted_at IS NULL;
	`
	// DocGetByHashForOrg is the dedupe lookup. It MUST stay org-scoped: RLS is
	// not enforced by default, and an unscoped hash match handed one tenant
	// another tenant's document id (and dropped the upload). A healthy copy
	// wins over a failed one so a retried upload resolves to the good doc.
	DocGetByHashForOrg = `
		SELECT id, org_id, source_id, title, content_hash, storage_path, status, created_at, updated_at, deleted_at, source_url, capture_metadata, thumbnail_url, tags, COALESCE(sensitivity,'internal'), created_by::text, visibility, original_filename, mime_type, size_bytes, source_type, space_id::text
		FROM documents
		WHERE content_hash = $1 AND org_id = $2 AND deleted_at IS NULL
		ORDER BY (status = 'failed'), created_at DESC
		LIMIT 1;
	`
	// DocDedupeCandidatesByHash lists orgID's live documents with this hash in
	// dedupe preference order (healthy before failed, newest first). The
	// service picks the first one the caller may read (access.Checker), so a
	// copy the caller cannot open is never handed back as "the duplicate".
	DocDedupeCandidatesByHash = `
		SELECT id, org_id, source_id, title, content_hash, storage_path, status, created_at, updated_at, deleted_at, source_url, capture_metadata, thumbnail_url, tags, COALESCE(sensitivity,'internal'), created_by::text, visibility, original_filename, mime_type, size_bytes, source_type, space_id::text
		FROM documents
		WHERE content_hash = $1 AND org_id = $2 AND deleted_at IS NULL
		ORDER BY (status = 'failed'), created_at DESC
		LIMIT 100;
	`
	// DocDedupeCandidatesByURL lists orgID's live captures of a URL, oldest
	// (the original capture) first; see DocDedupeCandidatesByHash.
	DocDedupeCandidatesByURL = `
		SELECT id, org_id, source_id, title, content_hash, storage_path, status, created_at, updated_at, deleted_at, source_url, capture_metadata, thumbnail_url, tags, COALESCE(sensitivity,'internal'), created_by::text, visibility, original_filename, mime_type, size_bytes, source_type, space_id::text
		FROM documents
		WHERE source_url = $1 AND org_id = $2 AND deleted_at IS NULL
		ORDER BY created_at ASC
		LIMIT 100;
	`
	DocGetByShareToken = `
		SELECT d.id, d.org_id, d.source_id, d.title, d.content_hash, d.storage_path, d.status, d.created_at, d.updated_at, d.deleted_at, d.source_url, d.capture_metadata, d.thumbnail_url, d.tags, COALESCE(d.sensitivity,'internal'), d.created_by::text, d.visibility, d.original_filename, d.mime_type, d.size_bytes, d.source_type, d.space_id::text
		FROM document_shares s JOIN documents d ON d.id = s.doc_id
		WHERE s.token = $1 AND d.deleted_at IS NULL;
	`
	DocShareExisting = `SELECT token FROM document_shares WHERE doc_id = $1 ORDER BY created_at LIMIT 1;`
	DocShareInsert   = `INSERT INTO document_shares (token, doc_id) VALUES ($1, $2);`

	// Manual document-to-document links (PE audit item 1a). doc_id_a/doc_id_b
	// are always canonically ordered by the caller before these run, so a
	// link is exactly one row regardless of which document it was created
	// from.
	DocLinkInsert = `
		INSERT INTO document_links (id, org_id, doc_id_a, doc_id_b, created_by)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (org_id, doc_id_a, doc_id_b) DO NOTHING;
	`
	DocLinkDelete = `
		DELETE FROM document_links WHERE org_id = $1 AND doc_id_a = $2 AND doc_id_b = $3;
	`
	// DocLinkedIDs returns the id of whichever side of the pair isn't docID —
	// CASE picks the other column regardless of which side docID landed on
	// when the pair was canonically ordered.
	DocLinkedIDs = `
		SELECT CASE WHEN doc_id_a = $1 THEN doc_id_b ELSE doc_id_a END AS other_id
		FROM document_links
		WHERE org_id = $2 AND (doc_id_a = $1 OR doc_id_b = $1);
	`
	DocGetBySourceURL = `
		SELECT id, org_id, source_id, title, content_hash, storage_path, status, created_at, updated_at, deleted_at, source_url, capture_metadata, thumbnail_url, tags, COALESCE(sensitivity,'internal'), created_by::text, visibility, original_filename, mime_type, size_bytes, source_type, space_id::text
		FROM documents
		WHERE source_url = $1 AND org_id = $2 AND deleted_at IS NULL
		LIMIT 1;
	`
	DocListByOrg = `
		SELECT id, org_id, source_id, title, content_hash, storage_path, status, created_at, updated_at, deleted_at, source_url, capture_metadata, thumbnail_url, tags, COALESCE(sensitivity,'internal'), created_by::text, visibility, original_filename, mime_type, size_bytes, source_type, space_id::text
		FROM documents
		WHERE org_id = $1 AND deleted_at IS NULL
		ORDER BY created_at DESC;
	`
	DocListByOrgPage = `
		SELECT id, org_id, source_id, title, content_hash, storage_path, status, created_at, updated_at, deleted_at, source_url, capture_metadata, thumbnail_url, tags, COALESCE(sensitivity,'internal'), created_by::text, visibility, original_filename, mime_type, size_bytes, source_type, space_id::text
		FROM documents
		WHERE org_id = $1 AND deleted_at IS NULL
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3;
	`
	DocUpdate = `
		UPDATE documents
		SET title = $1, storage_path = $2, status = $3, updated_at = $4, source_url = $5, capture_metadata = $6, thumbnail_url = $7
		WHERE id = $8 AND deleted_at IS NULL;
	`
	DocUpdateTags = `
		UPDATE documents
		SET tags = $1, updated_at = $2
		WHERE id = $3 AND org_id = $4 AND deleted_at IS NULL;
	`
	DocDelete = `
		UPDATE documents
		SET deleted_at = $1
		WHERE id = $2 AND deleted_at IS NULL;
	`

	// Evidence queries
	EvidenceInsert = `
		INSERT INTO evidence (id, doc_id, extracted_text, confidence_score, metadata, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, created_at, updated_at;
	`
	EvidenceGetByID = `
		SELECT id, doc_id, extracted_text, confidence_score, metadata, created_at, updated_at, deleted_at
		FROM evidence
		WHERE id = $1 AND deleted_at IS NULL;
	`
	EvidenceListByDoc = `
		SELECT id, doc_id, extracted_text, confidence_score, metadata, created_at, updated_at, deleted_at
		FROM evidence
		WHERE doc_id = $1 AND deleted_at IS NULL
		ORDER BY created_at DESC, id DESC;
	`
	EvidenceDelete = `
		UPDATE evidence
		SET deleted_at = $1
		WHERE id = $2 AND deleted_at IS NULL;
	`
	// EvidenceGetContentByDoc / EvidenceUpdateContent target the NEWEST
	// evidence row for a document — the same row the processing pipeline
	// reads and indexes (EvidenceListByDoc, newest first), so a note edit is
	// exactly what gets re-chunked. (They used to target the oldest row, and
	// a document with two evidence rows was edited in one and indexed from
	// the other.) id breaks created_at ties the same way in all three.
	EvidenceGetContentByDoc = `
		SELECT extracted_text, content_json
		FROM evidence
		WHERE doc_id = $1 AND deleted_at IS NULL
		ORDER BY created_at DESC, id DESC
		LIMIT 1;
	`
	EvidenceUpdateContent = `
		UPDATE evidence
		SET extracted_text = $2, content_json = $3::jsonb, updated_at = now()
		WHERE id = (
			SELECT id FROM evidence
			WHERE doc_id = $1 AND deleted_at IS NULL
			ORDER BY created_at DESC, id DESC
			LIMIT 1
		)
		RETURNING id;
	`
	EvidenceWordCountsForDocs = `
		SELECT DISTINCT ON (doc_id) doc_id, COALESCE((metadata->>'words')::int, 0)
		FROM evidence
		WHERE doc_id = ANY($1) AND deleted_at IS NULL
		ORDER BY doc_id, created_at DESC, id DESC;
	`

	// System Configuration queries
	ConfigSet = `
		INSERT INTO system_configuration (key, value, description, created_at, updated_at)
		VALUES ($1, $2, $3, NOW(), $4)
		ON CONFLICT (key) DO UPDATE
		SET value = EXCLUDED.value, updated_at = EXCLUDED.updated_at;
	`
	ConfigGet = `
		SELECT key, value, description, created_at, updated_at
		FROM system_configuration
		WHERE key = $1;
	`
)
