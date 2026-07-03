# Entity Lifecycle & Model Specification

## Company Brain — Phase 2.8

---

## 1. Allowed Entity Types
The graph model supports the following canonical entity classifications:
- `PERSON`: Specific members of the organization (e.g. "Jane Smith").
- `ORGANIZATION`: External entities, companies, or partners (e.g. "TechCorp").
- `PROJECT`: Tracked project initiatives (e.g. "Platform Rebuild").
- `TECHNOLOGY`: Tools, programming languages, and packages (e.g. "Next.js").
- `POLICY`: Organizational standards and rule sets.
- `DEPARTMENT`: Official business groups (e.g. "Finance").
- `PRODUCT`: Software or hardware built by the company.
- `DOCUMENT`: Reference node linking back to the ingestion files.
- `TEAM`: Sub-departments or project teams (e.g. "Platform Infrastructure").
- `SKILL`: Demonstrated capabilities or domain expertise.

*Unknown/custom types extracted by the model default to `CUSTOM` classification.*

---

## 2. Entity Lifecycle States

```
[QUEUED Extractions] 
       │
       ▼
(PENDING_REVIEW) ───[Approved]───► (ACTIVE) ───[Reprocessed]───► (SUPERSEDED)
       │                                                               ▲
       └───[Rejected/Archived]─────────────────────────────────────────┘
```

- **ACTIVE**: The entity node is currently verified and visible to search & visualization clients.
- **SUPERSEDED**: A new extraction or update has replaced this version of the entity. Kept in the graph database history for audits.
- **PENDING_REVIEW**: Extracted entities with confidence scores below the 60% threshold are marked for human curator approval.
- **DEPRECATED**: Marked as deleted or incorrect. Excluded from standard explorer responses.

---

## 3. Canonicalization & Merge Strategy
To prevent entity fragmentation:
1. Names are processed through the `CanonicalizationService`:
   `strings.ToUpper(strings.TrimSpace(name))`
2. A version 3 MD5 deterministic UUID is generated:
   `MD5(org_id + ":" + entity_type + ":" + canonical_name)`
3. A `MERGE` query joins the extraction instance to this stable node.
4. Descriptions are set from the first successfully processed document, or appended if empty.
