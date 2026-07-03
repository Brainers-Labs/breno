# Relationship Lifecycle & Model Specification

## Company Brain — Phase 2.8

---

## 1. Supported Relationship Types
The projected knowledge model connects canonical nodes using the following relationship types:
- `WORKS_ON`: Connects a `PERSON` to a `PROJECT` or `TECHNOLOGY`.
- `REPORTS_TO`: Connects a `PERSON` to another `PERSON` (management chain).
- `OWNS`: Connects a `PERSON` or `TEAM` to a `PRODUCT` or `POLICY`.
- `CREATED`: Connects a `PERSON` to a `DOCUMENT` or artifact.
- `REFERENCES`: Connects a `DOCUMENT` to another `DOCUMENT` or concept.
- `USES`: Connects a `PERSON`, `PROJECT`, or `PRODUCT` to a `TECHNOLOGY`.
- `SUPPORTS`: Connects a `PROJECT` or `POLICY` to a department objective.
- `BLOCKS`: Connects a `RISK` or `PROJECT` blocking another node.
- `DEPENDS_ON`: Connects a node depending on another node.
- `MEMBER_OF`: Connects a `PERSON` to a `TEAM` or `DEPARTMENT`.
- `PARTICIPATED_IN`: Connects a `PERSON` to a `MEETING` or `EVENT`.
- `RELATED_TO`: General link mapping weaker semantic correlations.

---

## 2. Edge Synchronization & Merge Semantics
To ensure graph integrity and eliminate duplicate connections:
1. Relationships are merged canonicalized by:
   `fromCanonicalID` + `toCanonicalID` + `RelationType`
2. We assign a stable, deterministic UUID for the relationship edge:
   `MD5(doc_id + ":" + relation_type + ":" + fromCanonicalID + ":" + toCanonicalID)`
3. A `MERGE` query upserts the edge.
4. **Idempotence list operations** merge the supporting document list and Postgres raw extraction IDs:
   ```cypher
   ON MATCH SET
     r.supporting_evidence = case when not $raw_rel_id in r.supporting_evidence then r.supporting_evidence + $raw_rel_id else r.supporting_evidence end,
     r.doc_ids = case when not $doc_id in r.doc_ids then r.doc_ids + $doc_id else r.doc_ids end,
     r.doc_count = size(r.doc_ids),
     r.confidence = (r.confidence + $confidence) / 2.0
   ```
5. **Relationship Confidence Calculation**: As specified by the CTO, relationship confidence is not independent. It is computed as the moving average (`avg`) of all supporting evidence confidence scores.
