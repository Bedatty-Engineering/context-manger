<table>
<tr>
<td><img src="https://github.com/Bedatty-Engineering.png" alt="Bedatty Engineering" width="72" /></td>
<td><h1>ctx</h1><p>Run commands in ready-to-use engineering contexts.</p></td>
</tr>
</table>

`ctx` groups the setup for an environment into one named context. Select a
context once, then run a command or open a shell with its AWS profile, environment
variables, GitHub host, and optional VPN connection prepared. Running `ctx`
opens an interactive menu to use a context or configure contexts.

The interactive menu uses `fzf`. Named commands are available when you want to
run a single operation or use `ctx` from an agent.

This first MVP is local-first and keeps context configuration in JSON. It uses
[`awsp`](https://github.com/Bedatty-Engineering/awsp) to select and validate AWS
profiles, and [`ghp`](https://github.com/Bedatty-Engineering/ghp) to find
configured GitHub accounts. A context's GitHub token is passed only to its child
process, so the global active account stays unchanged. VPN integration runs an
explicit argument array from the local configuration and its optional cleanup
command after the session ends.

## Features

- Keep named context definitions in the operating system's user config directory.
- Choose a context interactively with `fzf` and open its shell.
- Edit the complete context file in the user's preferred terminal editor.
- Preview a context with `ctx plan` without authenticating or running commands.
- Run a command or interactive shell with AWS and environment configuration.
- Connect and disconnect a VPN using explicitly configured commands.
- Keep changes to environment variables inside the child process.
- Use `ctx use` and `ctx clear` to switch or clear a context in the current shell.
- Return the command's exit status and clean up the VPN after completion.

## Requirements

| Dependency | Needed for |
| --- | --- |
| Go 1.22 or later | Build and install from source |
| [fzf](https://github.com/junegunn/fzf) | Interactive context picker |
| `awsp` | Contexts with an AWS profile; uses AWS CLI/SSO through awsp |
| `ghp` and GitHub CLI | GitHub account management and diagnostics |
| VPN client | Contexts with VPN connect/disconnect commands |

## Install

Download the archive for your operating system and architecture from
[GitHub Releases](https://github.com/Bedatty-Engineering/context-manger/releases),
extract it, and place the `ctx` binary somewhere on your `PATH`. Each release
includes a checksum file and generated release notes. Merging a releasable
Conventional Commit into `main` creates a semantic version tag and publishes
the release automatically: `feat` creates a minor version, `fix`, `perf`,
`refactor`, and `revert` create a patch version, and breaking changes create a
major version. Documentation and maintenance commits do not create a release.
The first feature release starts at `v0.1.0`. You can also run the **Release**
workflow manually from the Actions tab to retry tag calculation on `main`.

Build and install from a checkout:

```sh
git clone https://github.com/Bedatty-Engineering/context-manager.git
cd context-manager
./scripts/install.sh
```

The installer puts `ctx` in `~/.local/bin`. Add that directory to `PATH` if
needed. Update or uninstall from the checkout with:

```sh
./scripts/update.sh
./scripts/uninstall.sh
```

To build without installing, run `go build -o ./ctx ./cmd/ctx`.

## Local development build

Build the regular binary locally with `make build`; it writes `dist/ctx`.
Build a separate development binary with `make build-dev`; it writes
`dist/ctx-dev`. To install or refresh `ctx-dev` in `~/.local/bin`, run:

```sh
make dev
ctx-dev help
```

Set `DEV_INSTALL_DIR` to install it somewhere else, for example
`make dev DEV_INSTALL_DIR="$HOME/bin"`. The development binary and the
installed `ctx` command remain separate. `make dev` also installs the shell
integration and prints the two commands needed to enable it with `ctx-dev`.

## Quick start

```sh
ctx init
ctx                         # interactive menu: use a context or configure it; loops until Exit
ctx select                  # choose a context and open its shell (requires fzf)
ctx setup                   # guided context setup with awsp and ghp
ctx setup acme/platform/dev  # update this context interactively
ctx config                  # edit configuration
ctx use acme/platform/dev    # switch the current shell's context
ctx clear                   # clear ctx-managed variables and disconnect VPN
ctx list
ctx plan acme/platform/development
ctx exec acme/platform/development -- kubectl get pods
ctx shell acme/platform/development
ctx current
ctx doctor
```

Edit the file created by `ctx init` with `ctx config` or the **Configure
contexts** menu item. By default it opens VS Code with `--wait` when available,
then falls back to `$VISUAL`, `$EDITOR`, or `vi`. It edits a temporary copy and
saves it only if the JSON and every context validate. Set `CTX_CONFIG` to use a
different configuration file.

`ctx use` and `ctx clear` need the shell integration because a child binary
cannot change its parent shell. After `./scripts/install.sh`, add the printed
`source .../ctx.sh` line to `.bashrc` or `.zshrc`. For local development, run
the `source .../ctx.sh` line printed by `make dev`; it provides both `ctx` and
`ctx-dev` shell functions, while the stable `ctx` command remains the default.
Then `ctx use <name>` replaces variables managed by the previous context,
applies the new AWS/GitHub/environment values, and connects its VPN when set.
`ctx clear` disconnects the configured VPN and unsets the managed variables.
Clearing local variables does not revoke AWS SSO or GitHub authentication.

Choose **Guided setup with awsp and ghp** from the menu, or run `ctx setup`.
The wizard can select an AWS profile from `awsp list`, check it or start SSO
login with `awsp use`, then write the profile name into the context. It can
also list GitHub accounts from `ghp list`, run `ghp login`, validate the chosen
account, and store its host and username. The wizard never copies AWS or GitHub
credentials into the context file. VPN commands and environment variables can
be added during setup; use `ctx config` for free-form changes or to remove
individual environment variables.

`ghp login` may change the active GitHub CLI account as part of the login flow;
the context runtime later requests the configured account's token explicitly,
so using a context does not require `ghp use` or change that active account.

## Configuration

```json
{
  "contexts": {
    "acme/platform/development": {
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

Context names are arbitrary strings. The `aws.profile` must already be
configured in AWS CLI and visible to `awsp`. `ctx exec` calls `awsp use <profile>`
to validate credentials and start SSO login when needed, then applies the
selected profile and its configured region to the child process. The parent
shell is not changed.

VPN commands are argument arrays, not shell strings. `ctx` executes them
directly, without shell expansion. Use only configuration you trust: a VPN
command can run any program available to your user. The connect command must
finish after establishing the connection; the disconnect command runs after
the child command or shell exits. Cleanup is best effort.

`github.host` sets `GH_HOST` for the child process. When `github.user` is set,
`ctx` checks that account with `ghp list`, then requests its token through
`gh auth token --user` and exposes it as `GH_TOKEN` (or
`GH_ENTERPRISE_TOKEN` for another host) only to the child process. It does not
run `ghp use`, so the active account in the user's global GitHub CLI config is
unchanged. The GitHub token is held in process memory and is never written to
the context file or printed by `ctx`.

## Commands

```sh
ctx init
ctx list
ctx plan <context>
ctx exec <context> -- <command> [args...]
ctx shell <context>
ctx current
ctx doctor
ctx mcp                     # start the read-only MCP server for agents
ctx help
```

## AI agents

`ctx mcp` exposes `context.list`, `context.describe`, `context.resolve`,
`context.plan`, `context.current`, and `context.health` over MCP stdio. These
tools let Codex, Claude Code, and other MCP clients discover environments
without receiving secret values. To let an agent run a command in a context,
use the CLI:

```sh
ctx exec acme/platform/development -- kubectl get pods
```

Or explicitly enable the MCP execution tool, which starts configured AWS/VPN
providers and runs the supplied argument array:

```sh
ctx mcp --allow-exec
```

Register the read-only server with Codex:

```sh
codex mcp add ctx -- ctx mcp
```

Register it with Claude Code:

```sh
claude mcp add --transport stdio --scope user ctx -- ctx mcp
```

To enable command execution, add `--allow-exec` after `mcp` in the server
command. This lets the connected agent execute commands using the configured
local credentials and VPN, so use it only where that access is intended. See
the [Codex MCP guide](https://learn.chatgpt.com/docs/extend/mcp?surface=cli)
and [Claude Code MCP guide](https://code.claude.com/docs/en/mcp) for client setup.

## Privacy

`ctx` does not store credentials or contact a server. Context files are created
with owner-only permissions. AWS and GitHub authentication remain managed by
`awsp`, AWS CLI, `ghp`, and GitHub CLI. `ctx plan` shows environment variable
names without their values. Avoid storing secrets in the context file; secret
references and keyring integration are planned for a later iteration. A GitHub
token is available to the command running inside the selected context, as
required by GitHub CLI's environment-based authentication.

## License

MIT. See [LICENSE](LICENSE).
