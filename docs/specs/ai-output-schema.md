# AI Output JSON Schema

## Company Brain — Phase 2.7

---

## Schema Definition

The LLM must return **exactly** this structure per chunk. No markdown, no prose, no code blocks.

```json
{
  "entities": [
    {
      "temp_id": "e1",
      "entity_type": "PERSON",
      "name": "Jane Smith",
      "description": "Leads the Data Platform team",
      "confidence": 0.95,
      "source_text": "Jane Smith leads the Data Platform team"
    }
  ],
  "relationships": [
    {
      "from_temp_id": "e1",
      "to_temp_id": "e2",
      "relation_type": "LEADS",
      "confidence": 0.93,
      "source_text": "Jane Smith leads the Data Platform team"
    }
  ],
  "summary": "Jane Smith leads the Data Platform team reporting to CTO Michael Torres.",
  "metadata": {
    "chunk_id": "chunk_0",
    "extraction_notes": "All entities have direct textual support."
  }
}
```

---

## Field Constraints

### Entity

| Field | Type | Required | Constraints |
|---|---|---|---|
| `temp_id` | string | ✅ | Unique within the response; used for relationship resolution |
| `entity_type` | string | ✅ | Must be one of the allowed types (see below); unknown types → CUSTOM |
| `name` | string | ✅ | Non-empty |
| `description` | string | ❌ | May be empty |
| `confidence` | float | ✅ | 0.0 – 1.0 |
| `source_text` | string | ✅ | Must be a verbatim quote from the chunk text |

### Relationship

| Field | Type | Required | Constraints |
|---|---|---|---|
| `from_temp_id` | string | ✅ | Must reference a declared entity `temp_id` |
| `to_temp_id` | string | ✅ | Must reference a declared entity `temp_id`; cannot equal `from_temp_id` |
| `relation_type` | string | ✅ | Must be one of the allowed types; unknown types → RELATED_TO |
| `confidence` | float | ✅ | 0.0 – 1.0 |
| `source_text` | string | ✅ | Must be a verbatim quote |

---

## Allowed Entity Types

```
PERSON, ORGANIZATION, PROJECT, DEPARTMENT, POLICY, PRODUCT,
TECHNOLOGY, LOCATION, DOCUMENT, TEAM, MEETING, DATE, SKILL,
EVENT, CUSTOM
```

Unknown types are silently normalized to `CUSTOM` (non-fatal).

---

## Allowed Relationship Types

```
WORKS_ON, REPORTS_TO, OWNS, USES, DEPENDS_ON, RELATED_TO, CREATED,
REFERENCES, MENTIONS, APPROVED, SUPPORTS, BLOCKS, MEMBER_OF,
LEADS, ATTENDED, IMPLEMENTED_BY
```

Unknown types are normalized to `RELATED_TO` (non-fatal).

---

## Validation Rules

The validator (`schema.ParseAndValidate`) enforces:

1. Valid JSON parse
2. All required entity fields present and non-empty
3. All entity confidence values within [0.0, 1.0]
4. All entity `source_text` fields non-empty
5. All relationship `from_temp_id` and `to_temp_id` reference declared entity IDs
6. No self-loop relationships (`from_temp_id` ≠ `to_temp_id`)
7. All relationship confidence values within [0.0, 1.0]
8. All relationship `source_text` fields non-empty

**Hard failures** (abort chunk): JSON parse failure, out-of-range confidence, missing source_text.
**Soft normalizations** (continue): Unknown entity_type → CUSTOM, unknown relation_type → RELATED_TO.

---

## Code Fence Handling

If the model wraps its response in ` ```json ... ``` ` despite instructions, the validator
strips the fences before parsing. This is a defensive measure — it does not relax the expectation
that the model should return raw JSON.
