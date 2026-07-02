# PR Description

Please include a summary of the change and which issue/user story it resolves. Also specify target testing results and design constraints.

Fixes # (issue)

## Type of Change
- [ ] Bug fix (non-breaking change which fixes an issue)
- [ ] New feature (non-breaking change which adds functionality)
- [ ] Chore (refactoring, CI adjustment, dependency update)
- [ ] Breaking change (fix or feature that would cause existing functionality to not work as expected)

## Compliance Check
- [ ] Code follows the kebab-case file naming convention.
- [ ] Functions do not exceed 50 lines.
- [ ] No secrets are checked into the source tree.
- [ ] The Go backend compiles and passes `go test ./...`.
- [ ] The Next.js frontend builds without errors.

## Testing Performed
Describe the manual or automated test sweeps run to verify your changes.
- Test 1: ...
- Test 2: ...

## Checklist (Definition of Done)
- [ ] My code passes local linter sweeps.
- [ ] I have written unit tests for any new business logic.
- [ ] Unit test coverage meets the baseline requirement of **70%**.
- [ ] I have updated the documentation (e.g. README.md, DEVELOPMENT.md, or logs) where appropriate.
