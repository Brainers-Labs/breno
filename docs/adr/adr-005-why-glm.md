# ADR-005: Selection of GLM API for Artificial Intelligence Pipelines

* **Status**: Accepted
* **Date**: 2026-07-02
* **Deciders**: CEO, Technical Co-Founder, Project Manager, Lead Staff Engineer
* **Context**: Company Brain's intelligence layer depends on an LLM to:
  1. Parse raw text and extract structured JSON objects representing entities (People, Projects, Decisions, Risks, Tech) and relationships (US-02).
  2. Synthesize answers from structured subgraphs and evidence records to generate conversational natural language responses (US-04).
  The AI integration must be cost-effective, fast, and support structured schema output constraints.

* **Decision**: Use the **GLM API** (interacting via standard OpenAI-compatible client libraries).

* **Rationale**:
  1. **OpenAI SDK Compatibility**: The GLM API supports standard OpenAI HTTP structures, request parameters, and response schemas. This allows us to use standard client configurations and ensures we can switch to alternative LLM backends (like DeepSeek, OpenAI, or local models) by editing env keys.
  2. **Structured Output Support**: Extraction pipelines require structured JSON schemas to prevent formatting errors. The GLM API natively supports JSON schemas and tool/function calls, ensuring the model returns valid data.
  3. **Cost-Effective Windows**: Provides high context window capabilities at a low token cost, which is essential for digesting large batches of Slack logs and meeting transcripts.
  4. **No GPU Dependencies**: Relying on a hosted cloud API eliminates the need for expensive local GPU setups, ensuring the application compiles and runs on standard developer laptops and platforms like Railway/Render.

* **Trade-offs & Alternatives**:
  * *Local Llama 3.2*: Running a local LLM via Ollama was considered. However, local inference times vary widely based on developer hardware (CPU vs. Apple Silicon/Nvidia GPU), which introduces environmental inconsistencies and slows development feedback loops during the hackathon.
  * *Anthropic Claude API*: Claude Sonnet offers excellent reasoning and extraction benchmarks but features higher API costs. For the MVP hackathon build, the GLM API represents the optimal balance of speed, cost, and standardized integration.
