# DSH Runtime - Risks and Change Management

**Status:** Operating model for the recommended option.
**Scope:** a pinned `breno-dsh-runtime` image built from a DSH installer/runtime
artifact; one process per employee session in a container; Breno is the control
plane.
**Related:** `HARNESS-DSH-EVALUATION-2026-11-15.md`, `C0-IMPLEMENTATION-PLAN.md`,
`harness/dsh/`.

---

## 1. The rule

**DSH is a pinned runtime, not a source dependency.** Nothing changes in
production because DeepSeek published a new build, a new package, or a new
default. A change reaches Breno only through an explicit upgrade PR that passes
the contract suite and the evals.

The repo contains the contract, not the 681 MB app:

- `harness/dsh/VERSION` - DSH version, artifact URL, SHA-256, image digest,
  profile hash.
- `harness/dsh/breno.patch.yml` - the profile patch (MCP, model route,
  permissions).
- `harness/dsh/profiles/` - the `headless` and `sdk` profile templates.
- `harness/dsh/contract/` - the contract tests and golden tasks.
- The image is built in CI and referenced by digest; binaries are never
  committed.

---

## 2. Risk register

| # | Risk | Severity | Why it matters | Mitigation |
|---|---|---|---|---|
| R1 | **Full runtime is not publicly installable** | High | `@deepseek-ai/dsh-headless` needs `@deepseek-ai/dsh-code-runtime-worker`, which is not on npm (404). The desktop installer bundles it. A clean `npm install` fails. | Build from a pinned installer/runtime tarball; mirror it; record the checksum; do not depend on npm for the full runtime. |
| R2 | **Private packages have no public license** | High | The public packages are MIT/BSD, but the private worker is part of the desktop app and governed by DeepSeek's terms. Redistribution to customers may not be covered. | Legal review before shipping the image to customers. Prefer Breno-hosted execution, or let the customer install DSH themselves, until the terms are confirmed. |
| R3 | **Pre-1.0 API and profile churn** | High | DSH is `0.2.2-rc.1`. SDK methods, event shapes, tool names, profile YAML and defaults can change. | Pin exact versions and image digest; contract tests; adapter isolates the SDK; never use `latest`. |
| R4 | **Supply-chain integrity** | High | An installer download can be replaced or unavailable. | Verify the vendor signature where present and a pinned SHA-256; mirror the artifact in Breno-controlled storage; SBOM + vulnerability scan; sign the image (cosign). |
| R5 | **Sandbox is not a security boundary** | High | DSH's file/shell policy is host policy; workflow PTC says network is not restricted; a malicious repo can escape the workspace. | Run the whole DSH process in a hardened container: non-root, read-only root, no Docker socket, no host mounts, egress allowlist, seccomp, CPU/memory/pid limits. |
| R6 | **Secrets exposure** | High | Model keys and MCP tokens are environment variables in the process. | Per-session, short-lived tokens; per-tenant model keys; never log env; mount secrets as files or use a secret manager; scrub crash dumps; rotate. |
| R7 | **MCP token scope** | High | A token that can read the whole workspace or write actions is dangerous if leaked. | Per-session token, least scopes (`read`, or `read` + named write tools), short TTL, org/session binding, revocation. |
| R8 | **Data in local session logs** | Medium-High | DSH persists JSONL sessions and tool output on disk; prompts may contain company data. | Per-session ephemeral volume; encryption at rest; delete on completion; mirror only the redacted event stream to Postgres; retention policy. |
| R9 | **No built-in multi-tenancy** | High | DSH is single-user; one process must not serve two orgs. | One container per session; org/session IDs in the control plane; never share a DSH process across tenants; network policy. |
| R10 | **Approval deadlock in headless** | Medium | `--approval-policy ask` can block with no UI; `never` bypasses the gate. | Approval plugin/bridge to Breno Inbox; use `never` only inside a container already scoped to a pre-approved envelope (e.g. PR-only); contract test the suspend/resume path. |
| R11 | **Tool/skill name changes** | Medium | Skills and prompts reference native tool names; a rename breaks them. | Prefer MCP names (`mcp__breno__*`, stable); contract test native tool roster; version skills; fail loudly. |
| R12 | **Model behavior/cost drift** | Medium | A new DSH default model changes quality and cost. | Pin provider/model per employee in Breno; do not rely on DSH defaults; eval before promotion; budgets and fallbacks. |
| R13 | **Image size and cold start** | Medium | ~681 MB desktop runtime; per-session start is not free. | Slim image (headless/SDK only), warm pool for active employees, start timeout, idle shutdown, measure p95. |
| R14 | **Operational complexity** | Medium | Process-per-session, orphans, log collection, upgrades. | Supervisor with leases/heartbeat/reaper; kill on timeout; one image digest per release; canary and rollback. |
| R15 | **Upstream support/disappearance** | Medium | The linked GitHub repo was 404; support path is unclear. | Last-known-good image kept; adapter fallback; legal/contract review; do not build a business-critical dependency without an exit plan. |
| R16 | **Node/Electron/Chromium CVEs** | Medium | The runtime includes Node (and the installer may include Electron/Chromium). | Rebuild monthly and on critical CVEs; scan; minimal image; no browser in server profile. |
| R17 | **LibreOffice licensing** | Medium | `libreoffice-kit` is MPL-2.0 and bundles LibreOffice (MPL/LGPL). | Notices, source offer, legal review; keep it in a separate layer; do not modify covered files without compliance. |
| R18 | **Brand/redistribution** | Low-Medium | The desktop app is DeepSeek-branded; we must not present it as Breno. | Own UI; no DeepSeek marks; internal image only until terms are clear. |
| R19 | **Network egress** | High | DSH can call the internet; a compromised prompt can exfiltrate data. | Egress allowlist (model API, Breno API, package mirrors); DNS policy; no arbitrary outbound; log destinations. |
| R20 | **Windows/macOS vs Linux drift** | Medium | Devs run the desktop app; production runs Linux. | Container parity; contract tests in Linux CI; desktop only for interactive dev. |

---

## 3. What happens when DSH changes its codebase

**Nothing automatically.** The pin is the control. A new DSH release is an
**upgrade event**, not a dependency refresh.

### 3.1 The upgrade pipeline

1. **Acquire**: download the new installer/runtime artifact to the Breno mirror;
   record URL, version, SHA-256, signer (if any).
2. **Verify**: signature/checksum; malware scan; SBOM (syft); license scan;
   compare the public package versions and the private worker version.
3. **Build**: `breno-dsh-runtime:<version>` from the pinned base
   (`node:24.21.0` or the installer's runtime); non-root; read-only root;
   no secrets in layers.
4. **Contract suite** (must pass before any canary):
   - boot and `initialize`;
   - `tools/list` contains the expected Breno MCP tools;
   - `mcp__breno__search` call returns JSON;
   - session start -> one tool call -> final answer;
   - approval-required tool suspends and resumes after a decision;
   - cancel kills the process and marks the session cancelled;
   - office skill produces a valid DOCX/PPTX;
   - coding task opens a PR in a test repo, cannot merge;
   - event schema snapshot matches the adapter.
5. **Evals**: golden tasks per employee role; compare success, groundedness,
   latency, cost, approval rate against the previous version.
6. **Canary**: one internal workspace or one employee for 24-48h; watch errors,
   cost, orphan processes.
7. **Promote**: update `VERSION` and the image digest; rollout; keep the
   previous digest for rollback.
8. **Rollback**: flip the digest; no data migration; sessions in flight are
   drained or cancelled.

### 3.2 What breaks, and where it is caught

| DSH change | Blast radius | Caught by |
|---|---|---|
| SDK JSON-RPC handshake | Session start fails | contract boot test |
| Event shape | Trace/approval mapping breaks | event schema snapshot |
| Native tool rename | Skills/prompts fail | native tool roster test |
| Profile YAML schema | Profile does not boot | `--dump-config` + boot test |
| MCP client behavior | Breno tools not discovered | `tools/list` test |
| Sandbox default | Security posture changes | policy/escape tests + review |
| Office skill output | Document regression | golden DOCX/PPTX checks |
| Default model | Quality/cost shift | evals + cost budget |
| Private worker | Runtime fails to start | installer smoke test |

### 3.3 If upstream breaks or disappears

- Keep the last-known-good image and artifact mirrored.
- The `Adapter` interface lets Breno switch to a fallback (OpenHands coding
  worker, minimal SDK profile, or a future native loop) without changing the
  control plane.
- The fallback is degraded (fewer tools), but sessions, approvals, audit and
  billing keep working.
- Do not assume the upstream repo/support will be available; treat the runtime
  as a binary dependency with an exit plan.

---

## 4. What happens when we change our codebase

| Change | Rebuild DSH image? | What runs |
|---|---|---|
| `breno.patch.yml` (MCP URL, permissions) | No, mount it | Profile boot + contract suite |
| `profiles/*` | No, mount/copy | Profile boot + tool roster |
| Breno MCP tools | No | DSH discovers at session start; MCP contract tests |
| `internal/harness` adapter | No | Go tests + fake adapter; contract suite |
| Skills (`SKILL.md`) | No, mount | Skill load test + golden task |
| Employee instructions/policy | No | Eval + policy tests |
| DSH version | **Yes** | Full upgrade pipeline |
| Container base/CVE | **Yes** | Rebuild + scan + contract |
| Model provider key/route | No | Smoke call + budget check |

Normal Breno CI (Go build/vet/gofmt, web tsc/build, migrations, tests) is
unchanged. A DSH upgrade is a separate, gated release.

---

## 5. Minimum controls before the first production session

1. `VERSION` file with version, artifact URL, SHA-256, image digest, profile
   hash.
2. `breno-dsh-runtime` image built in CI, signed, scanned, non-root,
   read-only root, no host mounts, egress allowlist.
3. One container per session; per-session MCP token; per-tenant model key.
4. Approval bridge tested for suspend/resume; `never` only for pre-approved
   scopes.
5. Event mirror to Postgres; JSONL volume ephemeral and encrypted.
6. Budget, wall-time, step and tool-call caps; reaper for orphans.
7. Contract suite + golden tasks in CI; canary and rollback documented.
8. Legal review of the private runtime, LibreOffice and DeepSeek terms before
   shipping to customers.

---

## 6. The honest summary

The code-change risk is manageable: pin, test, canary, roll back. The bigger
risks are **legal redistribution of the private runtime**, **sandbox escape**,
**secret/token leakage**, and **upstream disappearance**. Those are not solved
by a lockfile. They require an image, a contract suite, container hardening, a
mirror, and a legal review - and a fallback path if DSH stops being a viable
dependency.
