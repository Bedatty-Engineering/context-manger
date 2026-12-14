<table>
<tr>
<td><img src="https://github.com/Bedatty-Engineering.png" alt="Bedatty Engineering" width="72" /></td>
<td><h1>ctx</h1><p>Run commands in ready-to-use engineering contexts.</p></td>
</tr>
</table>

[![Go](https://img.shields.io/badge/Go-1.22%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Latest release](https://img.shields.io/github/v/release/Bedatty-Engineering/context-manger?display_name=tag&sort=semver)](https://github.com/Bedatty-Engineering/context-manger/releases)
[![License](https://img.shields.io/badge/license-MIT-2ea44f)](./LICENSE)
[![AI agents](https://img.shields.io/badge/AI%20agents-MCP-6558F5)](#-ai-agents)

`ctx` groups the accounts and settings for an environment into one named
context. Activate a context in your current shell, run a command with its
settings, or open an interactive shell.

A context can select an AWS profile through
[`awsp`](https://github.com/Bedatty-Engineering/awsp), a GitHub account through
[`ghp`](https://github.com/Bedatty-Engineering/ghp), environment variables,
and optional VPN commands. Configuration stays in a local JSON file.

## 🧭 How it works

```mermaid
flowchart LR
    Person[👩‍💻 Developer] --> Ctx[🧩 ctx]
    Agent[🤖 Codex, Claude Code, or MCP client] -->|MCP stdio| Ctx
    Ctx --> Config[(📄 Local contexts.json)]
    Ctx --> AWS[☁️ awsp and AWS CLI]
    Ctx --> GitHub[🐙 ghp and GitHub CLI]
    Ctx --> Settings[🔧 Environment and optional VPN]
    AWS --> Session[🚀 Prepared shell or command]
    GitHub --> Session
    Settings --> Session
```

`ctx` reads the local context, prepares the selected providers, and starts the
shell or command with those settings. MCP clients can inspect context metadata;
the read-only server does not return variable values.

## 📚 Contents

- [How it works](#-how-it-works)
- [Features](#-features)
- [Requirements](#-requirements)
- [Install](#-install)
- [Quick start](#-quick-start)
- [Shell integration](#-shell-integration)
- [Commands](#-commands)
- [Context configuration](#-context-configuration)
- [AI agents](#-ai-agents)
- [Local development](#-local-development)
- [Changelog](#-changelog)
- [Maintainer automation](#-maintainer-automation)
- [Privacy](#-privacy)
- [License](#-license)

## ✨ Features

- Save named environments in the operating system's user config directory.
- Create and edit contexts through a guided menu or your preferred code editor.
- Return to the previous menu or choose Exit ctx at any point in the TUI.
- Preview a context with `ctx plan` without starting a session.
- Run a command or shell with AWS credentials, a GitHub identity, and variables.
- Connect and disconnect a VPN with configured commands.
- Switch or clear the context in the current shell with `ctx use` and `ctx clear`.
- Set up Codex and Claude Code with one command and give agents repository-aware context discovery.

## ✅ Requirements

| Dependency | Needed for |
| --- | --- |
| macOS, Linux, or Windows (amd64 or arm64) | Prebuilt release archives |
| Go 1.22 or later | Build and install from source |
| [fzf](https://github.com/junegunn/fzf) | Interactive context picker |
| `awsp` and AWS CLI v2 | Contexts with an AWS profile |
| `ghp` and GitHub CLI | Contexts with a GitHub account |
| VPN client | Contexts with VPN commands |

AWS, GitHub, and VPN tools are optional unless a context uses them. `fzf` is
only needed for the interactive picker.

Release binaries are published for macOS, Linux, and Windows on amd64 and
arm64. The installer and current-shell integration support Bash and Zsh on
macOS/Linux. There is no PowerShell integration yet, so `ctx use` and
`ctx clear` cannot update the current PowerShell session. On Windows, download
and extract the matching archive, then use CLI commands that do not need to
change the parent shell.

## 📦 Install

Install the latest release and configure global Codex/Claude access with one
command on macOS or Linux (Bash/Zsh):

```sh
curl -fsSL https://raw.githubusercontent.com/Bedatty-Engineering/context-manger/main/scripts/install-release.sh | bash
```

The installer detects your OS and architecture, verifies the release checksum,
installs `ctx`, configures Bash/Zsh integration and `PATH`, and registers the
user-scoped MCP plus persistent global instructions for installed Codex and
Claude Code clients. After restarting the terminal and agent app, `ctx` is
available in new sessions across repositories. Context management is enabled;
command execution stays disabled unless you separately opt in with
`--allow-exec`. Run `ctx init` and `ctx setup` when you are ready to add local
contexts. Releases for Windows are available from
[GitHub Releases](https://github.com/Bedatty-Engineering/context-manger/releases)
for manual installation.

To build and install from source instead:

To build and install from source:

```sh
git clone https://github.com/Bedatty-Engineering/context-manger.git
cd context-manger
./scripts/install.sh
```

The source installer puts `ctx` in `~/.local/bin`. Add that directory to
`PATH` if needed. Update to the latest macOS/Linux release and refresh the
global agent setup with:

```sh
curl -fsSL https://raw.githubusercontent.com/Bedatty-Engineering/context-manger/main/scripts/install-release.sh | bash -s -- --update
```

If an agent client already has a `ctx` MCP registration, setup leaves its
permissions unchanged. Remove that registration before rerunning the installer
to replace it with the new permission flags.

On Windows PowerShell, update a release binary directly from GitHub:

```powershell
irm https://raw.githubusercontent.com/Bedatty-Engineering/context-manger/main/scripts/update.ps1 | iex
```

Set `$env:CTX_VERSION = 'v0.2.0'` before running the command to pin a stable
release. The updater finds `ctx.exe` on `PATH` or uses `CTX_INSTALL_DIR`, then
verifies the matching Windows archive against the release checksum before
replacing the executable.

## 🗑️ Uninstall

On macOS/Linux, remove the binary and shell integration directly:

```sh
curl -fsSL https://raw.githubusercontent.com/Bedatty-Engineering/context-manger/main/scripts/uninstall.sh | bash
```

From a checkout, run `./scripts/uninstall.sh`. These commands leave your saved
contexts in the operating system's config directory. Remove the `source`
line for `ctx.sh` from `.bashrc` or `.zshrc` as well. Set `CTX_INSTALL_DIR`
and `CTX_DATA_DIR` before running the command if you used custom directories.

On Windows, remove the executable from `PATH` with PowerShell:

```powershell
$ctx = Get-Command ctx.exe -ErrorAction SilentlyContinue
if ($ctx) { Remove-Item -LiteralPath $ctx.Source -Force }
else { Write-Host 'ctx.exe was not found on PATH' }
```

This removes the executable only; context configuration is left in place.

## 🚀 Quick start

```sh
ctx init
ctx
```

Create a context from the menu or choose **Guided setup with awsp and ghp**.
The setup can list AWS profiles, check credentials or start SSO login, and
select a GitHub CLI account. You can also associate the context with a Git
remote so an agent can find it while working in that repository. It saves the
selected profile and account name, not their credentials.

You can also use commands directly:

```sh
ctx setup acme/platform/dev
ctx plan acme/platform/dev
ctx exec acme/platform/dev -- kubectl get pods
```

Choose one command for the initial setup, based on the permissions you want:

| Access | First setup command |
| --- | --- |
| Read-only discovery (default) | `ctx agent setup` |
| Create, update, and delete contexts | `ctx agent setup --allow-manage` |
| Let the agent run context commands through MCP | `ctx agent setup --allow-exec` |
| Manage contexts and run commands through MCP | `ctx agent setup --allow-manage --allow-exec` |

The command detects installed Codex and Claude Code clients and registers the `ctx`
MCP server. When `awsp` or `ghp` is installed, setup also registers its
read-only provider MCP so agents can inspect AWS profiles and GitHub
identities. Missing providers are skipped. Add `--dry-run` to preview the
selected setup, or use `--codex` or `--claude` to select one client. Context
management and command execution are separate permissions.

Restart the client after setup so it loads the new MCP servers. Setup leaves
existing `ctx`, `awsp`, and `ghp` registrations unchanged. To change a
registration, remove it from the client first (for example,
`codex mcp remove ctx` or `claude mcp remove ctx`), then run setup again.

## 🐚 Shell integration

`ctx use` and `ctx clear` need shell integration because a child process
cannot change its parent shell. The installer prints a `source` command; add
it to `~/.zshrc` or `~/.bashrc`, then restart the shell or source the file.
The source installer installs the integration for you. If you installed a
release archive, download `shell/ctx.sh` from the same release tag:

```sh
CTX_VERSION=v0.1.0 # Use the tag matching the downloaded archive.
mkdir -p "$HOME/.local/share/ctx"
curl -fsSL "https://raw.githubusercontent.com/Bedatty-Engineering/context-manger/$CTX_VERSION/shell/ctx.sh" \
  -o "$HOME/.local/share/ctx/ctx.sh"
echo 'source "$HOME/.local/share/ctx/ctx.sh"' >> "$HOME/.zshrc"
source "$HOME/.local/share/ctx/ctx.sh"
```

Then activate or clear a context:

```sh
ctx use acme/platform/dev
ctx clear
```

`ctx use` replaces variables managed by the previous context, applies the
new AWS, GitHub, and environment settings, and connects its VPN when configured.
`ctx clear` disconnects the VPN and unsets those variables. Clearing a local
context does not revoke AWS SSO or GitHub authentication.

## 🧰 Commands

| Command | Action |
| --- | --- |
| `ctx` | Open the interactive menu. |
| `ctx setup [context]` | Create or edit a context with guided setup. |
| `ctx select` | Choose a context and open its shell. |
| `ctx config` | Edit the JSON configuration. |
| `ctx init` | Create the configuration file. |
| `ctx list` | List configured contexts. |
| `ctx plan <context>` | Preview the settings a context will apply. |
| `ctx use <context>` | Activate a context in the current shell. |
| `ctx clear` | Clear the active context from the current shell. |
| `ctx exec <context> -- <command> [args...]` | Run a command in a context. |
| `ctx shell <context>` | Open a shell in a context. |
| `ctx current` | Show the current context. |
| `ctx doctor` | Check local dependencies and configuration. |
| `ctx mcp [--allow-manage] [--allow-exec]` | Start MCP; context writes and the agent's `context.exec` tool are opt-in. |
| `ctx agent setup [options]` | Register the context MCP server with installed AI clients. |

Use `ctx mcp --allow-manage` to expose context create/update/delete tools.
Add `--allow-exec` separately to expose the agent's `context.exec` tool; it
does not disable `ctx exec` in the CLI or shell.
`ctx help` prints the full command usage.

## ⚙️ Context configuration

`ctx init` creates the configuration file in the operating system's user
config directory. Edit it with `ctx config` or the **Configure contexts**
menu option. The editor opens in a separate process and saves only valid JSON.
By default, `ctx` tries VS Code with `--wait`, then `$VISUAL`, `$EDITOR`,
and `vi`. Set `CTX_CONFIG` to use a different file.

```json
{
  "contexts": {
    "acme/platform/dev": {
      "description": "Development environment",
      "aws": { "profile": "acme-development" },
      "github": { "host": "github.com", "user": "acme-work" },
      "environment": {
        "APP_ENV": "development",
        "AWS_ROLE": "developer"
      },
      "vpn": {
        "connect": ["tailscale", "up", "--accept-routes"],
        "disconnect": ["tailscale", "down"]
      }
    }
  }
}
```

The AWS profile must already be configured in AWS CLI and visible to `awsp`.
`ctx exec` validates it with `awsp use` and applies the profile and region
only to the child process. The parent shell remains unchanged.

For GitHub, `ctx` checks the selected account with `ghp list` and requests
its token from GitHub CLI. It exposes `GH_TOKEN` (or
`GH_ENTERPRISE_TOKEN` for another host) only to the child process. It does
not run `ghp use` or change the active account in the user's global GitHub
CLI configuration.

VPN commands are argument arrays and run directly without shell expansion.
They run with your user permissions, so add only commands you trust. The
disconnect command runs after the child command or shell exits; cleanup is
best effort.

## 🤖 AI agents

`ctx mcp` exposes read-only discovery tools over MCP stdio, including
`context.list`, `context.describe`, `context.detect`, `context.plan`, and
`context.health`. `context.detect` matches the current repository's Git remote
to a context association; if a remote is not available to the MCP process, the
agent can pass it explicitly. The discovery tools do not return environment
variable values.

With `--allow-manage`, the MCP also exposes `context.create`, `context.update`,
and `context.delete`. The agent can prepare an environment with its repository,
AWS profile name, GitHub account name, variables, and VPN commands, then revise
or remove that configuration as needed. Deleting a context requires the exact
context name and should only be done when requested. This permission changes
local context configuration; it does not enable command execution.

`--allow-exec` is the agent's MCP execution permission: it exposes the
`context.exec` tool for running a command in a selected environment. It does
not disable the regular `ctx exec` CLI command for a person or shell. You can
enable context management without exposing `context.exec`, or explicitly
enable both MCP permissions.

Add repository associations during `ctx setup` or in the context JSON. In a Git
checkout, guided setup pre-fills the current `origin` when the context has no
repository association; press Enter to link it, or enter `none` to skip. For
example, this context matches the HTTPS or SSH remote for the same repository:

```json
{
  "contexts": {
    "acme/platform/dev": {
      "description": "Development environment",
      "repositories": ["git@github.com:acme/platform.git"],
      "aws": { "profile": "acme-development" }
    }
  }
}
```

Run `ctx agent setup --allow-manage` once per machine to let the agent manage
contexts. Setup adds a managed `ctx` section to global agent instructions so
clients know to discover a matching context and review its plan before using
it. Existing instruction content is preserved. When `awsp` and `ghp` binaries
are available, setup also registers their read-only MCPs so agents can list
configured AWS profiles and GitHub identities. Setup skips missing providers
and leaves existing `ctx`, `awsp`, or `ghp` MCP registrations unchanged.
Registrations created by setup do not expose AWS SSO login or GitHub account
switching; those actions require separate opt-in flags in the provider MCPs.

Context environment values are saved in the local JSON configuration file.
They are not encrypted and `ctx` is not a secrets manager. Do not ask an agent
to invent or retrieve secret values; use local provider authentication and
secret stores for credentials.

Use the `ctx` MCP when the agent needs a complete configured environment. The
read-only `awsp` and `ghp` MCPs provide standalone AWS-profile and GitHub-account
discovery; setup registers them automatically when installed. To add them
manually:

```sh
codex mcp add awsp -- awsp mcp
codex mcp add ghp -- ghp mcp
```

`awsp` and `ghp` can also be registered directly with Claude Code using
`claude mcp add --transport stdio --scope user awsp -- awsp mcp` and the same
command with `ghp` in place of `awsp`. AWS SSO login and GitHub account
switching are optional server capabilities; their respective READMEs explain
how to enable them.

To register the read-only server manually with Codex:

```sh
codex mcp add ctx -- ctx mcp
```

To register it manually with Claude Code:

```sh
claude mcp add --transport stdio --scope user ctx -- ctx mcp
```

An agent can run a command through the CLI after discovering and reviewing the
matching context:

```sh
ctx exec acme/platform/dev -- kubectl get pods
```

To give the MCP client direct command execution, add `--allow-exec` to its
server command. This uses the configured local credentials and VPN. Context
management and command execution can be enabled independently.

## 🛠️ Local development

Build the regular binary with `make build`; it writes `dist/ctx`. For local
testing, install a separate `ctx-dev` command and shell integration:

```sh
make dev
ctx-dev help
```

`make dev` installs the development binary in `~/.local/bin` and prints the
command to source its shell integration. Use `make build-dev` to build without
installing. Set `DEV_INSTALL_DIR` to choose another install directory.

## 📝 Changelog

See [CHANGELOG.md](CHANGELOG.md) for stable release notes. It is updated automatically when a stable GitHub Release is published.

## 🔄 Maintainer automation

Shared workflows in
[`modules-hub`](https://github.com/Bedatty-Engineering/modules-hub) validate
pull requests, approve allowlisted authors as `bedatty-bot`, sync labels, and
run weekly maintenance. Stale PRs and issues close 7 days after receiving the
stale label. Manual maintenance runs preview changes by default.

Stable releases update the changelog and sync `main` into `dev` when the `dev`
branch exists. The manual backmerge uses that same fixed branch pair and skips
repositories without `dev`.

## 🔒 Privacy

`ctx` does not store AWS or GitHub credentials or contact a server. Context
files are local and created with owner-only permissions. Environment variable
values and VPN commands are stored in the context file, so do not put secrets
there. AWS and GitHub authentication remain managed by AWS CLI, `awsp`,
`ghp`, and GitHub CLI. A GitHub token is available to the command running in
the selected context when GitHub CLI needs it.

## 📄 License

MIT. See [LICENSE](LICENSE).

---

<p align="center">
  <a href="https://github.com/Bedatty-Engineering"><strong>Bedatty Engineering</strong></a> — personal projects and experiments<br />
  <sub>Thank you for stopping by.</sub>
</p>
