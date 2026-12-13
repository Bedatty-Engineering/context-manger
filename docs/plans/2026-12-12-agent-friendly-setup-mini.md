# Agent-Friendly Context Setup — Implementation Plan

> **For implementers:** Use ring-default:dispatching-workflows (rolling-phase: elaborate
> the current phase against the real code, run it as a reviewed multi-agent
> workflow, then elaborate the next phase — repeat), or ring-dev-team:running-dev-cycle
> for the full subagent-orchestrated workflow.
> This document is the living source of truth — task elaboration for later
> phases is written back into it during execution.

**Goal:** Let people install and configure `ctx` for Codex and Claude with one guided command, then let agents discover the context associated with a repository.

**Architecture:** Keep `ctx` as the orchestrator and reuse its existing MCP stdio server. Add an idempotent setup command that registers the current `ctx` executable with installed MCP clients and adds a small managed instruction block to their global instructions without replacing user content. Add optional repository remotes to contexts and a read-only MCP discovery tool; execution remains opt-in as it is today.

**Tech Stack:** Go standard library, existing `fzf` TUI, Codex and Claude CLI MCP registration commands.

## Phase Overview

| Phase | Milestone | Epics | Status |
|-------|-----------|-------|--------|
| 1 | Humans can set up agents easily and agents can find the matching context | 1.1, 1.2, 1.3 | Detailed |

---

## Phase 1: Guided setup and repository-aware discovery

### Epic 1.1: Agent setup and repository discovery

**Goal:** `ctx agent setup` configures available Codex/Claude clients without changing unrelated MCP entries, and MCP clients can resolve a context using a repository remote.
**Scope:** `cmd/ctx` command routing, setup, context schema, guided setup, MCP tools.
**Dependencies:** none
**Done when:** Setup has a dry-run, is safe to rerun, preserves existing global instructions, and agent tools can resolve a uniquely mapped repository without exposing environment values.
**Status:** Done

#### Task 1.1.1: Add guided agent installation and repository-aware MCP discovery

- [x] Done

**Context:** `cmd/ctx/main.go` defines `Context`, command routing and the interactive dashboard. `cmd/ctx/mcp.go` exposes read-only context tools and opt-in `context.exec`. `cmd/ctx/configure.go` owns guided context creation. Existing README MCP instructions are manual.

**Implementation vision:** Add `repositories` as an optional list of Git remotes to `Context`; add an optional prompt to guided setup and normalize common HTTPS/SSH Git URLs for matching. Add `context.detect` which accepts an optional remote and otherwise reads `git remote get-url origin` from the MCP process working directory; return the matching context summary, a clear no-match result, or an ambiguity error. Add `ctx agent setup [--codex] [--claude] [--dry-run] [--allow-exec]`: with no client flag, detect installed clients; register `ctx` using the client CLI only when no `ctx` server is already configured; preserve existing instructions by replacing only a marked `ctx` block in `~/.codex/AGENTS.md` and `~/.claude/CLAUDE.md`. Keep agent setup read-only by default, make `--allow-exec` explicit, and provide a TUI entry that returns to the main menu. Report unavailable clients and existing registrations without overwriting them. Do not register `awsp` or `ghp` automatically; explain their standalone MCPs remain optional.

**Files:**
- Modify: `cmd/ctx/main.go`
- Modify: `cmd/ctx/configure.go`
- Modify: `cmd/ctx/mcp.go`
- Create: `cmd/ctx/agents.go`

**Verification:** `go build ./cmd/ctx` should compile the CLI and MCP server.

**Done when:** `ctx agent setup --dry-run` describes the selected integrations without writing; setup can configure either client, reruns safely, and preserves unrelated MCPs/instructions; a repository-associated context is discoverable through `context.detect`; unmatched and ambiguous repositories return actionable output.

### Epic 1.2: Human and agent setup documentation

**Goal:** README gives a short, copyable install and setup path for humans and AI agents.
**Scope:** README installation, quick start, command reference, MCP guidance.
**Dependencies:** none
**Done when:** README documents one-command agent setup, repository associations, read-only defaults, and optional standalone `awsp`/`ghp` integrations accurately.
**Status:** Done

#### Task 1.2.1: Document the human and agent setup path

- [x] Done

**Context:** README currently documents `ctx mcp` registration as separate commands for Codex and Claude, but has no guided agent setup command or repository mapping.

**Implementation vision:** Add `ctx agent setup` to the quick start and command table, show adding a repository remote during guided context creation, explain MCP auto-detection and `--dry-run`/`--allow-exec`, and retain the existing standalone provider MCP snippets as optional integrations. Keep the README structure, emoji conventions, Mermaid labels, and shared footer from `AGENTS.md`.

**Files:**
- Modify: `README.md`

**Verification:** Review README command examples against the CLI usage and implementation after Epic 1.1.

**Done when:** Every documented new command/flag exists and the default read-only/security behavior is clear.

### Epic 1.3: Integration review

**Goal:** The combined CLI, MCP, TUI, and README changes form one coherent user journey.
**Scope:** Review-only across Epic 1.1 and Epic 1.2.
**Dependencies:** 1.1, 1.2
**Done when:** Command help, TUI entry, MCP tool descriptions, config shape, and README all agree; no existing workspace changes were altered.
**Status:** Done

#### Task 1.3.1: Review integrated behavior and documentation

- [x] Done

**Context:** The repository has existing human flows and MCP tools that must remain compatible.

**Implementation vision:** Inspect the final diff for API/JSON consistency, check that old context JSON remains valid, confirm setup never replaces unrelated MCP servers or user instructions, and compare all new README commands with the implemented CLI paths. Do not modify unrelated release/workflow files.

**Files:**
- Modify: none (review only)

**Verification:** `git diff --check` and `go build ./cmd/ctx` passed. `ctx agent setup --dry-run` showed both installed clients and proposed paths without writing files.

**Done when:** The diff is whitespace-clean, the CLI builds, and each acceptance criterion above is evidenced by code inspection or the build result.
