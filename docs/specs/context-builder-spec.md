# Context Builder Specification

## Company Brain — Phase 2.9

---

## 1. Context Boundaries & Token Capping
- Capped Context Budget: **3000 tokens** (approximated via character count checks).
- Deduplication: Chunks with identical content hashes or IDs are merged.
- Truncation: Chunks falling outside the remaining token budget limits are excluded.

---

## 2. Source Type Prioritization
When assembling the text context payload, candidates are sorted according to document category authority:
1. **`EVIDENCE`**: Hard transactional facts.
2. **`POLICY`**: Standards, constraints, and bylaws.
3. **`PROCESS`**: Runbooks and workflow guides.
4. **`MEETING`**: Temporal transcript summaries.
5. **`OTHER`**: Default assets.
