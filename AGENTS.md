# Agent instructions

## README and platform support

- Keep the README aligned with commands, configuration, integrations, and release assets that exist in this repository.
- For every published OS and architecture, document working install, update, and uninstall steps. Verify the actual release archive contents before saying a script or shell wrapper is included.
- Windows release binaries must have a PowerShell update path that selects the matching architecture, verifies the published checksum, and documents how to run from a checkout or download directly when supported.
- State shell integration limits plainly. Do not imply `ctx use` or `ctx clear` can update a PowerShell session until a PowerShell integration exists.
- Keep Mermaid diagrams and examples specific to current behavior; never imply that `ctx` copies credentials into context configuration.
- Describe `ctx` MCP as the orchestrator for complete environments and `awsp`/`ghp` MCPs as optional standalone provider interfaces. Do not duplicate provider logic in `ctx`.

## README structure

- Start with the Bedatty Engineering logo, project name, and a concise description.
- Use a small number of meaningful emojis in section headings and Mermaid node labels.
- Keep commands copyable and examples free of machine-specific paths, credentials, and account IDs.
- Keep the shared Bedatty Engineering footer at the end of the README and avoid a separate credits section.

## Workflow conventions

- Keep validation, routine maintenance, and release publishing in their respective thin callers to `modules-hub` at the configured repository tier.
- Do not put release build logic in validation or routine workflows.
