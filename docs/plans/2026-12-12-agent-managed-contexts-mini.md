# Agent-Managed Contexts — Implementation Plan

> **For implementers:** Use ring-default:dispatching-workflows (rolling-phase: elaborate
> the current phase against the real code, run it as a reviewed multi-agent
> workflow, then elaborate the next phase — repeat), or ring-dev-team:running-dev-cycle
> for the full subagent-orchestrated workflow.
> This document is the living source of truth — task elaboration for later
> phases is written back into it during execution.

**Goal:** Let AI agents create, update, and delete local contexts through MCP while keeping configuration management separate from command execution.

**Architecture:** Extend the existing stdio MCP with opt-in write tools guarded by `--allow-manage`; retain `--allow-exec` as an independent permission for running commands. Reuse the existing `Context` model, validation, config serialization, and non-secret summaries. Agent setup also registers the standalone read-only `awsp` and `ghp` MCPs when those binaries are installed, so agents can choose valid local provider identities without duplicating provider behavior.

**Tech Stack:** Go standard library, existing JSON config, MCP stdio server.

## Phase Overview

| Phase | Milestone | Epics | Status |
|-------|-----------|-------|--------|
| 1 | An agent can safely maintain contexts and people can enable it with one setup command | 1.1, 1.2, 1.3 | Detailed |

---

## Phase 1: Opt-in context management

### Epic 1.1: MCP context lifecycle tools

**Goal:** Agents can discover provider identities and create, update, and delete contexts through MCP only when configuration management is explicitly enabled.
**Scope:** MCP tool schemas/calls, CLI flags, guided agent setup and optional provider MCP registration.
**Dependencies:** none
**Done when:** `context.create`, `context.update`, and `context.delete` are absent by default, appear under `--allow-manage`, preserve provider credentials, validate updates, and return summaries without environment values or credentials embedded in remotes; setup registers read-only `awsp`/`ghp` MCPs when available.
**Status:** Done

#### Task 1.1.1: Add guarded MCP context lifecycle operations

- [x] Done

**Context:** The MCP currently lists, describes, plans, detects, checks, and optionally executes contexts. Context JSON is local and updated atomically by `writeConfigFile`; `validate` checks environment names, AWS profile and VPN command shape.

**Implementation vision:** Add independent `allowManage` handling to `ctx mcp` and `ctx agent setup`; `--allow-manage` exposes `context.create`, `context.update`, and `context.delete`, while `--allow-exec` remains required only for `context.exec`. Create accepts name, description, repository remotes, AWS profile, GitHub host/user, environment map, and VPN connect/disconnect arrays; require a non-empty name and fail if it already exists. Update accepts the same optional fields, changes only fields present, merges provided environment keys, and supports `removeEnvironment` plus `removeProviders` (`aws`, `github`, `vpn`, `repositories`, `environment`, `description`) for explicit removal. Delete requires `name` and exact `confirmName`, refuses to remove a context active in this process, and errors when the name does not exist. All writes load current config, validate the complete resulting context, save via `writeConfigFile`, and return `summarizeContext`; never return environment values or credentials embedded in repository URLs. Refuse to write when management is disabled. During agent setup, register the local `awsp mcp` and `ghp mcp` servers read-only when their binaries are on `PATH`; leave existing entries untouched and skip missing binaries. Never enable their auth/account-switch options automatically. Update managed agent instructions to explain these tools, the `--allow-manage` setup path, explicit user intent before delete, and that environment values are local plaintext configuration rather than a secret store. Existing MCP server registrations remain unchanged; tell users to remove/re-add one if they want to change its permission flags.

**Files:**
- Modify: `cmd/ctx/main.go`
- Modify: `cmd/ctx/mcp.go`
- Modify: `cmd/ctx/agents.go`

**Verification:** `go build ./cmd/ctx` should compile the CLI and MCP server.

**Done when:** Default MCP exposes no write tools; `ctx mcp --allow-manage` does; create/update/delete validate and persist as specified; `ctx agent setup --allow-manage` registers that server command and documents the permissions accurately.

### Epic 1.2: Human-facing setup and security documentation

**Goal:** People can install the complete ctx/awsp/ghp agent workflow with one command and understand each permission boundary.
**Scope:** README MCP installation and command reference.
**Dependencies:** none
**Done when:** README documents provider MCP auto-registration, create/update/delete permissions, exec separation, removal confirmation, and safe treatment of environment values.
**Status:** Done

#### Task 1.2.1: Document context management for agents

- [x] Done

**Context:** README currently documents agent discovery and a separate `--allow-exec` flag but has no managed-context MCP tools.

**Implementation vision:** Add `ctx agent setup --allow-manage` as the recommended agent-management setup; explain it also registers installed `awsp` and `ghp` MCPs read-only so agents can select real profile/account names. Show the combined `--allow-manage --allow-exec` form only as a distinct full-access choice. Explain setup will not replace existing MCP server registrations, and that environment values are stored in the local context file, not a secrets manager. Preserve the README structure, emoji conventions, and shared footer.

**Files:**
- Modify: `README.md`

**Verification:** Review new examples against the actual CLI flags and MCP tool schemas.

**Done when:** All commands and permission behavior in the README match the implementation.

### Epic 1.3: Integration review

**Goal:** CLI, MCP schemas, persistence behavior, setup, and docs agree.
**Scope:** Review only.
**Dependencies:** 1.1, 1.2
**Done when:** Old context JSON remains compatible, disabled writes fail clearly, enabled writes return redacted summaries, and no execution permission is implied by management permission.
**Status:** Done

#### Task 1.3.1: Review integrated contracts and build

- [x] Done

**Context:** Context creation and provider execution are separate concerns; the two MCP permissions must remain independent.

**Implementation vision:** Inspect the final schema and dispatcher side by side, check every documented flag/tool name, confirm updates preserve omitted fields and delete refuses the active context, and build the CLI. Do not add or run automated tests.

**Files:**
- Modify: none (review only)

**Verification:** `git diff --check` and `go build ./cmd/ctx` passed. `ctx agent setup --dry-run --allow-manage --allow-exec` displayed the expected independent permissions and registration arguments without writing files.

**Done when:** Diff is whitespace-clean, CLI builds, and all epic acceptance criteria are met by code inspection.
