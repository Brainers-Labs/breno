# Company Brain — Explanations (Understanding-Oriented)
## Platform Architectural Deep-Dives

This guide explains the mathematical models and core designs powering Company Brain's intelligence algorithms.

---

## 1. Context Builder & Ingestion Capping

To prevent LLM context-window exhaustion and decrease token costs, Company Brain implements a strict retrieval context budget.

```mermaid
graph TD
    Query[User Query / Prompt] --> HybridRetriever[Hybrid Search Retriever]
    HybridRetriever --> Top10[Limit Candidates to Top 10]
    Top10 --> Deduplicator[Deduplicate on ChunkID]
    Deduplicator --> AuthoritySorter[Sort by Authority Category]
    AuthoritySorter --> BudgetCheck[Fit to 3,000 Token Cap]
    BudgetCheck --> LLM[Pass Pruned Context to LLM]
```

### Context Selection Budget
1. **Deduplication**: Filters duplicate chunks based on content hashes or IDs.
2. **Authority Sorting**: If context candidates exceed the budget, the builder sorts them based on metadata category weight:
   * **`EVIDENCE`** (Weight: 1.0) — Direct audit trails and fact logs.
   * **`POLICY`** (Weight: 0.9) — Governance guidelines and bylaws.
   * **Process** (Weight: 0.8) — Technical documentation and wiki runbooks.
   * **Meeting** (Weight: 0.5) — Transcription summaries.
3. **Capping**: Trim results at exactly **3,000 tokens** (approximated via character check parameters).

---

## 2. Adaptive Memory Decay Mathematics

Memory records stored in Company Brain do not stay active forever. To model real learning, they decay dynamically based on usage frequency and validation status.

### Mathematical Formulation
The active confidence score $C_t$ of a memory record at time $t$ (in hours) is modeled using exponential decay:

$$C_t = C_0 \cdot e^{-\lambda t}$$

Where:
* $C_0$ is the initial confidence score (between `0.0` and `1.0`).
* $t$ is the time elapsed since the last reinforcement signal (in hours).
* $\lambda$ is the decay constant, determined by the record's context:
  * **Standard Memory**: $\lambda = 0.02$ (Slow decay half-life).
  * **Contested Memory**: $\lambda = 0.06$ (3x faster decay for facts with conflicting reports).

### Reinforcement Signals
Whenever a user recalls a memory or clicks "confirm" in the workspace UI, a reinforcement signal resets the elapsed time $t$ to `0`, restoring $C_t$ back to its maximum confidence weight $C_0$.

---

## 3. Hybrid Search Retrieval Pipeline

Company Brain runs a unified, four-pipeline hybrid search retrieval sequence:

1. **Keyword Retriever (Postgres)**: Executes standard full-text searches using pattern matching on evidence content columns.
2. **Semantic Retriever (pgvector)**: Converts queries into embedding vectors and performs cosine similarity calculations.
3. **Graph Retriever (Neo4j)**: Evaluates relationship paths in the knowledge graph to fetch associated entities (e.g. mapping who reported an incident or which repo the service is tied to).
4. **Metadata Retriever**: Applies hard filters based on organizational department, project tags, or file formats.
