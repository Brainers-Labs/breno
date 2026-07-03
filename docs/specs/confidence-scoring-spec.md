# Confidence Scoring Specification

## Company Brain — Phase 2.7

---

## Overview

Company Brain is an evidence-based intelligence platform. A single LLM confidence score is insufficient. We compute a **multi-factor confidence score (0.0 – 1.0)** for every extracted chunk and aggregate it to the document level.

---

## The Formula

The chunk-level confidence score is a weighted sum of four independent signals:

`Overall = 0.40 × ModelScore + 0.25 × CompletenessScore + 0.20 × ValidationScore + 0.15 × EvidenceQuality`

The final score is clamped to a maximum of `1.0` and rounded to 3 decimal places.

---

## The Four Signals

### 1. Model Score (40% Weight)
The average of the raw confidence scores emitted by the model for each entity and relationship in the chunk.
- If the model returns 3 entities at [0.9, 0.8, 1.0], the ModelScore is 0.9.
- If no entities or relationships are found, the ModelScore is 0.0.

### 2. Completeness Score (25% Weight)
Rewards the model for producing a comprehensive extraction.
- **+0.5** if at least one entity is extracted
- **+0.3** if a chunk summary is provided
- **+0.2** if at least one relationship is extracted
- Maximum = 1.0.

### 3. Validation Score (20% Weight)
Penalizes the model for structural or semantic errors that required normalization.
- **1.0** if the output passed the strict `schema.ParseAndValidate` checks perfectly.
- **0.6** if the output parsed but required soft coercion (e.g., mapping an unknown `entity_type` like "SPACESHIP" to "CUSTOM", or an unknown `relation_type` to "RELATED_TO").
- *(Chunks that fail hard validation are skipped and do not contribute to the final aggregated document score).*

### 4. Evidence Quality (15% Weight)
Penalizes hallucination. Every entity and relationship MUST cite a `source_text` verbatim from the chunk.
- Score = `(Entities with source_text) / (Total Entities)`
- If 4 entities are extracted but only 3 have `source_text`, the EvidenceQuality is 0.75.

---

## Aggregation (Document Level)

The final `ConfidenceScore` on the `ai_analysis_results` row is the arithmetic mean of the `Overall` scores across all successfully parsed chunks.

`DocumentConfidence = Σ(Chunk_i Overall) / (Number of successful chunks)`

---

## Storage & Visualization

- **Per-entity & per-relationship**: Stored in Postgres as `confidence_score` (the raw model score).
- **Per-document**: Stored in Postgres `ai_analysis_results` as `confidence_score` (the multi-factor aggregated score).
- **Frontend**: The `AnalysisCard` component displays this aggregated score in a color-coded gauge (Green ≥ 80%, Amber ≥ 60%, Red < 60%).

---

## Future Improvements

1. **Fuzzy String Matching**: In Phase 3, `EvidenceQuality` will verify that `source_text` actually appears in the raw chunk text (Levenshtein distance).
2. **Context Window Degradation**: Apply a small penalty to entities extracted from the very start/end of a chunk where context is thinnest.
