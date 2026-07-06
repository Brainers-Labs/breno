# RAG Architecture Specification

## Company Brain — Phase 2.9

---

## 1. Grounded RAG Philosophy
Company Brain does not operate as a standard chatbot. It functions under the strict constraint:
**Evidence → Retrieval → Reasoning → Answer**

If no relevant source context can be loaded from datastores:
- The system immediately stops.
- It returns an "Insufficient information" placeholder rather than generating assumptions.
- Overall confidence score is set to `0.0`.

---

## 2. Component Decoupling
Every block of the RAG pipeline is represented by a strongly typed Go interface:
- **Query Analyzer**: Extracts NER entities and filters before invoking LLM parsers.
- **Similarity Provider**: Executes the mathematical vector calculations (MVP: Postgres pl/pgsql cosine similarity; Future: pgvector, Milvus, Qdrant).
- **Retrievers**: Keyword, Semantic, Graph, and Metadata retrievers run independently and return standardized `RetrievalCandidate` structs.
- **Ranking Service**: Re-scores candidates using multiple explainable variables.
- **Context Builder**: Sorts candidates by document priority and tracks token budgets.
- **Prompt Builder**: Assembles localized prompts dynamically using separate template files.
- **Answer Generation Service**: Directs LLM completion and validates citations.
