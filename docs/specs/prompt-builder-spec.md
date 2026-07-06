# Prompt Builder Specification

## Company Brain — Phase 2.9

---

## 1. Modular Prompt Assembly
To support dynamic overrides, prompt fragments are isolated inside distinct text templates and loaded dynamically:
- **`system_prompt.txt`**: Instructs the LLM to behave strictly as an objective organizational scanner.
- **`citation_prompt.txt`**: Declares grammar constraints for generating bracketed `[Chunk ID: <uuid>]` evidence links.
- **`answer_prompt.txt`**: Formats input questions, maps the context variables, and requires "Insufficient information" fallbacks.
- **`followup_prompt.txt`**: Constrains suggestion generation based on query neighborhood details.

---

## 2. Dynamic Assembly Flow
The application logic performs string formatting by loading templates:

```
system_prompt.txt + citation_prompt.txt ──► System Input
answer_prompt.txt (mapped with context & query) ──► User Input
```

This prevents prompt fragmentation and allows future configuration-based versioning.
