# Prompt Engineering Guide

## Company Brain — Phase 2.7

---

## Prompt Architecture

Every prompt in Company Brain is assembled programmatically from versioned components.
No prompt string is hardcoded in business logic. All prompts live in:

```
internal/ai/prompts/prompts.go
```

---

## Prompt Components

| Component | Purpose | Location |
|---|---|---|
| `systemPrompt` | Defines the model's role as an extraction engine | package-level `const` |
| `fewShotExamples` | 1 concrete input/output pair demonstrating the schema | package-level `const` |
| `taskPrompt` | Per-chunk template injecting chunk ID, doc title, and text | `fmt.Sprintf` template |
| `Version` | Semver string persisted with every analysis result | exported `const` |

---

## Prompt Versioning

- The `Version` constant (e.g. `"v1.0"`) is stored in every `ai_analysis_results` row.
- This enables **reproducibility**: any past analysis can be re-run with the exact same prompt version.
- When changing any prompt component, increment the version before deploying.

### Version Lifecycle

```
v1.0 (current) → development & hackathon
v1.1 → refine entity types; add CUSTOM handling
v2.0 → introduce chain-of-thought reasoning layer
```

---

## Prompt Design Principles

1. **JSON-only output** — `response_format: json_object` is passed to the provider when supported
2. **No hallucination** — explicit instruction: "extract only facts explicitly stated in the text"
3. **Mandatory source_text** — every entity and relationship must include a verbatim quote
4. **Temperature = 0.1** — low temperature for deterministic, consistent extraction
5. **Few-shot examples** — one high-quality concrete example per call to anchor the format

---

## Prompt Testing Strategy

Before deploying a new prompt version:

1. Run against the `testdata/` corpus of known documents
2. Measure entity count, relationship count, and confidence delta vs. previous version
3. Verify schema compliance rate (target: > 99%)
4. Check hallucination rate (no entity with empty `source_text`)

---

## Prompt Rollback

Since every analysis result stores its `prompt_version`:
- Identify affected documents by querying `WHERE prompt_version = 'v1.0'`
- Reset their jobs to `queued`
- The worker reprocesses them with the new version
- Compare `confidence_score` before/after

---

## Prompt Storage

For MVP: prompts are versioned Go constants.
For production: migrate prompts to a database-backed `prompt_templates` table with:
- `version VARCHAR(50) PRIMARY KEY`
- `system_prompt TEXT`
- `task_prompt TEXT`
- `few_shot_examples TEXT`
- `temperature FLOAT`
- `created_at TIMESTAMPTZ`
- `created_by VARCHAR(255)`
