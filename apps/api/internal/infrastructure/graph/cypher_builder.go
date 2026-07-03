package graph

import "fmt"

type CypherBuilder struct{}

func NewCypherBuilder() *CypherBuilder {
	return &CypherBuilder{}
}

func (b *CypherBuilder) MergeDocumentNode() string {
	return `
		MERGE (d:Document {id: $id})
		ON CREATE SET d.title = $title, d.org_id = $org_id, d.status = $status, d.created_at = datetime($created_at)
		ON MATCH SET d.status = $status
	`
}

func (b *CypherBuilder) MergeEntityNode() string {
	return `
		MERGE (e:Entity {org_id: $org_id, type: $type, canonical_name: $canonical_name})
		ON CREATE SET
			e.id = $id,
			e.name = $name,
			e.description = $description,
			e.confidence = $confidence,
			e.doc_count = 1,
			e.evidence_count = 1,
			e.status = $status,
			e.created_at = datetime(),
			e.updated_at = datetime(),
			e.processing_version = $processing_version
		ON MATCH SET
			e.description = case when e.description = "" then $description else e.description end,
			e.status = $status,
			e.updated_at = datetime()
	`
}

func (b *CypherBuilder) MergeEvidenceRelationship() string {
	return `
		MATCH (e:Entity {org_id: $org_id, type: $type, canonical_name: $canonical_name})
		MATCH (d:Document {id: $doc_id})
		MERGE (e)-[r:SUPPORTED_BY {id: $evidence_id}]->(d)
		ON CREATE SET
			r.confidence = $confidence,
			r.source_text = $source_text,
			r.chunk_id = $chunk_id,
			r.extraction_run = $run_id,
			r.prompt_version = $prompt_version,
			r.model_version = $model_version,
			r.created_at = datetime()
	`
}

func (b *CypherBuilder) RecalculateEntityMetrics() string {
	return `
		MATCH (e:Entity {id: $id})
		OPTIONAL MATCH (e)-[r:SUPPORTED_BY]->(d:Document)
		WITH e, count(distinct d) as doc_count, count(r) as evidence_count, avg(r.confidence) as avg_conf
		SET e.doc_count = doc_count, e.evidence_count = evidence_count, e.confidence = avg_conf, e.updated_at = datetime()
	`
}

func (b *CypherBuilder) MergeRelationship(relType string) string {
	return fmt.Sprintf(`
		MATCH (from:Entity {id: $from_id})
		MATCH (to:Entity {id: $to_id})
		MERGE (from)-[r:%s]->(to)
		ON CREATE SET
			r.id = $id,
			r.supporting_evidence = [$raw_rel_id],
			r.confidence = $confidence,
			r.doc_ids = [$doc_id],
			r.doc_count = 1,
			r.status = $status,
			r.created_at = datetime(),
			r.updated_at = datetime()
		ON MATCH SET
			r.supporting_evidence = case when not $raw_rel_id in r.supporting_evidence then r.supporting_evidence + $raw_rel_id else r.supporting_evidence end,
			r.doc_ids = case when not $doc_id in r.doc_ids then r.doc_ids + $doc_id else r.doc_ids end,
			r.doc_count = size(r.doc_ids),
			r.confidence = (r.confidence + $confidence) / 2.0,
			r.status = $status,
			r.updated_at = datetime()
	`, relType)
}
