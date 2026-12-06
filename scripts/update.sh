#!/usr/bin/env bash
# Build and update ctx from this checkout.

set -euo pipefail

install_dir="${CTX_INSTALL_DIR:-${1:-$HOME/.local/bin}}"
data_dir="${CTX_DATA_DIR:-${XDG_DATA_HOME:-$HOME/.local/share}/ctx}"
target="$install_dir/ctx"
integration_target="$data_dir/ctx.sh"
script_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
repo_root=$(cd "$script_dir/.." && pwd)
temporary_binary=''
temporary_integration=''
trap '[[ -z "$temporary_binary" ]] || rm -f "$temporary_binary"; [[ -z "$temporary_integration" ]] || rm -f "$temporary_integration"' EXIT

if [[ ! -x "$target" ]]; then
  printf 'ctx updater: no executable found at %s\n' "$target" >&2
  printf 'Install ctx first with scripts/install.sh.\n' >&2
  exit 1
fi
command -v go >/dev/null 2>&1 || {
  printf 'ctx updater: Go is required to build ctx.\n' >&2
  exit 1
}

mkdir -p "$data_dir"
temporary_binary=$(mktemp "$install_dir/.ctx-update.XXXXXX")
temporary_integration=$(mktemp "$data_dir/.ctx-update.XXXXXX")
(cd "$repo_root" && go build -o "$temporary_binary" ./cmd/ctx)
cp "$repo_root/shell/ctx.sh" "$temporary_integration"
if cmp -s "$target" "$temporary_binary"; then
  printf 'ctx is already up to date.\n'
  rm -f "$temporary_binary"
  temporary_binary=''
else
  chmod 755 "$temporary_binary"
  mv -f "$temporary_binary" "$target"
  temporary_binary=''
  printf 'Updated ctx at %s\n' "$target"
fi
if [[ -f "$integration_target" ]] && cmp -s "$integration_target" "$temporary_integration"; then
  rm -f "$temporary_integration"
  temporary_integration=''
else
  chmod 644 "$temporary_integration"
  mv -f "$temporary_integration" "$integration_target"
  temporary_integration=''
  printf 'Updated shell integration at %s\n' "$integration_target"
fi
