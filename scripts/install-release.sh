#!/usr/bin/env bash
# Install or update the latest ctx release without cloning the repository.

set -euo pipefail

repo="Bedatty-Engineering/context-manger"
install_dir="${CTX_INSTALL_DIR:-$HOME/.local/bin}"
data_dir="${CTX_DATA_DIR:-${XDG_DATA_HOME:-$HOME/.local/share}/ctx}"
mode="install"
if [[ "${1:-}" == "--update" ]]; then
  mode="update"
elif [[ -n "${1:-}" ]]; then
  printf 'Usage: install-release.sh [--update]\n' >&2
  exit 2
fi

case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  *) printf 'ctx installer: supported systems are macOS and Linux.\n' >&2; exit 1 ;;
esac
case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) printf 'ctx installer: unsupported architecture: %s\n' "$(uname -m)" >&2; exit 1 ;;
esac

command -v curl >/dev/null 2>&1 || { printf 'ctx installer: curl is required.\n' >&2; exit 1; }
command -v tar >/dev/null 2>&1 || { printf 'ctx installer: tar is required.\n' >&2; exit 1; }
if command -v shasum >/dev/null 2>&1; then
  checksum_cmd=shasum
elif command -v sha256sum >/dev/null 2>&1; then
  checksum_cmd=sha256sum
else
  printf 'ctx installer: shasum or sha256sum is required to verify the release.\n' >&2
  exit 1
fi

tag=$(curl -fsSL "https://api.github.com/repos/$repo/releases/latest" | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)
[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z.-]+)?$ ]] || {
  printf 'ctx installer: could not determine the latest stable release.\n' >&2
  exit 1
}
version=${tag#v}
archive="ctx_${version}_${os}_${arch}.tar.gz"
base="https://github.com/$repo/releases/download/$tag"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
curl -fsSL "$base/$archive" -o "$tmp/$archive"
curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt"
expected=$(awk -v file="$archive" '$2 == file || $2 == "*" file { print $1; exit }' "$tmp/checksums.txt")
[[ -n "$expected" ]] || { printf 'ctx installer: checksum entry missing for %s.\n' "$archive" >&2; exit 1; }
printf '%s  %s\n' "$expected" "$tmp/$archive" | "$checksum_cmd" -a 256 -c - >/dev/null
tar -xzf "$tmp/$archive" -C "$tmp" ctx

if [[ "$mode" == update && ! -x "$install_dir/ctx" ]]; then
  printf 'ctx updater: ctx is not installed at %s/ctx. Run the install command first.\n' "$install_dir" >&2
  exit 1
fi
mkdir -p "$install_dir" "$data_dir"
install -m 755 "$tmp/ctx" "$install_dir/ctx"
curl -fsSL "https://raw.githubusercontent.com/$repo/main/shell/ctx.sh" -o "$data_dir/ctx.sh"
chmod 644 "$data_dir/ctx.sh"

rc_file=''
case "${SHELL##*/}" in
  zsh) rc_file="$HOME/.zshrc" ;;
  bash)
    if [[ "$os" == darwin ]]; then rc_file="$HOME/.bash_profile"; else rc_file="$HOME/.bashrc"; fi
    ;;
esac
source_line="source \"$data_dir/ctx.sh\""
if [[ -n "$rc_file" ]]; then
  touch "$rc_file"
  if ! grep -Fqx "$source_line" "$rc_file"; then
    printf '\n%s\n' "$source_line" >> "$rc_file"
  fi
fi

path_line="export PATH=\"$install_dir:\$PATH\""
if [[ ":$PATH:" != *":$install_dir:"* && -n "$rc_file" ]] && ! grep -Fqx "$path_line" "$rc_file"; then
  printf '%s\n' "$path_line" >> "$rc_file"
fi

if command -v codex >/dev/null 2>&1 || command -v claude >/dev/null 2>&1; then
  "$install_dir/ctx" agent setup --allow-manage
else
  printf 'No Codex or Claude Code CLI found. Install one, then run: %s agent setup --allow-manage\n' "$install_dir/ctx"
fi

if [[ "$mode" == update ]]; then
  printf 'Updated ctx to %s. Restart your shell and your Codex/Claude client to load the latest setup.\n' "$tag"
else
  printf 'Installed ctx %s in %s. Restart your shell and Codex/Claude to use ctx in all repositories.\n' "$tag" "$install_dir"
  printf 'Create your local context file and first environment with: ctx init && ctx setup\n'
fi
