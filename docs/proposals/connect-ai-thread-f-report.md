# Thread F execution report (2026-10-29)

Status of each Thread F item, with what ran and what did not.

## 1. `claude mcp add` one-liner on `/connect-ai` — done

- Claude.ai/Desktop tab (OAuth route) now shows
  `claude mcp add --transport http breno <remote-url>` as a copyable code
  block, below the paste-the-URL step. Without a token argument: Claude
  Code discovers Breno's OAuth sign-in from the endpoint itself.
- The token-based one-liner (`--header "Authorization: Bearer …"`) was
  already present in the Claude Code tab.
- Verified with `npx tsc --noEmit` (exit 0). No click-through of the page
  in a browser was run.

## 2. MCP discovery endpoint — done

- `GET /.well-known/mcp` (API root, no authentication, `Cache-Control:
  public, max-age=300`), served by
  `apps/api/internal/interfaces/http/mcp_discovery.go` (registered in
  `bootstrap.go` next to the other well-known routes). Everything in the
  document is read from live objects: protocol version constants, the
  OAuth configuration, the tool/prompt/resource registry, the scope list
  (`read ask export write`).
- Documented in both `docs/openapi.yaml` and
  `apps/api/internal/apidocs/openapi.yaml` (kept byte-identical, `fc /b`
  clean). All `apidocs` tests pass, including the public-API drift gate
  and the embedded-spec check.
- Tests: `internal/interfaces/http` compiled and run for Linux (the
  package pulls in the Linux-only sandbox file, so it cannot run on
  native Windows) — all pass, including three new discovery tests.

## 3. MCP registry submission — prepared, not submitted

- The discovery endpoint (item 2) is the machine-readable surface a
  registry wants. Documented under "For registries" in
  `apps/landing/content/docs/connect-ai/mcp-server.md` (embedded copy
  kept byte-identical).
- Listing in the public MCP registry needs a public HTTPS origin and the
  registry's own registration flow with the operator's account: an
  external, one-time act for the deployment owner. Server code needs
  nothing further.

## 4. SDK publishing — code and workflows ready, credentials are the owner's

- Go SDK module path fixed: `company-brain/sdk-go` →
  `github.com/Brainers-Labs/breno/packages/sdk-go` (README/DX guide
  updated; `apps/cli`'s `require` + `replace` and imports updated).
  `packages/sdk-go` tests pass; `apps/cli` builds, vets and its tests
  pass. Note this module path assumes the SDK continues to live in this
  repository under `packages/sdk-go`; spinning it out into its own repo
  would be a one-line change on top.
- npm publish workflow added (`.github/workflows/sdk-publish.yml`): keyed
  on tags `sdk-ts-v*`, validates the tag against `package.json`'s
  version, runs the test suite, publishes `@brainers/sdk-ts` with
  provenance and `--access public`. `packages/sdk-ts` now sets
  `publishConfig.access`. All 17 tests pass locally after a CRLF
  robustness fix in the spec-drift test.
- The workflow needs `NPM_TOKEN` configured as a repository actions
  secret; without it the publish step fails loudly (not skipped). The
  first tag push is itself the publish — nothing was published from this
  repository yet.
- Compile tags for the Go SDK are automatic (`go get` from a repo tag);
  cutting and pushing the first release tag publishes and was left to
  the owner.

## Release pipeline (`.goreleaser.yaml`) — verified

- goreleaser (latest, Windows build): `goreleaser check` passes on
  `.goreleaser.yaml` (1 file validated).
- `goreleaser build --snapshot --clean --single-target` succeeded: built
  `dist/breno_windows_amd64_v1/breno.exe` from `apps/cli`.
- The produced binary runs and prints the correctly wired metadata:
  `Breno CLI 0.1.0-SNAPSHOT-227631a (Commit: 227631a…, Built: 2026-…Z)`.
- Running the real release (`goreleaser release`) pushes tags and
  publishes GitHub releases: owner action.

## Still open (blocks outside this repository)

- Cursor/VS Code deep links — still awaiting the custom-scheme policy
  decision from Thread B.
- Claude/ChatGPT screenshots and a live demo endpoint require a public
  deployment; too early to capture.
- Live OAuth sign-in / MCP-Inspector runs need that same deployment.
- CI integration tests gated on `TEST_PG_DSN` (capture drafts, MCP
  streamable, routine workflow) run twice on fresh databases.
