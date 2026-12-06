#!/usr/bin/env bash
# Remove ctx from its installation directory.

set -euo pipefail

install_dir="${CTX_INSTALL_DIR:-${1:-$HOME/.local/bin}}"
target="$install_dir/ctx"
data_dir="${CTX_DATA_DIR:-${XDG_DATA_HOME:-$HOME/.local/share}/ctx}"
integration_target="$data_dir/ctx.sh"
if [[ -f "$target" || -L "$target" ]]; then
  rm -f "$target"
  printf 'Removed %s\n' "$target"
else
  printf 'ctx is not installed at %s\n' "$target"
fi

if [[ -f "$integration_target" || -L "$integration_target" ]]; then
  rm -f "$integration_target"
  printf 'Removed %s\n' "$integration_target"
else
  printf 'ctx shell integration is not installed at %s\n' "$integration_target"
fi
