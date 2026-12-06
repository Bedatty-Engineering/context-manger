#!/usr/bin/env bash
# Build and install ctx from this checkout.

set -euo pipefail

install_dir="${CTX_INSTALL_DIR:-${1:-$HOME/.local/bin}}"
data_dir="${CTX_DATA_DIR:-${XDG_DATA_HOME:-$HOME/.local/share}/ctx}"
script_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
repo_root=$(cd "$script_dir/.." && pwd)
temporary_binary=''
temporary_integration=''
trap '[[ -z "$temporary_binary" ]] || rm -f "$temporary_binary"; [[ -z "$temporary_integration" ]] || rm -f "$temporary_integration"' EXIT

command -v go >/dev/null 2>&1 || {
  printf 'ctx installer: Go is required to build ctx.\n' >&2
  exit 1
}
mkdir -p "$install_dir" "$data_dir"
temporary_binary=$(mktemp "$install_dir/.ctx-install.XXXXXX")
temporary_integration=$(mktemp "$data_dir/.ctx-install.XXXXXX")
(cd "$repo_root" && go build -o "$temporary_binary" ./cmd/ctx)
cp "$repo_root/shell/ctx.sh" "$temporary_integration"
chmod 755 "$temporary_binary"
chmod 644 "$temporary_integration"
mv -f "$temporary_binary" "$install_dir/ctx"
temporary_binary=''
mv -f "$temporary_integration" "$data_dir/ctx.sh"
temporary_integration=''

printf 'Installed ctx to %s/ctx\n' "$install_dir"
printf 'Installed shell integration to %s/ctx.sh\n' "$data_dir"
case ":${PATH}:" in
  *":${install_dir}:"*) ;;
  *) printf 'Add this directory to PATH: %s\n' "$install_dir" ;;
esac
printf 'Add this line to ~/.bashrc or ~/.zshrc to enable ctx use/clear:\n  source "%s/ctx.sh"\n' "$data_dir"
