# Handoff: Optional Linux Container for Remote MCP (`cse mcp --http`)

**Status:** Active (design & slices ready; awaiting execution when the developer has access to their home server).  
**Scope:** Completely **optional and non-integral**. Windows desktop `UserInstall` (`stdio` for Claude Desktop, Codex, Antigravity) remains the primary supported distribution; nothing in Windows packaging, teacher onboarding, or default workflows may depend on Docker, Linux, or a home server.

---

## Goal

Allow a teacher/developer who already runs a private Linux Docker host (e.g., home NAS/server) and their own HTTPS tunnel (e.g., named Cloudflare Tunnel or Tailscale Funnel) to run `cse mcp --http --token-path` headless on Linux, so remote-only MCP clients like the **Gemini Windows app** (`Gemini.exe`) can use CE-SE from **multiple PCs** — including **low-permissions school PCs** with zero local installs or admin rights.

---

## What Is Already Done (2026-12-08)

- `cse mcp --http` (loopback-only Streamable HTTP + single-user OAuth 2.1) and `--token-path` / `--rotate-token` / `--show-url` are implemented in `internal/mcpserver/http.go` and wired in `cmd/cse/main.go`.
- Windows Credential Manager persistence (`CanvasExpert-SE/MCP-HTTP/v1`) is implemented in `internal/platform/windows.go`.
- Read-only MCP tools explicitly set `DestructiveHint: false` in `internal/mcpserver/server.go` (`addReadTool`).
- Live spike verified `Gemini.exe` Developer Mode / Connected Apps syncing all 71 tools and running live Canvas queries over Streamable HTTP + `--token-path` via a Cloudflare Tunnel.
- Local tests pass (`go test -count=1 ./internal/mcpserver ./cmd/cse ./internal/platform`).

---

## Architecture & Boundaries

```text
Any PC (home, laptop, low-permissions school PC)
  └─ Gemini.exe / gemini.google.com (account-wide Connected App)
       │  HTTPS POST /mcp/<160-bit-secret>
       ▼
  User-managed HTTPS Tunnel (e.g., named Cloudflare Tunnel / Tailscale Funnel)
       │  shared container loopback (127.0.0.1:8787)
       ▼
  CE-SE Linux Container (`cse --workspace /data/install mcp --http --token-path`)
       ├─ /data/install   (local UserInstall: pulled work, drafts, receipts)
       ├─ /data/usersync  (authoritative UserSync: Teacher_Override.md, context/, .cse/students.csv)
       └─ Secrets via env vars / mounted Docker secret files (never inside /data/*)
```

### Design invariants
1. **Loopback-only HTTP bind stays enforced:** Keep `validateLoopbackAddr` in `internal/mcpserver/http.go`. Pair `cse` with the tunnel container in a shared network namespace (e.g., `network_mode: "service:cloudflared"`) so port `8787` is never exposed even on the Docker bridge.
2. **Secrets never enter `UserInstall` or `UserSync`:** Canvas PATs and the MCP HTTP path token come from environment variables or `0600` secret files mounted outside `/data/install` and `/data/usersync`. Never log tokens; keep `--show-url` opt-in.
3. **No personal/homelab details in git:** Never commit personal domains, tunnel IDs, NAS paths, or Compose overrides with real hostnames. Ship only generic example templates.
4. **Honest headless limits:**
   - **Works remotely from any PC:** All Canvas reads/writes (`list_courses`, `pull_work`, `post_results`, `push_document`, `push_quiz`, `validate_*`, `inbox_*`, `assign_to`, `late_sweep`, `personal_dates`, `retake`, `carry_grades`, `stad_*`, `work_habits`, `upload_file`, `canvas_get`) and all `UserSync`/workspace file tools.
   - **Remains Windows-local (not supported remotely):** `start_local_ui`, `start_parent_review` (Outlook COM drafts and `127.0.0.1` review pages), local Downloads printing (`save_draft_pdf`, `stad_print_teams`), and `cse install`.
   - **Privacy note for consumer Gemini:** Consumer Gemini Custom Apps require a personal Google Account with Keep Activity enabled. Keep `aliases: true` on and avoid un-anonymized `inbox_read` when school policy does not cover personal accounts.

---

## Slices

### Slice 1 — Fix Linux cross-compile & add non-Windows credential loading
**Files:** `internal/platform/other.go`, `internal/platform/pick_other.go`, `internal/platform/other_test.go` (new)

1. **Fix duplicate symbol:** `GOOS=linux GOARCH=amd64 go build ./cmd/cse` currently fails because `PickFolder` is declared in both `internal/platform/other.go:10` and `internal/platform/pick_other.go:10`. Remove the duplicate in `other.go`.
2. **Add headless env-var / secret-file credential loading in `internal/platform/other.go`:**
   - `LoadCredential()`: read `CSE_CANVAS_ORIGIN` and `CSE_CANVAS_TOKEN` (or `CSE_CANVAS_TOKEN_FILE`, trimmed). Return `ErrNoCredential` if unset.
   - `LoadTeammateCredential(id)`: read `CSE_CANVAS_ORIGIN` and `CSE_TEAMMATE_TOKEN_<id>` (or `_FILE`). Return `ErrNoTeammateCredential` if unset.
   - `LoadMCPHTTPToken()`: read `CSE_MCP_HTTP_TOKEN` (or `CSE_MCP_HTTP_TOKEN_FILE`). Return `ErrNoCredential` if unset.
   - `SaveMCPHTTPToken(tok)`: if `CSE_MCP_HTTP_TOKEN_FILE` is set, write with `0600` perms; otherwise return a clear error telling the operator to set `CSE_MCP_HTTP_TOKEN` (or `_FILE`).
   - Keep `SaveCredential` / `DeleteCredential` returning a clear non-Windows message (managed via container secrets, not WebUI).
3. **Checks:**
   - `GOOS=linux GOARCH=amd64 go build ./cmd/cse` succeeds.
   - Unit tests for env-var and `_FILE` credential loading + missing-credential error semantics.

### Slice 2 — Headless server polish (`GET /healthz`, `SIGTERM`, startup noise)
**Files:** `internal/mcpserver/http.go`, `internal/mcpserver/http_test.go`, `cmd/cse/main.go`

1. Add `GET /healthz` returning `200` with body `ok\n` (no secrets, no workspace paths) for container health checks.
2. Confirm `cmd/cse/main.go` handles `SIGTERM` (in addition to `SIGINT`) so `docker stop` shuts down the HTTP server gracefully.
3. Verify `engine_info` `update-stage` on Linux does not error or nag about Windows `cse.exe` releases when running inside a container.
4. **Checks:** `go test -count=1 ./internal/mcpserver ./cmd/cse`.

### Slice 3 — Optional Linux container packaging & generic example
**Files:** `deploy/linux-mcp/Dockerfile`, `deploy/linux-mcp/compose.example.yml`, `deploy/linux-mcp/README.md` (all new, untouched by Windows release scripts)

1. **Multi-stage `Dockerfile`:**
   - Builder: `golang` image with `CGO_ENABLED=0 GOOS=linux go build -o /out/cse ./cmd/cse`.
   - Runtime: minimal Alpine or Debian-slim with `ca-certificates` and `tzdata` (needed for Canvas TLS and school-time timezone math), running as a non-root user.
   - Entrypoint: `cse --workspace /data/install mcp --http --token-path`.
   - `HEALTHCHECK` hitting `http://127.0.0.1:8787/healthz`.
2. **`compose.example.yml`:**
   - Shows `cloudflared` + `cse` sharing `network_mode: "service:cloudflared"`, volume mounts for `/data/install` and `/data/usersync`, and placeholder env/secret variables.
3. **`deploy/linux-mcp/README.md`:**
   - Clearly marked **Optional / Advanced / Self-Hosted**.
   - Explains `UserSync` access options from multiple PCs (SMB/Syncthing at home; browser-based Filebrowser behind Cloudflare Zero Trust Access for locked-down school PCs; direct Gemini edits via `write_workspace_file`).
   - Documents headless limits and consumer-Gemini privacy boundaries.

### Slice 4 — Live verification (run by the developer at home)
*Not automated; run when back at the home server.*

1. Build and start the container + named HTTPS tunnel (`https://<subdomain>.<domain>/mcp/<secret>`).
2. Verify `GET /healthz` locally inside the container namespace and verify bare `/mcp` returns `404` externally.
3. Connect the permanent URL in `Gemini.exe` and verify:
   - All tools sync cleanly, and read-only tools (`list_courses`, `canvas_get`, `audience_report`) show `Read-only` **without** `Destructive`.
   - `list_courses` and `read_workspace_file` read from mounted `/data/usersync`.
   - Restarting the container keeps the exact same URL working in `Gemini.exe` without re-linking.
4. Test from a second PC (including a low-permissions school PC) with zero local installs.
5. Update `docs/engine-capabilities.md` and `internal/localui/capabilities.go` only if this graduates from optional spike to a documented capability, keeping local-test vs. live-verified distinctions explicit.
