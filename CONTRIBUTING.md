# Contributing to Company Brain

We are thrilled that you are contributing to Company Brain! To maintain coding velocity and quality gates during our 7-Day Hackathon build cycle, please adhere strictly to these guidelines.

---

## 1. Branching & Commit Guidelines

### Git Branch Naming
All branches must branch off `main` and be named after task categories:
*   `feat/feature-name` (new features)
*   `fix/bug-name` (bug fixes)
*   `chore/task-name` (ci, setup, refactoring)

### Conventional Commits
Commit messages must align with the standard conventions:
*   `feat(scope): descriptions`
*   `fix(scope): descriptions`
*   `chore(scope): descriptions`
Examples: `feat(api): scaffold main HTTP router`, `fix(web): resolve graph nodes rendering offset`.

---

## 2. Directory & Coding Standards

*   Keep code organized in the defined monorepo structure. Do not place loose files in the project root.
*   File paths and names must use hyphens and lowercase (`kebab-case`).
*   React components use `PascalCase`.
*   Internal Go code must be documented, compile cleanly, and reside with its corresponding unit tests (`*_test.go`).
*   All functions are limited to a maximum of **50 lines**. Break down complex logic blocks.

---

## 3. Pull Request Checklist (Definition of Done)

Before submitting a branch merge, ensure:
1.  All files compile locally without warnings.
2.  `golangci-lint run` passes for Go backend files.
3.  `Biome` / ESLint linter checks clean all frontend files.
4.  Docker Compose containers spin up and database handshakes run.
5.  Unit tests exist and maintain a minimum code coverage of **70%**.
6.  The localized user flow smoke test passes.
