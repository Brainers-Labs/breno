# Ranking Algorithm Specification

## Company Brain — Phase 2.9

---

## 1. Multi-Factor Scoring Formula
The final score of a retrieval candidate represents an explainable combination of multiple relevance weights:

\[
\text{FinalScore} = (S \times 0.40) + (K \times 0.20) + (G \times 0.15) + (C \times 0.15) + (F \times 0.10)
\]

Where:
- **\(S\) (Semantic Similarity)**: Cosine similarity score calculated on embeddings.
- **\(K\) (Keyword Match)**: Baseline score resolved by Postgres FTS.
- **\(G\) (Graph Importance)**: Connected weight and node degree retrieved from Neo4j.
- **\(C\) (Extraction Confidence)**: Factual extraction confidence scored by the AI ingestion pipeline.
- **\(F\) (Freshness Score)**: Time-decay value calculated based on document age.

---

## 2. Time-Decay Freshness Formula
The freshness score decays using a standard half-life formula mapping document age in days:

\[
F = \frac{1.0}{1.0 + \left( \frac{\text{Age in Days}}{90.0} \right)}
\]

- Capped between `1.0` (newly uploaded documents) and `0.1` (older reference assets).
- Prevents outdated policy documents from out-ranking active evidence stubs.
